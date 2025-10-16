# Now Playing Feature Implementation Plan

> **For Claude:** Use `${SUPERPOWERS_SKILLS_ROOT}/skills/collaboration/executing-plans/SKILL.md` to implement this plan task-by-task.

**Goal:** Add "now playing" track information to live channel endpoints

**Architecture:** Enhance existing handlers to fetch tracklists from NTS API and calculate current track. Add dedicated `/api/live/{channel}/now-playing` endpoint. Graceful degradation when tracklist unavailable.

**Tech Stack:** Go, existing NTS client, existing cache layer, existing handlers

---

## Task 1: Add FetchTracklist to NTS Client

**Files:**
- Modify: `nts/client.go`
- Modify: `nts/client_test.go`

**Step 1: Write failing test for tracklist fetch**

Add to `nts/client_test.go`:

```go
func TestFetchTracklist(t *testing.T) {
	mockResp := `[{"artist":"Hanan Townshend","title":"Water Theme No. 1","offset":143,"duration":212}]`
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

	url := "https://www.nts.live/api/v2/shows/test/episodes/test/tracklist"
	data, err := client.FetchTracklist(url)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if string(data) != mockResp {
		t.Errorf("Expected %s, got %s", mockResp, string(data))
	}
}

func TestFetchTracklistError(t *testing.T) {
	client := &Client{
		baseURL: "https://test.nts.live/api/v2",
		httpClient: &mockHTTPClient{
			err: fmt.Errorf("network error"),
		},
		timeout:         10,
		maxResponseSize: 5 * 1024 * 1024,
	}

	url := "https://www.nts.live/api/v2/shows/test/episodes/test/tracklist"
	_, err := client.FetchTracklist(url)
	if err == nil {
		t.Error("Expected error for network failure")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./nts -v -run TestFetchTracklist`
Expected: FAIL with "undefined: Client.FetchTracklist"

**Step 3: Implement FetchTracklist method**

Add to `nts/client.go`:

```go
func (c *Client) FetchTracklist(url string) ([]byte, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, fmt.Errorf("error creating tracklist request: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	req = req.WithContext(ctx)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("error fetching tracklist: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("received non-200 status from tracklist: %d", resp.StatusCode)
	}

	limitedReader := io.LimitReader(resp.Body, c.maxResponseSize)
	data, err := io.ReadAll(limitedReader)
	if err != nil {
		return nil, fmt.Errorf("error reading tracklist response: %v", err)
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
git commit -m "feat: add tracklist fetching to NTS client"
```

---

## Task 2: Create Track Calculation Helper

**Files:**
- Create: `handlers/tracklist.go`
- Create: `handlers/tracklist_test.go`

**Step 1: Write failing tests for track calculation**

Create `handlers/tracklist_test.go`:

```go
// ABOUTME: Tests for tracklist and current track calculation logic
// ABOUTME: Validates track timing calculations with actual and estimated offsets
package handlers

import (
	"testing"
	"time"
)

func TestCalculateCurrentTrack(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", Offset: 0, Duration: 100},
		{Artist: "Artist 2", Title: "Track 2", Offset: 100, Duration: 150},
		{Artist: "Artist 3", Title: "Track 3", Offset: 250, Duration: 200},
	}

	startTime := time.Now().Add(-120 * time.Second) // 120 seconds ago

	track := calculateCurrentTrack(tracks, startTime)
	if track == nil {
		t.Fatal("Expected track, got nil")
	}
	if track.Title != "Track 2" {
		t.Errorf("Expected Track 2, got %s", track.Title)
	}
}

func TestCalculateCurrentTrackNoMatch(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", Offset: 0, Duration: 100},
	}

	startTime := time.Now().Add(-200 * time.Second) // 200 seconds ago, after track ended

	track := calculateCurrentTrack(tracks, startTime)
	if track != nil {
		t.Errorf("Expected nil, got track: %s", track.Title)
	}
}

func TestCalculateCurrentTrackWithEstimates(t *testing.T) {
	tracks := []Track{
		{Artist: "Artist 1", Title: "Track 1", OffsetEstimate: 0, DurationEstimate: 100},
		{Artist: "Artist 2", Title: "Track 2", OffsetEstimate: 100, DurationEstimate: 150},
	}

	startTime := time.Now().Add(-120 * time.Second)

	track := calculateCurrentTrack(tracks, startTime)
	if track == nil {
		t.Fatal("Expected track, got nil")
	}
	if track.Title != "Track 2" {
		t.Errorf("Expected Track 2, got %s", track.Title)
	}
}

func TestCalculateCurrentTrackEmptyList(t *testing.T) {
	var tracks []Track
	startTime := time.Now()

	track := calculateCurrentTrack(tracks, startTime)
	if track != nil {
		t.Error("Expected nil for empty tracklist")
	}
}
```

**Step 2: Run test to verify it fails**

Run: `go test ./handlers -v -run TestCalculate`
Expected: FAIL with "undefined: Track" and "undefined: calculateCurrentTrack"

**Step 3: Implement Track struct and calculateCurrentTrack**

Create `handlers/tracklist.go`:

