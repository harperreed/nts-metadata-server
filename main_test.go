// ABOUTME: Integration tests for full server functionality
// ABOUTME: Tests end-to-end request flow with mocked NTS API responses
package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/mux"
	"github.com/harperreed/nts-metadata-server/cache"
	"github.com/harperreed/nts-metadata-server/handlers"
)

type mockHTTPClient struct {
	liveResponse    string
	mixtapeResponse string
}

func (m *mockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	var body string
	if strings.Contains(req.URL.Path, "/live") {
		body = m.liveResponse
	} else if strings.Contains(req.URL.Path, "/mixtapes") {
		body = m.mixtapeResponse
	}

	return &http.Response{
		StatusCode: 200,
		Body:       io.NopCloser(strings.NewReader(body)),
	}, nil
}

func TestServerIntegrationLive(t *testing.T) {
	mockLiveData := `{"results":[{"channel_name":"1","now":{"broadcast_title":"Test Show"}},{"channel_name":"2","now":{"broadcast_title":"Other Show"}}]}`

	// Setup components with mock HTTP client
	sharedCache := cache.NewCache()
	liveHandler := handlers.NewLiveHandler(sharedCache, &testNTSClient{liveData: []byte(mockLiveData)}, 5*time.Second)

	router := mux.NewRouter()
	router.Handle("/api/live/{channel}", liveHandler).Methods("GET")

	// Test request
	req := httptest.NewRequest("GET", "/api/live/1", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	contentType := w.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("Expected application/json, got %s", contentType)
	}

	if w.Header().Get("ETag") == "" {
		t.Error("Expected ETag header")
	}
}

type testNTSClient struct {
	liveData    []byte
	mixtapeData []byte
}

func (c *testNTSClient) FetchLive() ([]byte, error) {
	return c.liveData, nil
}

func (c *testNTSClient) FetchMixtapes() ([]byte, error) {
	return c.mixtapeData, nil
}

func (c *testNTSClient) FetchTracklist(url string) ([]byte, error) {
	return nil, nil
}

func TestServerIntegrationMixtape(t *testing.T) {
	mockMixtapeData := `{"results":[{"mixtape_alias":"poolside","title":"Poolside","subtitle":"Chill vibes"}]}`

	sharedCache := cache.NewCache()
	mixtapeHandler := handlers.NewMixtapeHandler(sharedCache, &testNTSClient{mixtapeData: []byte(mockMixtapeData)}, 30*time.Second)

	router := mux.NewRouter()
	router.Handle("/api/mixtapes/{alias}", mixtapeHandler).Methods("GET")

	req := httptest.NewRequest("GET", "/api/mixtapes/poolside", nil)
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("Expected CORS header")
	}
}

func TestServerIntegrationCaching(t *testing.T) {
	mockLiveData := `{"results":[{"channel_name":"1","now":{"broadcast_title":"Test Show"}}]}`

	callCount := 0
	client := &countingNTSClient{
		liveData:  []byte(mockLiveData),
		callCount: &callCount,
	}

	sharedCache := cache.NewCache()
	liveHandler := handlers.NewLiveHandler(sharedCache, client, 5*time.Second)

	router := mux.NewRouter()
	router.Handle("/api/live/{channel}", liveHandler).Methods("GET")

	// First request
	req1 := httptest.NewRequest("GET", "/api/live/1", nil)
	w1 := httptest.NewRecorder()
	router.ServeHTTP(w1, req1)

	if callCount != 1 {
		t.Errorf("Expected 1 NTS API call, got %d", callCount)
	}

	// Second request (should hit cache)
	req2 := httptest.NewRequest("GET", "/api/live/1", nil)
	w2 := httptest.NewRecorder()
	router.ServeHTTP(w2, req2)

	if callCount != 1 {
		t.Errorf("Expected still 1 NTS API call (cached), got %d", callCount)
	}
}

type countingNTSClient struct {
	liveData  []byte
	callCount *int
}

func (c *countingNTSClient) FetchLive() ([]byte, error) {
	*c.callCount++
	return c.liveData, nil
}

func (c *countingNTSClient) FetchMixtapes() ([]byte, error) {
	return nil, nil
}

func (c *countingNTSClient) FetchTracklist(url string) ([]byte, error) {
	return nil, nil
}
