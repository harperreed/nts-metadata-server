// ABOUTME: Tests for HTTP handlers (live channels and mixtapes)
// ABOUTME: Validates routing, caching, error handling, and ETag generation
package handlers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

type mockCache struct {
	data      map[string][]byte
	getCalled bool
	setCalled bool
}

func (m *mockCache) Get(key string) ([]byte, bool) {
	m.getCalled = true
	data, found := m.data[key]
	return data, found
}

func (m *mockCache) Set(key string, data []byte, ttl time.Duration) {
	m.setCalled = true
	if m.data == nil {
		m.data = make(map[string][]byte)
	}
	m.data[key] = data
}

type mockNTSClient struct {
	liveData      []byte
	mixtapeData   []byte
	tracklistData []byte
	err           error
}

func (m *mockNTSClient) FetchLive() ([]byte, error) {
	return m.liveData, m.err
}

func (m *mockNTSClient) FetchMixtapes() ([]byte, error) {
	return m.mixtapeData, m.err
}

func (m *mockNTSClient) FetchTracklist(url string) ([]byte, error) {
	return m.tracklistData, m.err
}

func TestLiveHandlerValidChannel(t *testing.T) {
	mockData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test"}}]}`)
	cache := &mockCache{}
	client := &mockNTSClient{liveData: mockData}

	handler := NewLiveHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if !cache.getCalled {
		t.Error("Expected cache.Get to be called")
	}
}

func TestLiveHandlerInvalidChannel(t *testing.T) {
	cache := &mockCache{}
	client := &mockNTSClient{}
	handler := NewLiveHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/99", nil)
	w := httptest.NewRecorder()

	// Need to set mux vars manually
	req = mux.SetURLVars(req, map[string]string{"channel": "99"})

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400, got %d", w.Code)
	}
}

func TestLiveHandlerNTSError(t *testing.T) {
	cache := &mockCache{}
	client := &mockNTSClient{err: fmt.Errorf("network error")}
	handler := NewLiveHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Errorf("Expected status 502, got %d", w.Code)
	}
}

func TestLiveHandlerETagSupport(t *testing.T) {
	mockData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test"}}]}`)
	cache := &mockCache{data: map[string][]byte{"live:1": []byte(`{"channel_name":"1","now":{"broadcast_title":"Test"}}`)}}
	client := &mockNTSClient{liveData: mockData}
	handler := NewLiveHandler(cache, client, 5*time.Second)

	// First request to get ETag
	req1 := httptest.NewRequest("GET", "/api/live/1", nil)
	req1 = mux.SetURLVars(req1, map[string]string{"channel": "1"})
	w1 := httptest.NewRecorder()
	handler.ServeHTTP(w1, req1)

	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("Expected ETag header")
	}

	// Second request with If-None-Match
	req2 := httptest.NewRequest("GET", "/api/live/1", nil)
	req2 = mux.SetURLVars(req2, map[string]string{"channel": "1"})
	req2.Header.Set("If-None-Match", etag)
	w2 := httptest.NewRecorder()
	handler.ServeHTTP(w2, req2)

	if w2.Code != http.StatusNotModified {
		t.Errorf("Expected status 304, got %d", w2.Code)
	}
}

func TestMixtapeHandlerValidAlias(t *testing.T) {
	mockData := []byte(`{"results":[{"mixtape_alias":"poolside","title":"Poolside"}]}`)
	cache := &mockCache{}
	client := &mockNTSClient{mixtapeData: mockData}

	handler := NewMixtapeHandler(cache, client, 30*time.Second)

	req := httptest.NewRequest("GET", "/api/mixtapes/poolside", nil)
	req = mux.SetURLVars(req, map[string]string{"alias": "poolside"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if !cache.getCalled {
		t.Error("Expected cache.Get to be called")
	}
}

func TestMixtapeHandlerNotFound(t *testing.T) {
	mockData := []byte(`{"results":[{"mixtape_alias":"poolside","title":"Poolside"}]}`)
	cache := &mockCache{}
	client := &mockNTSClient{mixtapeData: mockData}

	handler := NewMixtapeHandler(cache, client, 30*time.Second)

	req := httptest.NewRequest("GET", "/api/mixtapes/nonexistent", nil)
	req = mux.SetURLVars(req, map[string]string{"alias": "nonexistent"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Expected status 404, got %d", w.Code)
	}
}

func TestLiveHandlerWithNowPlaying(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Add(-120*time.Second).Format(time.RFC3339) + `","embeds":{"details":{"links":[{"rel":"tracklist","href":"https://nts.live/api/tracklist"}]}}}}]}`)
	mockTracklistData := []byte(`{"results":[{"artist":"Test Artist","title":"Test Track","offset":100,"duration":150}]}`)

	cache := &mockCache{}
	client := &mockNTSClient{
		liveData:      mockLiveData,
		tracklistData: mockTracklistData,
	}

	handler := NewLiveHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	// Check response contains now_playing
	body := w.Body.String()
	if !strings.Contains(body, "now_playing") {
		t.Error("Expected response to contain now_playing field")
	}
	if !strings.Contains(body, "Test Artist") {
		t.Error("Expected now_playing to contain artist name")
	}
}

func TestLiveHandlerWithoutTracklist(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Format(time.RFC3339) + `","embeds":{"details":{"links":[]}}}}]}`)

	cache := &mockCache{}
	client := &mockNTSClient{liveData: mockLiveData}

	handler := NewLiveHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	// Response should NOT contain now_playing (graceful degradation)
	body := w.Body.String()
	if strings.Contains(body, "now_playing") {
		t.Error("Expected response to not contain now_playing when no tracklist")
	}
}

func TestNowPlayingHandler(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Add(-120*time.Second).Format(time.RFC3339) + `","embeds":{"details":{"links":[{"rel":"tracklist","href":"https://nts.live/api/tracklist"}]}}}}]}`)
	mockTracklistData := []byte(`{"results":[{"artist":"Test Artist","title":"Test Track","offset":100,"duration":150}]}`)

	cache := &mockCache{}
	client := &mockNTSClient{
		liveData:      mockLiveData,
		tracklistData: mockTracklistData,
	}

	handler := NewNowPlayingHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1/now-playing", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var result map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &result)

	if result["artist"] != "Test Artist" {
		t.Errorf("Expected artist Test Artist, got %v", result["artist"])
	}
}

func TestNowPlayingHandlerNoTracklist(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Format(time.RFC3339) + `","embeds":{"details":{"links":[]}}}}]}`)

	cache := &mockCache{}
	client := &mockNTSClient{liveData: mockLiveData}

	handler := NewNowPlayingHandler(cache, client, 5*time.Second)

	req := httptest.NewRequest("GET", "/api/live/1/now-playing", nil)
	req = mux.SetURLVars(req, map[string]string{"channel": "1"})
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	var result map[string]interface{}
	json.Unmarshal(w.Body.Bytes(), &result)

	if result["now_playing"] != nil {
		t.Error("Expected now_playing to be null")
	}
}
