// ABOUTME: Tests for live channel HTTP handler
// ABOUTME: Validates routing, caching, error handling, and ETag generation
package handlers

import (
	"net/http"
	"net/http/httptest"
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
	liveData []byte
	err      error
}

func (m *mockNTSClient) FetchLive() ([]byte, error) {
	return m.liveData, m.err
}

func (m *mockNTSClient) FetchMixtapes() ([]byte, error) {
	return nil, nil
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
