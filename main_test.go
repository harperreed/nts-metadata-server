package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/mux"
)

// TestServer represents a mock server for testing
type TestServer struct {
	server *httptest.Server
}

// NewTestServer creates and returns a new test server
func NewTestServer() *TestServer {
	ts := &TestServer{}
	ts.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if the request path contains the expected endpoint
		if r.URL.Path != "/fip/api/live" {
			http.Error(w, "Not found", http.StatusNotFound)
			return
		}

		// Get the webradio parameter
		webradio := r.URL.Query().Get("webradio")
		if webradio == "" {
			http.Error(w, "Missing webradio parameter", http.StatusBadRequest)
			return
		}

		// Return appropriate test response based on the webradio parameter
		w.Header().Set("Content-Type", "application/json")
		if _, err := w.Write([]byte(`{"stationName":"` + webradio + `"}`)); err != nil {
			http.Error(w, "Error writing response", http.StatusInternalServerError)
			return
		}
	}))
	return ts
}

// Close shuts down the test server
func (ts *TestServer) Close() {
	ts.server.Close()
}

// URL returns the test server's URL
func (ts *TestServer) URL() string {
	return ts.server.URL
}

func TestHandler(t *testing.T) {
	// Setup test server
	ts := NewTestServer()
	defer ts.Close()

	// Store the original URL and restore it after the test
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()

	// Override fetchMetadata for testing
	fetchMetadata = func(param string) ([]byte, error) {
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	req, err := http.NewRequest("GET", "/api/metadata/fip_rock", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	router := mux.NewRouter()
	router.HandleFunc("/api/metadata/{param}", handler)
	router.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusOK {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusOK)
	}

	// Reset cache for this test
	cacheMutex.Lock()
	cache = make(map[string]CachedResponse)
	cacheMutex.Unlock()
}

func TestGetCachedData(t *testing.T) {
	// Reset cache before test
	cacheMutex.Lock()
	cache = make(map[string]CachedResponse)
	cacheMutex.Unlock()

	param := "fip_rock"
	testData := []byte(`{"stationName":"fip_rock"}`)

	// Pre-populate cache with test data
	cacheMutex.Lock()
	cache[param] = CachedResponse{
		Data:     testData,
		CachedAt: time.Now(),
	}
	cacheMutex.Unlock()

	data, etag, err := getCachedData(param)
	if err != nil {
		t.Fatalf("getCachedData returned an error: %v", err)
	}

	if !bytes.Equal(data, testData) {
		t.Errorf("getCachedData returned unexpected data: got %v want %v",
			string(data), string(testData))
	}

	expectedETag := generateETag(testData)
	if etag != expectedETag {
		t.Errorf("getCachedData returned unexpected ETag: got %v want %v",
			etag, expectedETag)
	}
}

func TestFetchMetadata(t *testing.T) {
	// Setup test server
	ts := NewTestServer()
	defer ts.Close()

	// Store the original baseURL and restore it after the test
	originalBaseURL := baseURL
	baseURL = ts.server.URL + "/fip/api/live" // Fixed: Using server.URL directly
	defer func() { baseURL = originalBaseURL }()

	param := "test"
	data, err := fetchMetadata(param)
	if err != nil {
		t.Fatalf("fetchMetadata returned an error: %v", err)
	}

	expectedData := []byte(`{"stationName":"test"}`)
	if !bytes.Equal(data, expectedData) {
		t.Errorf("fetchMetadata returned unexpected data: got %s want %s",
			string(data), string(expectedData))
	}
}

func TestStationNames(t *testing.T) {
	stations := []string{
		"fip_reggae", "fip_pop", "fip_metal", "fip_hiphop", "fip_rock",
		"fip_jazz", "fip_world", "fip_groove", "fip_nouveautes", "fip_electro", "fip",
	}

	for _, station := range stations {
		t.Run(station, func(t *testing.T) {
			// Setup test server
			ts := NewTestServer()
			defer ts.Close()

			// Store the original baseURL and restore it after the test
			originalBaseURL := baseURL
			baseURL = ts.server.URL + "/fip/api/live"
			defer func() { baseURL = originalBaseURL }()

			data, err := fetchMetadata(station)
			if err != nil {
				t.Fatalf("fetchMetadata returned an error: %v", err)
			}

			expectedData := []byte(`{"stationName":"` + station + `"}`)
			if !bytes.Equal(data, expectedData) {
				t.Errorf("fetchMetadata returned unexpected data for %s: got %s want %s",
					station, string(data), string(expectedData))
			}
		})
	}
}


// TestHandlerWithInvalidStation tests the station validation logic
func TestHandlerWithInvalidStation(t *testing.T) {
	// Reset valid stations cache
	validStationsMutex.Lock()
	validStations = make(map[string]bool)
	// Pre-populate with known stations
	validStations["fip"] = true
	validStations["fip_rock"] = true
	validStationsMutex.Unlock()

	// Test invalid station
	req, err := http.NewRequest("GET", "/api/metadata/invalid_station", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	router := mux.NewRouter()
	router.HandleFunc("/api/metadata/{param}", handler)
	router.ServeHTTP(rr, req)

	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code for invalid station: got %v want %v",
			status, http.StatusBadRequest)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if response["error"] != "Bad Request" {
		t.Errorf("Expected Bad Request error, got: %s", response["error"])
	}
}

// TestETagSupport tests ETag generation and 304 responses
func TestETagSupport(t *testing.T) {
	// Reset cache
	cacheMutex.Lock()
	cache = make(map[string]CachedResponse)
	cacheMutex.Unlock()

	// Override fetchMetadata for testing
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()
	fetchMetadata = func(param string) ([]byte, error) {
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	// First request - should return 200 with ETag
	req1, _ := http.NewRequest("GET", "/api/metadata/fip", nil)
	rr1 := httptest.NewRecorder()
	router := mux.NewRouter()
	router.HandleFunc("/api/metadata/{param}", handler)
	router.ServeHTTP(rr1, req1)

	if rr1.Code != http.StatusOK {
		t.Errorf("First request status = %v, want %v", rr1.Code, http.StatusOK)
	}

	etag := rr1.Header().Get("ETag")
	if etag == "" {
		t.Error("ETag header not set on first request")
	}

	// Second request with If-None-Match - should return 304
	req2, _ := http.NewRequest("GET", "/api/metadata/fip", nil)
	req2.Header.Set("If-None-Match", etag)
	rr2 := httptest.NewRecorder()
	router.ServeHTTP(rr2, req2)

	if rr2.Code != http.StatusNotModified {
		t.Errorf("Second request with ETag status = %v, want %v", rr2.Code, http.StatusNotModified)
	}

	if rr2.Body.Len() != 0 {
		t.Error("304 response should have empty body")
	}
}

// TestConcurrentRequests tests the in-flight request deduplication
func TestConcurrentRequests(t *testing.T) {
	// Reset cache and in-flight tracking
	cacheMutex.Lock()
	cache = make(map[string]CachedResponse)
	cacheMutex.Unlock()
	inflightMutex.Lock()
	inflight = make(map[string]*fetchRequest)
	inflightMutex.Unlock()

	// Track how many times fetchMetadata is called
	fetchCount := 0
	var fetchCountMutex sync.Mutex

	// Override fetchMetadata to simulate slow request
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()
	fetchMetadata = func(param string) ([]byte, error) {
		fetchCountMutex.Lock()
		fetchCount++
		fetchCountMutex.Unlock()
		
		// Simulate slow request
		time.Sleep(100 * time.Millisecond)
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	// Make multiple concurrent requests for the same station
	var wg sync.WaitGroup
	numRequests := 5
	results := make([][]byte, numRequests)
	errors := make([]error, numRequests)

	for i := 0; i < numRequests; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			data, _, err := getCachedData("fip_concurrent")
			results[idx] = data
			errors[idx] = err
		}(i)
	}

	wg.Wait()

	// Check that fetchMetadata was only called once
	if fetchCount != 1 {
		t.Errorf("fetchMetadata called %d times, expected 1", fetchCount)
	}

	// Check all requests got the same result
	for i := 0; i < numRequests; i++ {
		if errors[i] != nil {
			t.Errorf("Request %d failed: %v", i, errors[i])
		}
		if !bytes.Equal(results[i], results[0]) {
			t.Errorf("Request %d got different result", i)
		}
	}
}

// TestHandlerMissingParam tests the missing parameter error case
func TestHandlerMissingParam(t *testing.T) {
	req, err := http.NewRequest("GET", "/api/metadata/", nil)
	if err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	// Direct handler call without router to simulate missing param
	handler(rr, req)

	if status := rr.Code; status != http.StatusBadRequest {
		t.Errorf("handler returned wrong status code: got %v want %v",
			status, http.StatusBadRequest)
	}

	var response map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal error response: %v", err)
	}

	if response["message"] != "Missing 'param' parameter" {
		t.Errorf("Expected missing param error, got: %s", response["message"])
	}
}

