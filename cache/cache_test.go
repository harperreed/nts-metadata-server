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
