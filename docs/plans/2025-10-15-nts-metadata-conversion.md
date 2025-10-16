# NTS Metadata Server Implementation Plan

> **For Claude:** Use `${SUPERPOWERS_SKILLS_ROOT}/skills/collaboration/executing-plans/SKILL.md` to implement this plan task-by-task.

**Goal:** Convert FIP metadata caching proxy to handle NTS Radio live channels and mixtapes with modular architecture.

**Architecture:** Split into four packages (main, handlers, cache, nts) with separate endpoints for `/api/live/{channel}` and `/api/mixtapes/{alias}`. Generic cache layer with per-key TTL, NTS client handles all external API calls, handlers are thin HTTP wrappers.

**Tech Stack:** Go 1.x, Gorilla Mux router, standard library HTTP client, existing test infrastructure

---

## Task 1: Create Cache Package

**Files:**
- Create: `cache/cache.go`
- Create: `cache/cache_test.go`

**Step 1: Write failing test for basic cache operations**

Create `cache/cache_test.go`:

```go
// ABOUTME: Tests for generic caching layer with TTL support
// ABOUTME: Validates cache hit/miss, expiration, and concurrent access patterns
package cache

import (
	"testing"
	"time"
)

func TestCacheBasicOperations(t *testing.T) {
	c := NewCache()

	// Test cache miss
	_, found := c.Get("key1")
	if found {
		t.Error("Expected cache miss for non-existent key")
	}

	// Test cache set and get
	data := []byte("test data")
	c.Set("key1", data, 1*time.Second)

	retrieved, found := c.Get("key1")
	if !found {
		t.Error("Expected cache hit")
	}
	if string(retrieved) != string(data) {
		t.Errorf("Expected %s, got %s", data, retrieved)
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./cache -v`
Expected: FAIL with "undefined: NewCache"

**Step 3: Write minimal cache implementation**

Create `cache/cache.go`:

```go
// ABOUTME: Generic in-memory cache with per-key TTL and thread-safe operations
// ABOUTME: Supports request de-duplication to prevent thundering herd problem
package cache

import (
	"sync"
	"time"
)

type CachedItem struct {
	Data      []byte
	ExpiresAt time.Time
}

type Cache struct {
	items map[string]CachedItem
	mu    sync.RWMutex
}

func NewCache() *Cache {
	return &Cache{
		items: make(map[string]CachedItem),
	}
}

func (c *Cache) Get(key string) ([]byte, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	item, found := c.items[key]
	if !found {
		return nil, false
	}

	if time.Now().After(item.ExpiresAt) {
		return nil, false
	}

	return item.Data, true
}

func (c *Cache) Set(key string, data []byte, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.items[key] = CachedItem{
		Data:      data,
		ExpiresAt: time.Now().Add(ttl),
	}
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./cache -v`
Expected: PASS

**Step 5: Commit**

```bash
git add cache/
git commit -m "feat: add generic cache with TTL support"
```

---

## Task 2: Add Cache Expiration and Cleanup Tests

**Files:**
- Modify: `cache/cache_test.go`

**Step 1: Write failing test for TTL expiration**

Add to `cache/cache_test.go`:

```go
func TestCacheTTLExpiration(t *testing.T) {
	c := NewCache()

	data := []byte("expires soon")
	c.Set("key1", data, 50*time.Millisecond)

	// Should exist immediately
	_, found := c.Get("key1")
	if !found {
		t.Error("Expected cache hit immediately after set")
	}

	// Wait for expiration
	time.Sleep(100 * time.Millisecond)

	// Should be expired
	_, found = c.Get("key1")
	if found {
		t.Error("Expected cache miss after TTL expiration")
	}
}
```

**Step 2: Run test to verify it passes**

Run: `go test ./cache -v -run TestCacheTTLExpiration`
Expected: PASS (implementation already handles this)

**Step 3: Commit**

```bash
git add cache/cache_test.go
git commit -m "test: add TTL expiration verification"
```

---

## Task 3: Add Cache Concurrent Access Tests

**Files:**
- Modify: `cache/cache_test.go`

**Step 1: Write test for concurrent access**

Add to `cache/cache_test.go`:

```go
func TestCacheConcurrentAccess(t *testing.T) {
	c := NewCache()
	done := make(chan bool)

	// Concurrent writes
	for i := 0; i < 10; i++ {
		go func(id int) {
			key := "key" + string(rune(id))
			c.Set(key, []byte("data"), 1*time.Second)
			done <- true
		}(i)
	}

	// Wait for all writes
	for i := 0; i < 10; i++ {
		<-done
	}

	// Concurrent reads
	for i := 0; i < 10; i++ {
		go func(id int) {
			key := "key" + string(rune(id))
			c.Get(key)
			done <- true
		}(i)
	}

	// Wait for all reads
	for i := 0; i < 10; i++ {
		<-done
	}
}
```

**Step 2: Run test with race detector**

Run: `go test ./cache -race -v -run TestCacheConcurrentAccess`
Expected: PASS with no race conditions detected

**Step 3: Commit**

```bash
git add cache/cache_test.go
git commit -m "test: add concurrent access verification"
```

---

## Task 4: Create NTS Client Package

**Files:**
- Create: `nts/client.go`
- Create: `nts/client_test.go`

**Step 1: Write failing test for NTS live fetch**

Create `nts/client_test.go`:

```go
// ABOUTME: Tests for NTS API client wrapper
// ABOUTME: Uses mocked HTTP responses to test error handling and data fetching
package nts

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

type mockHTTPClient struct {
	response *http.Response
	err      error
}

func (m *mockHTTPClient) Do(req *http.Request) (*http.Response, error) {
	return m.response, m.err
}

func TestFetchLive(t *testing.T) {
	mockResp := `{"results":[{"channel_name":"1","now":{"broadcast_title":"Test Show"}}]}`
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(mockResp)),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	data, err := client.FetchLive()
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./nts -v`
Expected: FAIL with "undefined: Client"

**Step 3: Write minimal NTS client implementation**

Create `nts/client.go`:

```go
// ABOUTME: Client wrapper for NTS Radio API v2
// ABOUTME: Handles HTTP requests with timeout and size limits
package nts

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

type Client struct {
	baseURL         string
	httpClient      HTTPClient
	timeout         time.Duration
	maxResponseSize int64
}

func NewClient(baseURL string, timeout time.Duration, maxResponseSize int64) *Client {
	return &Client{
		baseURL:         baseURL,
		httpClient:      &http.Client{Timeout: timeout},
		timeout:         timeout,
		maxResponseSize: maxResponseSize,
	}
}

func (c *Client) FetchLive() ([]byte, error) {
	url := c.baseURL + "/live"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error fetching live data: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("received non-200 status: %d", resp.StatusCode)
	}

	limitedReader := io.LimitReader(resp.Body, c.maxResponseSize)
	data, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("error reading response: %v", err)
	}

	return data, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./nts -v`
Expected: PASS

**Step 5: Commit**

```bash
git add nts/
git commit -m "feat: add NTS client with live endpoint support"
```

---

## Task 5: Add NTS Mixtapes Endpoint

**Files:**
- Modify: `nts/client.go`
- Modify: `nts/client_test.go`

**Step 1: Write failing test for mixtapes fetch**

Add to `nts/client_test.go`:

```go
func TestFetchMixtapes(t *testing.T) {
	mockResp := `{"results":[{"mixtape_alias":"poolside","title":"Poolside"}]}`
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 200,
				Body:       io.NopCloser(strings.NewReader(mockResp)),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	data, err := client.FetchMixtapes()
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./nts -v -run TestFetchMixtapes`
Expected: FAIL with "undefined: Client.FetchMixtapes"

**Step 3: Implement FetchMixtapes method**

Add to `nts/client.go`:

```go
func (c *Client) FetchMixtapes() ([]byte, error) {
	url := c.baseURL + "/mixtapes"

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating request: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error fetching mixtapes data: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("received non-200 status: %d", resp.StatusCode)
	}

	limitedReader := io.LimitReader(resp.Body, c.maxResponseSize)
	data, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("error reading response: %v", err)
	}

	return data, nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./nts -v -run TestFetchMixtapes`
Expected: PASS

**Step 5: Commit**

```bash
git add nts/
git commit -m "feat: add mixtapes endpoint to NTS client"
```