// TestCacheExpiration tests that cached data expires after TTL
func TestCacheExpiration(t *testing.T) {
	// Reset cache
	cacheMutex.Lock()
	cache = make(map[string]CachedResponse)
	cacheMutex.Unlock()

	// Store the original TTL and restore it after the test
	originalTTL := cacheTTL
	cacheTTL = 100 * time.Millisecond // Short TTL for testing
	defer func() { cacheTTL = originalTTL }()

	// Override fetchMetadata
	fetchCount := 0
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()
	fetchMetadata = func(param string) ([]byte, error) {
		fetchCount++
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	// First request - should fetch
	getCachedData("fip_ttl")
	if fetchCount != 1 {
		t.Errorf("Expected 1 fetch, got %d", fetchCount)
	}

	// Immediate second request - should use cache
	getCachedData("fip_ttl")
	if fetchCount != 1 {
		t.Errorf("Expected still 1 fetch (from cache), got %d", fetchCount)
	}

	// Wait for cache to expire
	time.Sleep(150 * time.Millisecond)

	// Third request - should fetch again
	getCachedData("fip_ttl")
	if fetchCount != 2 {
		t.Errorf("Expected 2 fetches (cache expired), got %d", fetchCount)
	}
}

// TestFetchMetadataErrors tests error handling in fetch scenarios
func TestFetchMetadataErrors(t *testing.T) {
	tests := []struct {
		name          string
		setupServer   func() *httptest.Server
		expectedError string
	}{
		{
			name: "404 response",
			setupServer: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.WriteHeader(http.StatusNotFound)
				}))
			},
			expectedError: "received non-200 response code",
		},
		{
			name: "Invalid JSON response",
			setupServer: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Write([]byte("invalid json"))
				}))
			},
			expectedError: "error unmarshalling JSON response",
		},
		{
			name: "Station name mismatch",
			setupServer: func() *httptest.Server {
				return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Write([]byte(`{"stationName":"wrong_station"}`))
				}))
			},
			expectedError: "stationName mismatch",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Setup test server
			ts := tt.setupServer()
			defer ts.Close()

			// Store the original baseURL and restore it after the test
			originalBaseURL := baseURL
			baseURL = ts.URL + "/fip/api/live"
			defer func() { baseURL = originalBaseURL }()

			_, err := fetchMetadata("test_station")
			if err == nil {
				t.Error("Expected error but got none")
			} else if !strings.Contains(err.Error(), tt.expectedError) {
				t.Errorf("Expected error containing '%s', got: %v", tt.expectedError, err)
			}
		})
	}
}

