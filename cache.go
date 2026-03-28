package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const cacheTTL = 7 * 24 * time.Hour

type cacheEntry struct {
	Insight  PaperInsight `json:"insight"`
	CachedAt int64        `json:"cached_at"`
}

// Cache is a simple JSON file-based cache for paper insights.
type Cache struct {
	mu      sync.RWMutex
	entries map[string]cacheEntry
	path    string
}

func loadCache() *Cache {
	c := &Cache{
		entries: make(map[string]cacheEntry),
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return c
	}

	dir := filepath.Join(home, ".radar")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return c
	}
	c.path = filepath.Join(dir, "cache.json")

	data, err := os.ReadFile(c.path)
	if err != nil {
		return c // first run, no cache yet
	}

	json.Unmarshal(data, &c.entries) //nolint
	return c
}

func (c *Cache) get(id string) (PaperInsight, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	e, ok := c.entries[id]
	if !ok {
		return PaperInsight{}, false
	}
	if time.Since(time.Unix(e.CachedAt, 0)) > cacheTTL {
		return PaperInsight{}, false
	}
	return e.Insight, true
}

func (c *Cache) set(id string, insight PaperInsight) {
	if insight.Error != nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[id] = cacheEntry{
		Insight:  insight,
		CachedAt: time.Now().Unix(),
	}
}

func (c *Cache) save() {
	if c.path == "" {
		return
	}
	c.mu.RLock()
	defer c.mu.RUnlock()

	data, err := json.MarshalIndent(c.entries, "", "  ")
	if err != nil {
		return
	}
	os.WriteFile(c.path, data, 0644) //nolint
}

func (c *Cache) purge() {
	c.mu.Lock()
	defer c.mu.Unlock()

	cutoff := time.Now().Add(-cacheTTL).Unix()
	for id, e := range c.entries {
		if e.CachedAt < cutoff {
			delete(c.entries, id)
		}
	}
}