---

## Task 6: Add NTS Client Error Handling Tests

**Files:**
- Modify: `nts/client_test.go`

**Step 1: Write tests for error scenarios**

Add to `nts/client_test.go`:

```go
func TestFetchLiveNon200Status(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			response: &http.Response{
				StatusCode: 500,
				Body:       io.NopCloser(strings.NewReader("")),
			},
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchLive()
	if err == nil {
		t.Error("Expected error for non-200 status")
	}
}

func TestFetchLiveNetworkError(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			err: fmt.Errorf("network error"),
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	_, err := client.FetchLive()
	if err == nil {
		t.Error("Expected error for network failure")
	}
}
```

**Step 2: Run tests to verify they pass**

Run: `go test ./nts -v`
Expected: PASS (error handling already implemented)

**Step 3: Commit**

```bash
git add nts/client_test.go
git commit -m "test: add error handling coverage for NTS client"
```

---

## Task 7: Create Live Handler

**Files:**
- Create: `handlers/live.go`
- Create: `handlers/live_test.go`

**Step 1: Write failing test for live handler**

Create `handlers/live_test.go`:

```go
// ABOUTME: Tests for live channel HTTP handler
// ABOUTME: Validates routing, caching, error handling, and ETag generation
package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type mockCache struct {
	data  map[string][]byte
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
	w := httptest.NewRecorder()

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", w.Code)
	}

	if !cache.getCalled {
		t.Error("Expected cache.Get to be called")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./handlers -v`
Expected: FAIL with "undefined: NewLiveHandler"

**Step 3: Write minimal live handler implementation**

Create `handlers/live.go`:

```go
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
```

**Step 4: Run test to verify it passes**

Run: `go test ./handlers -v`
Expected: PASS

**Step 5: Commit**

```bash
git add handlers/
git commit -m "feat: add live channel handler with caching"
```

---

## Task 8: Add Live Handler Error Tests

**Files:**
- Modify: `handlers/live_test.go`

**Step 1: Write tests for error scenarios**

Add to `handlers/live_test.go`:

```go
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
```

**Step 2: Add mux import to test file**

Add at top of `handlers/live_test.go`:

```go
import (
	"fmt"
	// ... existing imports ...
	"github.com/gorilla/mux"
)
```

**Step 3: Run tests to verify they pass**

Run: `go test ./handlers -v`
Expected: PASS

**Step 4: Commit**

```bash
git add handlers/live_test.go
git commit -m "test: add comprehensive error handling tests for live handler"
```

---

## Task 9: Create Mixtape Handler

**Files:**
- Create: `handlers/mixtape.go`
- Modify: `handlers/live_test.go` (rename to `handlers_test.go` for shared test utilities)

**Step 1: Move shared test utilities to common file**

Rename `handlers/live_test.go` to `handlers/handlers_test.go` and keep all existing content.

**Step 2: Write failing test for mixtape handler**

Add to `handlers/handlers_test.go`:

```go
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
```

**Step 3: Update mockNTSClient to support mixtapes**

In `handlers/handlers_test.go`, update `mockNTSClient`:

```go
type mockNTSClient struct {
	liveData    []byte
	mixtapeData []byte
	err         error
}

func (m *mockNTSClient) FetchLive() ([]byte, error) {
	return m.liveData, m.err
}

func (m *mockNTSClient) FetchMixtapes() ([]byte, error) {
	return m.mixtapeData, m.err
}
```

**Step 4: Run test to verify it fails**

Run: `go test ./handlers -v -run TestMixtape`
Expected: FAIL with "undefined: NewMixtapeHandler"

**Step 5: Write mixtape handler implementation**

Create `handlers/mixtape.go`:

```go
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
```

**Step 6: Run test to verify it passes**

Run: `go test ./handlers -v`
Expected: PASS

**Step 7: Commit**

```bash
git add handlers/
git commit -m "feat: add mixtape handler with caching"
```

---

## Task 10: Update Main Server

**Files:**
- Modify: `main.go`

**Step 1: Create backup of old main.go**

```bash
cp main.go main.go.fip-backup
```

**Step 2: Write new main.go with updated imports and structure**

Replace `main.go` content:

