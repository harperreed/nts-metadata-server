// ABOUTME: HTTP handler for NTS infinite mixtape metadata requests
// ABOUTME: Extracts specific mixtape from full /mixtapes response with caching
package handlers

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

type MixtapeHandler struct {
	cache  CacheInterface
	client NTSClientInterface
	ttl    time.Duration
}

func NewMixtapeHandler(cache CacheInterface, client NTSClientInterface, ttl time.Duration) *MixtapeHandler {
	return &MixtapeHandler{
		cache:  cache,
		client: client,
		ttl:    ttl,
	}
}

func (h *MixtapeHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	alias := vars["alias"]

	if alias == "" {
		h.sendError(w, http.StatusBadRequest, "Mixtape alias is required")
		return
	}

	cacheKey := "mixtape:" + alias

	// Check cache
	if data, found := h.cache.Get(cacheKey); found {
		log.Printf("Cache hit for mixtape: %s\n", alias)
		h.sendResponse(w, r, data)
		return
	}

	// Fetch from NTS
	log.Printf("Cache miss for mixtape: %s, fetching from NTS\n", alias)
	fullData, err := h.client.FetchMixtapes()
	if err != nil {
		log.Printf("Error fetching mixtapes data: %v\n", err)
		h.sendError(w, http.StatusBadGateway, "Failed to fetch mixtapes data")
		return
	}

	// Extract specific mixtape
	var mixtapesResp map[string]interface{}
	if err := json.Unmarshal(fullData, &mixtapesResp); err != nil {
		log.Printf("Error parsing mixtapes data: %v\n", err)
		h.sendError(w, http.StatusBadGateway, "Invalid response from NTS")
		return
	}

	results, ok := mixtapesResp["results"].([]interface{})
	if !ok {
		h.sendError(w, http.StatusBadGateway, "Invalid response structure")
		return
	}

	// Find matching mixtape
	var mixtapeData interface{}
	for _, item := range results {
		mx, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if mx["mixtape_alias"] == alias {
			mixtapeData = mx
			break
		}
	}

	if mixtapeData == nil {
		h.sendError(w, http.StatusNotFound, fmt.Sprintf("Mixtape '%s' not found", alias))
		return
	}

	// Marshal mixtape data
	data, err := json.Marshal(mixtapeData)
	if err != nil {
		log.Printf("Error marshaling mixtape data: %v\n", err)
		h.sendError(w, http.StatusInternalServerError, "Error processing response")
		return
	}

	// Cache it
	h.cache.Set(cacheKey, data, h.ttl)

	// Send response
	h.sendResponse(w, r, data)
}

func (h *MixtapeHandler) sendResponse(w http.ResponseWriter, r *http.Request, data []byte) {
	etag := generateETag(data)

	// Check If-None-Match
	clientETag := r.Header.Get("If-None-Match")
	if clientETag == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", etag)
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Accept, Origin, User-Agent, Cache-Control, Pragma")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Max-Age", "86400")

	w.Write(data)
}

func (h *MixtapeHandler) sendError(w http.ResponseWriter, status int, message string) {
	errorResp := map[string]string{
		"error":   http.StatusText(status),
		"message": message,
	}
	data, _ := json.Marshal(errorResp)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(status)
	w.Write(data)
}
