// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).

package feedparser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Cache stores and retrieves serialised feed cache entries.
//
// PHP equivalent: SimplePie\Cache\DataCache and PSR-16 SimpleCache.
type Cache interface {
	Get(ctx context.Context, key string) ([]byte, bool, error)
	Set(ctx context.Context, key string, data []byte, ttl time.Duration) error
	Delete(ctx context.Context, key string) error
}

// NameFilter transforms a feed URL into a cache key.
//
// PHP equivalent: SimplePie\Cache\NameFilter.
type NameFilter func(key string) string

// DefaultCacheNameFilter hashes keys with SHA-256 so cache keys are safe,
// fixed-length ASCII tokens free of path separators or credentials.
func DefaultCacheNameFilter(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// cachedFeedEntry is the JSON envelope persisted in [Cache].
type cachedFeedEntry struct {
	Version      int         `json:"version"`
	URL          string      `json:"url"`
	FeedURL      string      `json:"feed_url,omitempty"`
	FinalURL     string      `json:"final_url,omitempty"`
	PermanentURL string      `json:"permanent_url,omitempty"`
	StatusCode   int         `json:"status_code,omitempty"`
	Headers      http.Header `json:"headers,omitempty"`
	RawBody      []byte      `json:"raw_body,omitempty"`
	ExpiresAt    int64       `json:"expires_at"`
}

const cacheEnvelopeVersion = 1

// MemoryCache is a concurrency-safe, bounded, in-memory [Cache] implementation.
type MemoryCache struct {
	mu         sync.RWMutex
	entries    map[string]memEntry
	maxEntries int
	clock      func() time.Time
}

type memEntry struct {
	data      []byte
	expiresAt time.Time
}

// NewMemoryCache returns a [*MemoryCache]. If maxEntries <= 0, it defaults to 1024.
func NewMemoryCache(maxEntries int) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = 1024
	}
	return &MemoryCache{
		entries:    make(map[string]memEntry),
		maxEntries: maxEntries,
		clock:      time.Now,
	}
}

// Get returns the cached bytes for key if present and unexpired.
func (c *MemoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	if !entry.expiresAt.IsZero() && c.clock().After(entry.expiresAt) {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
		return nil, false, nil
	}
	cp := make([]byte, len(entry.data))
	copy(cp, entry.data)
	return cp, true, nil
}

// Set stores data under key for ttl. When at capacity, expired entries are
// evicted first, then an arbitrary existing entry is evicted.
func (c *MemoryCache) Set(_ context.Context, key string, data []byte, ttl time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.clock()
	if _, exists := c.entries[key]; !exists && len(c.entries) >= c.maxEntries {
		for k, v := range c.entries {
			if !v.expiresAt.IsZero() && now.After(v.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxEntries {
			for k := range c.entries {
				delete(c.entries, k)
				break
			}
		}
	}
	var exp time.Time
	if ttl > 0 {
		exp = now.Add(ttl)
	}
	cp := make([]byte, len(data))
	copy(cp, data)
	c.entries[key] = memEntry{data: cp, expiresAt: exp}
	return nil
}

// Delete removes key from the cache.
func (c *MemoryCache) Delete(_ context.Context, key string) error {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
	return nil
}

// FileCache stores feed cache entries as atomic mode-0600 files inside a
// dedicated directory. Cache filenames are SHA-256 hashed to prevent path
// traversal.
//
// PHP equivalent: SimplePie\Cache\File.
type FileCache struct {
	dir   string
	clock func() time.Time
}

type fileCacheEnvelope struct {
	ExpiresAt int64  `json:"expires_at"`
	Data      []byte `json:"data"`
}

// NewFileCache creates a [*FileCache] rooted at dir.
func NewFileCache(dir string) (*FileCache, error) {
	if dir == "" {
		return nil, &Error{Kind: ErrInvalidConfig, Op: "file-cache", Message: "cache directory cannot be empty"}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, &Error{Kind: ErrInvalidConfig, Op: "file-cache", Message: err.Error(), Err: err}
	}
	if err := os.MkdirAll(abs, 0o700); err != nil {
		return nil, &Error{Kind: ErrInvalidConfig, Op: "file-cache", Message: err.Error(), Err: err}
	}
	return &FileCache{dir: abs, clock: time.Now}, nil
}

func (c *FileCache) filePath(key string) string {
	// Always hash the key with SHA-256 so path traversal is impossible.
	return filepath.Join(c.dir, DefaultCacheNameFilter(key)+".spc")
}

// Get reads the cached entry for key, removing it if expired.
func (c *FileCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	p := c.filePath(key)
	raw, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var env fileCacheEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		_ = os.Remove(p)
		return nil, false, nil
	}
	if env.ExpiresAt > 0 && c.clock().Unix() > env.ExpiresAt {
		_ = os.Remove(p)
		return nil, false, nil
	}
	return env.Data, true, nil
}

// Set writes data atomically via a temporary file in the cache directory with
// 0600 permissions and renames it into place.
func (c *FileCache) Set(_ context.Context, key string, data []byte, ttl time.Duration) error {
	var exp int64
	if ttl > 0 {
		exp = c.clock().Add(ttl).Unix()
	}
	payload, err := json.Marshal(fileCacheEnvelope{ExpiresAt: exp, Data: data})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(c.dir, ".spc-*.tmp")
	if err != nil {
		return fmt.Errorf("feedparser: create cache temp file: %w", err)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(payload); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, c.filePath(key)); err != nil {
		return err
	}
	ok = true
	return nil
}

// Delete removes the cached file for key if present.
func (c *FileCache) Delete(_ context.Context, key string) error {
	err := os.Remove(c.filePath(key))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