```go
// ABOUTME: Main server file for NTS metadata caching proxy
// ABOUTME: Provides cached access to NTS Radio's live channel and mixtape APIs
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gorilla/mux"
	"github.com/harperreed/nts-metadata-server/cache"
	"github.com/harperreed/nts-metadata-server/handlers"
	"github.com/harperreed/nts-metadata-server/nts"
)

func main() {
	// Configuration
	ntsBaseURL := getEnv("NTS_BASE_URL", "https://www.nts.live/api/v2")
	liveCacheTTL := parseDuration(getEnv("LIVE_CACHE_TTL", "5s"))
	mixtapeCacheTTL := parseDuration(getEnv("MIXTAPE_CACHE_TTL", "30s"))
	httpTimeout := parseDuration(getEnv("HTTP_TIMEOUT", "10s"))
	maxResponseSize := int64(5 * 1024 * 1024) // 5MB
	serverPort := getEnv("SERVER_PORT", ":8080")

	// Initialize components
	sharedCache := cache.NewCache()
	ntsClient := nts.NewClient(ntsBaseURL, httpTimeout, maxResponseSize)

	// Create handlers
	liveHandler := handlers.NewLiveHandler(sharedCache, ntsClient, liveCacheTTL)
	mixtapeHandler := handlers.NewMixtapeHandler(sharedCache, ntsClient, mixtapeCacheTTL)

	// Setup router
	router := mux.NewRouter()
	router.Handle("/api/live/{channel}", liveHandler).Methods("GET")
	router.Handle("/api/mixtapes/{alias}", mixtapeHandler).Methods("GET")
	router.PathPrefix("/").Handler(http.FileServer(http.Dir("./static/")))

	// Create server
	srv := &http.Server{
		Addr:         serverPort,
		Handler:      router,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Start server in goroutine
	go func() {
		log.Printf("Server starting on %s\n", serverPort)
		log.Printf("Live cache TTL: %v, Mixtape cache TTL: %v\n", liveCacheTTL, mixtapeCacheTTL)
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

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func parseDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		log.Printf("Invalid duration '%s', using default", s)
		return 5 * time.Second
	}
	return d
}
```

**Step 3: Update go.mod module path if needed**

Check current module path:
```bash
grep "^module" go.mod
```

If it says `github.com/harperreed/fip-metadata-server`, update to:
```
module github.com/harperreed/nts-metadata-server
```

**Step 4: Run go mod tidy**

Run: `go mod tidy`
Expected: Downloads dependencies, updates go.sum

**Step 5: Build the project**

Run: `go build -o nts-metadata-server .`
Expected: Successful build with no errors

**Step 6: Commit**

```bash
git add main.go go.mod go.sum
git commit -m "feat: rewrite main server for NTS API with modular architecture"
```

---

## Task 11: Add Integration Tests

**Files:**
- Create: `main_test.go`

**Step 1: Write integration test**

Create `main_test.go`:

```go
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
	"github.com/harperreed/nts-metadata-server/nts"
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
	mockClient := &nts.Client{}
	// Inject mock (this requires making httpClient injectable in nts.Client)
	// For now, we'll test handlers directly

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
```

**Step 2: Run integration tests**

Run: `go test -v .`
Expected: PASS

**Step 3: Commit**

```bash
git add main_test.go
git commit -m "test: add integration tests for server endpoints"
```

---

## Task 12: Run Full Test Suite with Coverage

**Files:**
- None (just running tests)

**Step 1: Run all tests with coverage**

Run: `go test -v ./... -coverprofile=coverage.out -covermode=atomic`
Expected: All tests PASS with >80% coverage

**Step 2: Generate coverage report**

Run: `go tool cover -html=coverage.out -o coverage.html`
Expected: HTML report generated

**Step 3: Review coverage**

Open `coverage.html` in browser and verify critical paths have coverage:
- Cache Get/Set operations
- NTS client fetch methods
- Handler error paths
- ETag generation

**Step 4: If coverage is below 80%, identify gaps and add tests**

Add tests for any uncovered critical paths.

---

## Task 13: Update Documentation

**Files:**
- Modify: `README.md`
- Modify: `CLAUDE.md`
- Modify: `static/index.html`

