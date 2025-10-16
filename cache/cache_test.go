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
