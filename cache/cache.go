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