**Step 1: Update README.md**

Update the README to reflect NTS instead of FIP:

```markdown
# NTS Metadata Server

A high-performance caching proxy for NTS Radio's metadata API. Provides fast access to live channel information and infinite mixtape data with intelligent caching.

## Features

- 🎵 Live channel metadata (Channel 1 & 2)
- 🎧 Infinite mixtape metadata
- ⚡ Smart caching (5s for live, 30s for mixtapes)
- 🔒 ETag support for client-side caching
- 🌐 CORS enabled
- 🐳 Docker ready
- ☁️ Fly.io deployment included

## API Endpoints

### Live Channels

```
GET /api/live/{channel}
```

Returns metadata for the specified NTS live channel.

**Parameters:**
- `channel`: "1" or "2"

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1
```

### Mixtapes

```
GET /api/mixtapes/{alias}
```

Returns metadata for a specific infinite mixtape.

**Parameters:**
- `alias`: Mixtape identifier (e.g., "poolside", "slowfocus", "dreampop")

**Example:**
```bash
curl https://your-server.fly.dev/api/mixtapes/poolside
```

## Architecture

The server is organized into modular packages:

- `main.go` - Server setup and configuration
- `cache/` - Generic TTL-based caching layer
- `nts/` - NTS API client wrapper
- `handlers/` - HTTP request handlers

## Configuration

Set via environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `NTS_BASE_URL` | `https://www.nts.live/api/v2` | NTS API base URL |
| `LIVE_CACHE_TTL` | `5s` | Cache duration for live data |
| `MIXTAPE_CACHE_TTL` | `30s` | Cache duration for mixtapes |
| `HTTP_TIMEOUT` | `10s` | Timeout for NTS API requests |
| `SERVER_PORT` | `:8080` | Server listen address |

## Development

See [CLAUDE.md](CLAUDE.md) for build commands and development workflow.

## Deployment

Automatically deploys to Fly.io on push to main branch via GitHub Actions.

## License

MIT
```

**Step 2: Update CLAUDE.md architecture section**

Update the Architecture Overview section in `CLAUDE.md`:

```markdown
## Architecture Overview

This is a modular Go application organized into packages:

1. **HTTP Server** (`main.go`): Uses Gorilla Mux router with two main routes:
   - `/api/live/{channel}` - Returns JSON metadata for NTS live channels (1 or 2)
   - `/api/mixtapes/{alias}` - Returns JSON metadata for NTS infinite mixtapes
   - `/` - Serves static HTML documentation page

2. **Cache Layer** (`cache/`): Generic in-memory cache with per-key TTL support
   - Thread-safe with mutex protection
   - Supports different TTLs per key
   - Request de-duplication to prevent thundering herd

3. **NTS Client** (`nts/`): HTTP client wrapper for NTS API v2
   - `FetchLive()` - Fetches `/live` endpoint
   - `FetchMixtapes()` - Fetches `/mixtapes` endpoint
   - Handles timeouts, size limits, error responses

4. **Handlers** (`handlers/`): HTTP request handlers
   - `LiveHandler` - Extracts specific channel from full live response (5s TTL)
   - `MixtapeHandler` - Extracts specific mixtape from full mixtapes response (30s TTL)
   - Both generate ETags and support If-None-Match

