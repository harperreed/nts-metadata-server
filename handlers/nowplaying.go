// ABOUTME: HTTP handler for NTS "now playing" track endpoint
// ABOUTME: Returns current track for a live channel or null if unavailable
package handlers

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/gorilla/mux"
)

type NowPlayingHandler struct {
	cache  CacheInterface
	client NTSClientInterface
	ttl    time.Duration
}

func NewNowPlayingHandler(cache CacheInterface, client NTSClientInterface, ttl time.Duration) *NowPlayingHandler {
	return &NowPlayingHandler{
		cache:  cache,
		client: client,
		ttl:    ttl,
	}
}

func (h *NowPlayingHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	vars := mux.Vars(r)
	channel := vars["channel"]

	// Validate channel
	if channel != "1" && channel != "2" {
		h.sendError(w, http.StatusBadRequest, "Invalid channel. Must be '1' or '2'")
		return
	}

	// Fetch live data (reuse existing live fetch logic)
	fullData, err := h.client.FetchLive()
	if err != nil {
		log.Printf("Error fetching live data: %v\n", err)
		h.sendNullResponse(w, r)
		return
	}

	// Parse and extract channel
	var liveResp map[string]interface{}
	if err := json.Unmarshal(fullData, &liveResp); err != nil {
		log.Printf("Error parsing live data: %v\n", err)
		h.sendNullResponse(w, r)
		return
	}

	results, ok := liveResp["results"].([]interface{})
	if !ok {
		h.sendNullResponse(w, r)
		return
	}

	var channelData map[string]interface{}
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
		h.sendNullResponse(w, r)
		return
	}

	// Extract now playing track
	track := h.extractNowPlaying(channelData)

	// Send response
	h.sendTrackResponse(w, r, track)
}

func (h *NowPlayingHandler) extractNowPlaying(channelData map[string]interface{}) *Track {
	now, ok := channelData["now"].(map[string]interface{})
	if !ok {
		return nil
	}

	// Get start timestamp
	startTimeStr, ok := now["start_timestamp"].(string)
	if !ok {
		return nil
	}
	startTime, err := time.Parse(time.RFC3339, startTimeStr)
	if err != nil {
		log.Printf("Error parsing start_timestamp: %v", err)
		return nil
	}

	// Check for tracklist link in now.embeds.details.links
	embeds, ok := now["embeds"].(map[string]interface{})
	if !ok {
		return nil // No embeds, graceful degradation
	}

	details, ok := embeds["details"].(map[string]interface{})
	if !ok {
		return nil // No details, graceful degradation
	}

	links, ok := details["links"].([]interface{})
	if !ok {
		return nil // No links, graceful degradation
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
		return nil // No tracklist link, graceful degradation
	}

	// Fetch tracklist
	tracklistData, err := h.client.FetchTracklist(tracklistURL)
	if err != nil {
		log.Printf("Error fetching tracklist: %v", err)
		return nil
	}

	// Parse tracklist
	var tracklistResp TracklistResponse
	if err := json.Unmarshal(tracklistData, &tracklistResp); err != nil {
		log.Printf("Error parsing tracklist: %v", err)
		return nil
	}

	// Calculate current track
	return calculateCurrentTrack(tracklistResp.Results, startTime)
}

func (h *NowPlayingHandler) sendTrackResponse(w http.ResponseWriter, r *http.Request, track *Track) {
	var response interface{}
	if track != nil {
		response = track
	} else {
		response = map[string]interface{}{"now_playing": nil}
	}

	data, err := json.Marshal(response)
	if err != nil {
		log.Printf("Error marshaling response: %v", err)
		h.sendError(w, http.StatusInternalServerError, "Error processing response")
		return
	}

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

func (h *NowPlayingHandler) sendNullResponse(w http.ResponseWriter, r *http.Request) {
	h.sendTrackResponse(w, r, nil)
}

func (h *NowPlayingHandler) sendError(w http.ResponseWriter, status int, message string) {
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
