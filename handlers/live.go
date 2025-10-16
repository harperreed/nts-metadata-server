// ABOUTME: HTTP handler for NTS live channel metadata requests
// ABOUTME: Extracts specific channel from full /live response with caching
package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

type CacheInterface interface {
	Get(key string) ([]byte, bool)
	Set(key string, data []byte, ttl time.Duration)
}

type NTSClientInterface interface {
	FetchLive() ([]byte, error)
	FetchMixtapes() ([]byte, error)
	FetchTracklist(url string) ([]byte, error)
}

type LiveHandler struct {
	cache  CacheInterface
	client NTSClientInterface
	ttl    time.Duration
}

func NewLiveHandler(cache CacheInterface, client NTSClientInterface, ttl time.Duration) *LiveHandler {
	return &LiveHandler{
		cache:  cache,
		client: client,
		ttl:    ttl,
	}
}

func (h *LiveHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	channel := vars["channel"]

	// Validate channel
	if channel != "1" && channel != "2" {
		h.sendError(w, http.StatusBadRequest, "Invalid channel. Must be '1' or '2'")
		return
	}

	cacheKey := "live:" + channel

	// Check cache
	if data, found := h.cache.Get(cacheKey); found {
		log.Printf("Cache hit for channel: %s\n", channel)
		h.sendResponse(w, r, data)
		return
	}

	// Fetch from NTS
	log.Printf("Cache miss for channel: %s, fetching from NTS\n", channel)
	fullData, err := h.client.FetchLive()
	if err != nil {
		log.Printf("Error fetching live data: %v\n", err)
		h.sendError(w, http.StatusBadGateway, "Failed to fetch live data")
		return
	}

	// Extract specific channel
	var liveResp map[string]interface{}
	if err := json.Unmarshal(fullData, &liveResp); err != nil {
		log.Printf("Error parsing live data: %v\n", err)
		h.sendError(w, http.StatusBadGateway, "Invalid response from NTS")
		return
	}

	results, ok := liveResp["results"].([]interface{})
	if !ok {
		h.sendError(w, http.StatusBadGateway, "Invalid response structure")
		return
	}

	// Find matching channel
	var channelData interface{}
	for _, item := range results {
		ch, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		if ch["channel_name"] == channel {
			channelData = ch
			break
		}
	}

	if channelData == nil {
		h.sendError(w, http.StatusNotFound, fmt.Sprintf("Channel %s not found", channel))
		return
	}

	// Marshal channel data
	data, err := json.Marshal(channelData)
	if err != nil {
		log.Printf("Error marshaling channel data: %v\n", err)
		h.sendError(w, http.StatusInternalServerError, "Error processing response")
		return
	}

	// Try to add now_playing information
	data = h.addNowPlaying(data, channelData)

	// Cache it
	h.cache.Set(cacheKey, data, h.ttl)

	// Send response
	h.sendResponse(w, r, data)
}

func (h *LiveHandler) sendResponse(w http.ResponseWriter, r *http.Request, data []byte) {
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

func (h *LiveHandler) sendError(w http.ResponseWriter, status int, message string) {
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

func generateETag(data []byte) string {
	hash := sha256.Sum256(data)
	return "\"" + hex.EncodeToString(hash[:]) + "\""
}

func (h *LiveHandler) addNowPlaying(channelJSON []byte, channelData interface{}) []byte {
	// Extract necessary fields from channel data
	channelMap, ok := channelData.(map[string]interface{})
	if !ok {
		return channelJSON
	}

	now, ok := channelMap["now"].(map[string]interface{})
	if !ok {
		return channelJSON
	}

	// Get start timestamp
	startTimeStr, ok := now["start_timestamp"].(string)
	if !ok {
		return channelJSON
	}
	startTime, err := time.Parse(time.RFC3339, startTimeStr)
	if err != nil {
		log.Printf("Error parsing start_timestamp: %v", err)
		return channelJSON
	}

	// Check for tracklist link in now.embeds.details.links
	embeds, ok := now["embeds"].(map[string]interface{})
	if !ok {
		return channelJSON // No embeds, graceful degradation
	}

	details, ok := embeds["details"].(map[string]interface{})
	if !ok {
		return channelJSON // No details, graceful degradation
	}

	links, ok := details["links"].([]interface{})
	if !ok {
		return channelJSON // No links, graceful degradation
	}

	var tracklistURL string
	for _, link := range links {
		linkMap, ok := link.(map[string]interface{})
		if !ok {
			continue
		}
		if linkMap["rel"] == "tracklist" {
			tracklistURL, _ = linkMap["href"].(string)
			break
		}
	}

	if tracklistURL == "" {
		return channelJSON // No tracklist link, graceful degradation
	}

	// Fetch tracklist
	tracklistData, err := h.client.FetchTracklist(tracklistURL)
	if err != nil {
		log.Printf("Error fetching tracklist: %v", err)
		return channelJSON // Graceful degradation
	}

	// Parse tracklist
	var tracklistResp TracklistResponse
	if err := json.Unmarshal(tracklistData, &tracklistResp); err != nil {
		log.Printf("Error parsing tracklist: %v", err)
		return channelJSON // Graceful degradation
	}

	// Calculate current track
	currentTrack := calculateCurrentTrack(tracklistResp.Results, startTime)
	if currentTrack == nil {
		return channelJSON // No matching track, graceful degradation
	}

	// Inject now_playing into JSON
	var result map[string]interface{}
	if err := json.Unmarshal(channelJSON, &result); err != nil {
		log.Printf("Error unmarshaling channel JSON: %v", err)
		return channelJSON
	}

	result["now_playing"] = currentTrack

	enhanced, err := json.Marshal(result)
	if err != nil {
		log.Printf("Error marshaling enhanced JSON: %v", err)
		return channelJSON
	}

	return enhanced
}