```go
// ABOUTME: Tracklist and current track calculation utilities
// ABOUTME: Handles track timing logic for "now playing" feature
package handlers

import (
	"time"
)

// Track represents a single track in a tracklist
type Track struct {
	Artist           string `json:"artist"`
	Title            string `json:"title"`
	UID              string `json:"uid,omitempty"`
	Offset           int    `json:"offset,omitempty"`
	Duration         int    `json:"duration,omitempty"`
	OffsetEstimate   int    `json:"offset_estimate,omitempty"`
	DurationEstimate int    `json:"duration_estimate,omitempty"`
}

// calculateCurrentTrack finds the track currently playing based on elapsed time
func calculateCurrentTrack(tracks []Track, startTime time.Time) *Track {
	if len(tracks) == 0 {
		return nil
	}

	elapsed := int(time.Since(startTime).Seconds())

	for i := range tracks {
		track := &tracks[i]

		// Use actual offset/duration if available, otherwise use estimates
		offset := track.Offset
		if offset == 0 && track.OffsetEstimate > 0 {
			offset = track.OffsetEstimate
		}

		duration := track.Duration
		if duration == 0 && track.DurationEstimate > 0 {
			duration = track.DurationEstimate
		}

		// Check if current time falls within this track's window
		if elapsed >= offset && elapsed < (offset+duration) {
			return track
		}
	}

	return nil
}
```

**Step 4: Run test to verify it passes**

Run: `go test ./handlers -v -run TestCalculate`
Expected: PASS

**Step 5: Commit**

```bash
git add handlers/tracklist.go handlers/tracklist_test.go
git commit -m "feat: add track calculation helper for now playing"
```

---

## Task 3: Enhance LiveHandler with Now Playing

**Files:**
- Modify: `handlers/live.go`
- Modify: `handlers/handlers_test.go`

**Step 1: Write failing test for now playing in live handler**

Add to `handlers/handlers_test.go`:

```go
func TestLiveHandlerWithNowPlaying(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Add(-120*time.Second).Format(time.RFC3339) + `","links":[{"rel":"tracklist","href":"https://nts.live/api/tracklist"}]}}]}`)
	mockTracklistData := []byte(`[{"artist":"Test Artist","title":"Test Track","offset":100,"duration":150}]`)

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
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Format(time.RFC3339) + `","links":[]}}]}`)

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
```

**Step 2: Update mockNTSClient to support FetchTracklist**

Add to `handlers/handlers_test.go`:

```go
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
```

**Step 3: Run test to verify it fails**

Run: `go test ./handlers -v -run TestLiveHandlerWith`
Expected: FAIL (tests won't find now_playing field)

**Step 4: Enhance LiveHandler.ServeHTTP to add now_playing**

Modify `handlers/live.go` - add after extracting channel data and before caching:

```go
// After marshaling channelData, before caching:

// Try to add now_playing information
data = h.addNowPlaying(data, channelData)
```

Add new method to LiveHandler:

```go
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

	// Check for tracklist link
	links, ok := now["links"].([]interface{})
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
	var tracks []Track
	if err := json.Unmarshal(tracklistData, &tracks); err != nil {
		log.Printf("Error parsing tracklist: %v", err)
		return channelJSON // Graceful degradation
	}

	// Calculate current track
	currentTrack := calculateCurrentTrack(tracks, startTime)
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
```

Update interface in `handlers/live.go`:

```go
type NTSClientInterface interface {
	FetchLive() ([]byte, error)
	FetchMixtapes() ([]byte, error)
	FetchTracklist(url string) ([]byte, error)
}
```

**Step 5: Run test to verify it passes**

Run: `go test ./handlers -v`
Expected: PASS

**Step 6: Commit**

```bash
git add handlers/
git commit -m "feat: add now playing track to live channel endpoint"
```

---

## Task 4: Create NowPlaying Handler

**Files:**
- Create: `handlers/nowplaying.go`
- Modify: `handlers/handlers_test.go`

**Step 1: Write failing test for now playing handler**

Add to `handlers/handlers_test.go`:

```go
func TestNowPlayingHandler(t *testing.T) {
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Add(-120*time.Second).Format(time.RFC3339) + `","links":[{"rel":"tracklist","href":"https://nts.live/api/tracklist"}]}}]}`)
	mockTracklistData := []byte(`[{"artist":"Test Artist","title":"Test Track","offset":100,"duration":150}]`)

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
	mockLiveData := []byte(`{"results":[{"channel_name":"1","now":{"broadcast_title":"Test","start_timestamp":"` + time.Now().Format(time.RFC3339) + `","links":[]}}]}`)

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
```

**Step 2: Run test to verify it fails**

Run: `go test ./handlers -v -run TestNowPlaying`
Expected: FAIL with "undefined: NewNowPlayingHandler"

**Step 3: Implement NowPlayingHandler**

Create `handlers/nowplaying.go`:

```go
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

	// Check for tracklist link
	links, ok := now["links"].([]interface{})
	if !ok {
		return nil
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
		return nil
	}

	// Fetch tracklist
	tracklistData, err := h.client.FetchTracklist(tracklistURL)
	if err != nil {
		log.Printf("Error fetching tracklist: %v", err)
		return nil
	}

	// Parse tracklist
	var tracks []Track
	if err := json.Unmarshal(tracklistData, &tracks); err != nil {
		log.Printf("Error parsing tracklist: %v", err)
		return nil
	}

	// Calculate current track
	return calculateCurrentTrack(tracks, startTime)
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
```

**Step 4: Run test to verify it passes**

Run: `go test ./handlers -v`
Expected: PASS

**Step 5: Commit**

```bash
git add handlers/
git commit -m "feat: add dedicated now-playing endpoint"
```

---

## Task 5: Add Route to Main Server

**Files:**
- Modify: `main.go`

**Step 1: Add now-playing handler and route**

Modify `main.go` after creating `liveHandler`:

```go
	// Create handlers
	liveHandler := handlers.NewLiveHandler(sharedCache, ntsClient, liveCacheTTL)
	mixtapeHandler := handlers.NewMixtapeHandler(sharedCache, ntsClient, mixtapeCacheTTL)
	nowPlayingHandler := handlers.NewNowPlayingHandler(sharedCache, ntsClient, liveCacheTTL)

	// Setup router
	router := mux.NewRouter()
	router.Handle("/api/live/{channel}", liveHandler).Methods("GET")
	router.Handle("/api/live/{channel}/now-playing", nowPlayingHandler).Methods("GET")
	router.Handle("/api/mixtapes/{alias}", mixtapeHandler).Methods("GET")
	router.PathPrefix("/").Handler(http.FileServer(http.Dir("./static/")))