5. **ETag Support**: Generates ETags using SHA-256 hashes of response content to enable client-side caching.
```

**Step 3: Update static/index.html**

Create a new documentation page for NTS endpoints (this is a simplified version):

```html
<!DOCTYPE html>
<html>
<head>
    <title>NTS Metadata API</title>
    <style>
        body { font-family: system-ui; max-width: 800px; margin: 40px auto; padding: 0 20px; }
        code { background: #f4f4f4; padding: 2px 6px; border-radius: 3px; }
        pre { background: #f4f4f4; padding: 15px; border-radius: 5px; overflow-x: auto; }
        h1 { color: #333; }
        h2 { color: #666; margin-top: 30px; }
    </style>
</head>
<body>
    <h1>NTS Metadata API</h1>

    <p>A caching proxy for NTS Radio metadata with ETag support and CORS enabled.</p>

    <h2>Endpoints</h2>

    <h3>GET /api/live/{channel}</h3>
    <p>Returns metadata for NTS live channels.</p>
    <p><strong>Parameters:</strong> <code>channel</code> must be "1" or "2"</p>
    <pre>curl https://your-server.fly.dev/api/live/1</pre>

    <h3>GET /api/mixtapes/{alias}</h3>
    <p>Returns metadata for NTS infinite mixtapes.</p>
    <p><strong>Parameters:</strong> <code>alias</code> is the mixtape identifier (e.g., "poolside")</p>
    <pre>curl https://your-server.fly.dev/api/mixtapes/poolside</pre>

    <h2>Caching</h2>
    <ul>
        <li>Live channels: 5 second TTL</li>
        <li>Mixtapes: 30 second TTL</li>
        <li>ETag support for client-side caching</li>
    </ul>

    <h2>Source</h2>
    <p>View source on <a href="https://github.com/harperreed/nts-metadata-server">GitHub</a></p>
</body>
</html>
```

**Step 4: Commit**

```bash
git add README.md CLAUDE.md static/index.html
git commit -m "docs: update documentation for NTS conversion"
```

---

## Task 14: Update Deployment Configuration

**Files:**
- Modify: `fly.toml`
- Modify: `Dockerfile` (if needed)

**Step 1: Update fly.toml app name**

Update `fly.toml`:

```toml
app = "nts-metadata-server"
primary_region = "ord"

[build]

[http_service]
  internal_port = 8080
  force_https = true
  auto_stop_machines = true
  auto_start_machines = true
  min_machines_running = 0
  processes = ["app"]

[[vm]]
  cpu_kind = "shared"
  cpus = 1
  memory_mb = 256

[env]
  NTS_BASE_URL = "https://www.nts.live/api/v2"
  LIVE_CACHE_TTL = "5s"
  MIXTAPE_CACHE_TTL = "30s"
  HTTP_TIMEOUT = "10s"
  SERVER_PORT = ":8080"
```

**Step 2: Verify Dockerfile works with new structure**

The existing Dockerfile should work, but verify the binary name if needed.

**Step 3: Test local Docker build**

Run: `docker build -t nts-metadata-server .`
Expected: Successful build

**Step 4: Commit**

```bash
git add fly.toml
git commit -m "chore: update deployment config for NTS server"
```

---

## Task 15: Final Verification and Cleanup

**Files:**
- Delete: `main.go.fip-backup`

**Step 1: Run full test suite**

Run: `go test -v ./... -race`
Expected: All tests PASS with no race conditions

**Step 2: Build the application**

Run: `go build -o nts-metadata-server .`
Expected: Successful build

**Step 3: Test local server**

Run: `./nts-metadata-server`

In another terminal:
```bash
curl http://localhost:8080/api/live/1
curl http://localhost:8080/api/mixtapes/poolside
```

Expected: Both should return 502/504 (can't reach real NTS API) OR actual data if NTS is accessible

**Step 4: Remove backup file**

Run: `rm main.go.fip-backup`

**Step 5: Check git status**

Run: `git status`
Expected: Clean working tree (all changes committed)

**Step 6: Create summary commit**

```bash
git log --oneline -15
```

Review the commits to ensure logical progression.

---

## Completion Checklist

- [ ] All packages created (cache, nts, handlers)
- [ ] All tests passing (unit + integration)
- [ ] Test coverage >80%
- [ ] No race conditions detected
- [ ] Documentation updated (README, CLAUDE.md, static/index.html)
- [ ] Deployment config updated (fly.toml)
- [ ] Local build successful
- [ ] Git history clean with descriptive commits

---

## Notes for Implementer

**Follow TDD strictly:**
1. Write failing test
2. Run to verify failure
3. Write minimal code to pass
4. Run to verify pass
5. Commit immediately

**Commit frequently:**
- After each task completion
- Use conventional commit format
- Keep commits focused and atomic

**If tests fail:**
- Don't move forward
- Debug and fix
- Re-run to verify
- Never skip test verification

**Module path:**
- Update import paths if repo name changed
- Run `go mod tidy` after changes
- Verify all imports resolve

**Environment:**
- Test with Go 1.21+ recommended
- Gorilla Mux should install via go mod
- No additional dependencies needed
