// ABOUTME: Main server file for FIP metadata caching proxy
// ABOUTME: Provides cached access to Radio France's FIP station metadata API
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/mux"
)

// CachedResponse stores the response data and the time it was cached
type CachedResponse struct {
	Data     []byte
	CachedAt time.Time
}

// fetchRequest represents an in-flight fetch request
type fetchRequest struct {
	done chan struct{}
	data []byte
	err  error
}

var (
	cache      = make(map[string]CachedResponse)
	cacheMutex sync.Mutex
	cacheTTL   = 1 * time.Second // Cache Time-To-Live
	baseURL    = "https://www.radiofrance.fr/fip/api/live"
	
	// Track in-flight requests to prevent duplicate fetches
	inflight      = make(map[string]*fetchRequest)
	inflightMutex sync.Mutex
	
	// HTTP client with timeout
	httpClient = &http.Client{
		Timeout: 10 * time.Second,
	}
	
	// Maximum response body size (5MB)
	maxResponseSize int64 = 5 * 1024 * 1024
	
	// Valid station names (discovered dynamically, cached here)
	validStations     = make(map[string]bool)
	validStationsMutex sync.RWMutex
)

func main() {
	router := mux.NewRouter()

	// API route
	router.HandleFunc("/api/metadata/{param}", handler).Methods("GET")

	// Serve the index.html file for documentation
	router.PathPrefix("/").Handler(http.FileServer(http.Dir("./static/")))

	// Create server
	srv := &http.Server{
		Addr:         ":8080",
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in a goroutine
	go func() {
		log.Println("Server starting on :8080")
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed to start: %v", err)
		}
	}()

	// Wait for interrupt signal
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, os.Interrupt, syscall.SIGTERM)
	<-sigChan

	// Graceful shutdown
	log.Println("Shutting down server...")
	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}


func handler(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	fipParam, ok := vars["param"]
	if !ok {
		log.Println("Missing 'param' parameter in request")
		errorResponse := map[string]string{
			"error":   "Bad Request",
			"message": "Missing 'param' parameter",
		}
		jsonResp, _ := json.Marshal(errorResponse)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusBadRequest)
		w.Write(jsonResp)
		return
	}

	// Basic validation: check if we've seen this station before
	validStationsMutex.RLock()
	isKnownValid := validStations[fipParam]
	validStationsMutex.RUnlock()
	
	// If we have a cached list of valid stations and this isn't one, reject early
	if len(validStations) > 0 && !isKnownValid {
		log.Printf("Invalid station parameter: %s\n", fipParam)
		errorResponse := map[string]string{
			"error":   "Bad Request",
			"message": fmt.Sprintf("Invalid station: %s", fipParam),
		}
		jsonResp, _ := json.Marshal(errorResponse)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusBadRequest)
		w.Write(jsonResp)
		return
	}

	log.Printf("Fetching data for param: %s\n", fipParam)
	data, etag, err := getCachedData(fipParam)
	if err != nil {
		log.Printf("Error fetching data for param: %s, error: %v\n", fipParam, err)
		// Check if this is a station name mismatch
		if strings.Contains(err.Error(), "stationName mismatch") {
			errorResponse := map[string]string{
				"error":   "Bad Request",
				"message": fmt.Sprintf("Invalid station: %s", fipParam),
			}
			jsonResp, _ := json.Marshal(errorResponse)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.WriteHeader(http.StatusBadRequest)
			w.Write(jsonResp)
		} else {
			errorResponse := map[string]string{
				"error":   "Internal Server Error",
				"message": "Failed to fetch metadata",
			}
			jsonResp, _ := json.Marshal(errorResponse)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Access-Control-Allow-Origin", "*")
			w.WriteHeader(http.StatusInternalServerError)
			w.Write(jsonResp)
		}
		return
	}

	// If we got here, the station is valid - remember it
	validStationsMutex.Lock()
	validStations[fipParam] = true
	validStationsMutex.Unlock()

	// Check if the client has a cached version
	clientETag := r.Header.Get("If-None-Match")
	if clientETag == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", etag)
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With, Accept, Origin, User-Agent, Cache-Control, Pragma")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Max-Age", "86400")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	if _, err := w.Write(data); err != nil {
		log.Printf("Error writing response: %v", err)
		// Cannot write error response after starting to write data
		return
	}
}

func getCachedData(param string) ([]byte, string, error) {
	// Check cache first
	cacheMutex.Lock()
	if cachedResponse, found := cache[param]; found {
		if time.Since(cachedResponse.CachedAt) < cacheTTL {
			cacheMutex.Unlock()
			log.Printf("Cache hit for param: %s\n", param)
			return cachedResponse.Data, generateETag(cachedResponse.Data), nil
		}
		// Remove stale cache
		log.Printf("Cache expired for param: %s\n", param)
		delete(cache, param)
	}
	cacheMutex.Unlock()

	// Check if there's already an in-flight request
	inflightMutex.Lock()
	if req, exists := inflight[param]; exists {
		inflightMutex.Unlock()
		log.Printf("Waiting for in-flight request for param: %s\n", param)
		<-req.done
		if req.err != nil {
			return nil, "", req.err
		}
		return req.data, generateETag(req.data), nil
	}

	// Create new in-flight request
	req := &fetchRequest{
		done: make(chan struct{}),
	}
	inflight[param] = req
	inflightMutex.Unlock()

	// Fetch new data
	log.Printf("Fetching new data for param: %s\n", param)
	data, err := fetchMetadata(param)
	
	// Update in-flight request
	req.data = data
	req.err = err
	close(req.done)
	
	// Remove from in-flight
	inflightMutex.Lock()
	delete(inflight, param)
	inflightMutex.Unlock()
	
	if err != nil {
		return nil, "", err
	}

	// Cache the new data
	cacheMutex.Lock()
	cache[param] = CachedResponse{Data: data, CachedAt: time.Now()}
	cacheMutex.Unlock()
	log.Printf("New data cached for param: %s\n", param)

	return data, generateETag(data), nil
}

// Make fetchMetadata a variable so it can be replaced in tests
var fetchMetadata = func(param string) ([]byte, error) {
	url := fmt.Sprintf("%s?webradio=%s", baseURL, param)
	log.Printf("Fetching data from: %s\n", url)
	
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request for %s: %v", param, err)
	}
	
	// Use context for timeout control
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req = req.WithContext(ctx)
	
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error fetching data for %s: %v", param, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("received non-200 response code for %s: %d", param, resp.StatusCode)
	}

	// Limit response body size
	limitedReader := io.LimitReader(resp.Body, maxResponseSize)
	data, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("error reading response body for %s: %v", param, err)
	}

	// Verify the response is not null and has the expected stationName field
	var jsonResponse map[string]interface{}
	if err := json.Unmarshal(data, &jsonResponse); err != nil {
		return nil, fmt.Errorf("error unmarshalling JSON response for %s: %v", param, err)
	}

	// Check if response is null (FIP API error case)
	if jsonResponse == nil {
		return nil, fmt.Errorf("received null response from FIP API for %s", param)
	}

	if stationName, ok := jsonResponse["stationName"].(string); !ok || stationName != param {
		return nil, fmt.Errorf("stationName mismatch: expected %s, got %s", param, stationName)
	}

	return data, nil
}

func generateETag(data []byte) string {
	// Generate a SHA-256 hash of the JSON data
	hash := sha256.Sum256(data)
	etag := hex.EncodeToString(hash[:])
	return "\"" + etag + "\""
}