```

**Step 2: Build and verify**

Run: `go build -o nts-metadata-server .`
Expected: Successful build

**Step 3: Run tests**

Run: `go test -v ./...`
Expected: All tests PASS

**Step 4: Commit**

```bash
git add main.go
git commit -m "feat: add now-playing route to main server"
```

---

## Task 6: Update Documentation

**Files:**
- Modify: `README.md`
- Modify: `static/index.html`

**Step 1: Update README.md**

Add to API Endpoints section:

```markdown
### Live Channels

```
GET /api/live/{channel}
```

Returns metadata for the specified NTS live channel, including current "now playing" track when available.

**Parameters:**
- `channel`: "1" or "2"

**Response includes:**
- All standard NTS channel metadata
- `now_playing` field (when tracklist available): `{"artist": "...", "title": "...", "offset": 123, "duration": 234}`

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1
```

### Now Playing Track

```
GET /api/live/{channel}/now-playing
```

Returns only the currently playing track for a live channel.

**Parameters:**
- `channel`: "1" or "2"

**Response:**
- Track object: `{"artist": "...", "title": "...", "offset": 143, "duration": 212}`
- Or: `{"now_playing": null}` if no track available

**Example:**
```bash
curl https://your-server.fly.dev/api/live/1/now-playing
```
```

**Step 2: Update static/index.html**

Add after the `/api/live/{channel}` section:

```html
    <h3>GET /api/live/{channel}/now-playing</h3>
    <p>Returns the currently playing track for a live channel.</p>
    <p><strong>Parameters:</strong> <code>channel</code> must be "1" or "2"</p>
    <p><strong>Returns:</strong> Track object with artist, title, offset, and duration</p>
    <pre>curl https://your-server.fly.dev/api/live/1/now-playing</pre>
```

**Step 3: Commit**

```bash
git add README.md static/index.html
git commit -m "docs: add now-playing endpoint documentation"
```

---

## Task 7: Final Testing and Verification

**Files:**
- None (testing only)

**Step 1: Run full test suite with coverage**

Run: `go test -v ./... -coverprofile=coverage.out -covermode=atomic`
Expected: All tests PASS

**Step 2: Generate coverage report**

Run: `go tool cover -html=coverage.out -o coverage.html`
Expected: HTML report generated

**Step 3: Build application**

Run: `go build -o nts-metadata-server .`
Expected: Successful build

**Step 4: Test with local server (optional)**

Run: `./nts-metadata-server`

In another terminal:
```bash
curl http://localhost:8080/api/live/1
curl http://localhost:8080/api/live/1/now-playing
```

Expected: Both return valid responses (may include now_playing if NTS has tracklist)

**Step 5: Verify git status**

Run: `git status`
Expected: Clean working tree

**Step 6: Review commits**

Run: `git log --oneline -7`
Expected: See all 6 commits for this feature

---

## Completion Checklist

- [ ] FetchTracklist added to NTS client
- [ ] Track calculation helper implemented and tested
- [ ] LiveHandler enhanced with now_playing
- [ ] NowPlayingHandler created and tested
- [ ] Routes added to main server
- [ ] Documentation updated
- [ ] All tests passing
- [ ] Coverage maintained or improved
- [ ] Git history clean

---

## Notes

- Graceful degradation: missing tracklist doesn't break the API
- Caching: tracklists use same 5s TTL as live data
- Error handling: all failures log and degrade gracefully
- Backward compatible: existing `/api/live/{channel}` clients get bonus field