// TestHandlerWriteError tests handler behavior when response writing fails
func TestHandlerWriteError(t *testing.T) {
	// Override fetchMetadata for testing
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()
	fetchMetadata = func(param string) ([]byte, error) {
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	req, _ := http.NewRequest("GET", "/api/metadata/fip", nil)
	
	// Create a custom ResponseWriter that fails on Write
	rr := &failingResponseWriter{
		ResponseRecorder: httptest.NewRecorder(),
		failOnWrite:      true,
	}
	
	router := mux.NewRouter()
	router.HandleFunc("/api/metadata/{param}", handler)
	router.ServeHTTP(rr, req)

	// The handler should handle the write error gracefully
	// Check that it logged the error (we can't easily test log output)
}

type failingResponseWriter struct {
	*httptest.ResponseRecorder
	failOnWrite bool
}

func (f *failingResponseWriter) Write(p []byte) (int, error) {
	if f.failOnWrite {
		return 0, fmt.Errorf("simulated write error")
	}
	return f.ResponseRecorder.Write(p)
}

// TestHandlerFetchError tests handler behavior when fetch fails
func TestHandlerFetchError(t *testing.T) {
	// Reset valid stations to allow all stations through
	validStationsMutex.Lock()
	validStations = make(map[string]bool)
	validStationsMutex.Unlock()

	// Override fetchMetadata to return an error
	originalFetchMetadata := fetchMetadata
	defer func() { fetchMetadata = originalFetchMetadata }()
	fetchMetadata = func(param string) ([]byte, error) {
		if param == "error_station" {
			return nil, fmt.Errorf("simulated fetch error")
		}
		if param == "mismatch_station" {
			return nil, fmt.Errorf("stationName mismatch: expected test, got wrong")
		}
		return []byte(`{"stationName":"` + param + `"}`), nil
	}

	tests := []struct {
		station      string
		expectedCode int
		expectedMsg  string
	}{
		{
			station:      "error_station",
			expectedCode: http.StatusInternalServerError,
			expectedMsg:  "Failed to fetch metadata",
		},
		{
			station:      "mismatch_station",
			expectedCode: http.StatusBadRequest,
			expectedMsg:  "Invalid station: mismatch_station",
		},
	}

	for _, tt := range tests {
		t.Run(tt.station, func(t *testing.T) {
			req, _ := http.NewRequest("GET", fmt.Sprintf("/api/metadata/%s", tt.station), nil)
			rr := httptest.NewRecorder()
			router := mux.NewRouter()
			router.HandleFunc("/api/metadata/{param}", handler)
			router.ServeHTTP(rr, req)

			if rr.Code != tt.expectedCode {
				t.Errorf("Expected status %d, got %d", tt.expectedCode, rr.Code)
			}

			var response map[string]string
			json.Unmarshal(rr.Body.Bytes(), &response)
			if response["message"] != tt.expectedMsg {
				t.Errorf("Expected message '%s', got '%s'", tt.expectedMsg, response["message"])
			}
		})
	}
}
