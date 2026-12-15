// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

const cacheEnvelopeVersion = 2

// MemoryCache is a concurrency-safe, bounded, in-memory [Cache] implementation.
type MemoryCache struct {
	mu            sync.RWMutex
	entries       map[string]memEntry
	maxEntries    int
	maxEntryBytes int64
	clock         func() time.Time
}

type memEntry struct {
	data      []byte
	expiresAt time.Time
}

// NewMemoryCache creates an in-memory [Cache] capped at maxEntries (default 256).
func NewMemoryCache(maxEntries int) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = 256
	}
	return &MemoryCache{
		entries:       make(map[string]memEntry),
		maxEntries:    maxEntries,
		maxEntryBytes: DefaultLimits().MaxCacheEnvelopeBytes,
		clock:         time.Now,
	}
}

// Get retrieves key if present and unexpired.
func (c *MemoryCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.RLock()
	e, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok {
		return nil, false, nil
	}
	if !e.expiresAt.IsZero() && c.clock().After(e.expiresAt) {
		c.mu.Lock()
		delete(c.entries, key)
		c.mu.Unlock()
		return nil, false, nil
	}
	cp := make([]byte, len(e.data))
	copy(cp, e.data)
	return cp, true, nil
}

// Set stores data under key for ttl. Entries exceeding the maximum envelope
// size are rejected with [ErrLimitExceeded].
func (c *MemoryCache) Set(_ context.Context, key string, data []byte, ttl time.Duration) error {
	maxBytes := c.maxEntryBytes
	if maxBytes <= 0 {
		maxBytes = DefaultLimits().MaxCacheEnvelopeBytes
	}
	if int64(len(data)) > maxBytes {
		return &Error{
			Kind:    ErrLimitExceeded,
			Op:      "cache-set",
			Message: fmt.Sprintf("cache entry size %d exceeds maximum %d bytes", len(data), maxBytes),
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.clock()
	if len(c.entries) >= c.maxEntries {
		// Evict expired entries first.
		for k, e := range c.entries {
			if !e.expiresAt.IsZero() && now.After(e.expiresAt) {
				delete(c.entries, k)
			}
		}
		// If still full, evict oldest expiring entry.
		if len(c.entries) >= c.maxEntries {
			var victim string
			var oldest time.Time
			for k, e := range c.entries {
				if victim == "" || e.expiresAt.Before(oldest) {
					victim = k
					oldest = e.expiresAt
				}
			}
			if victim != "" {
				delete(c.entries, victim)
			}
		}
	}

	cp := make([]byte, len(data))
	copy(cp, data)
	var exp time.Time
	if ttl > 0 {
		exp = now.Add(ttl)
	}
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

// FileCache persists feed cache entries as SHA-256-keyed JSON files inside a
// dedicated cache directory using atomic writes, mode 0600 permissions,
// non-blocking regular-file opens (refusing symlinks and special files), and
// bounded reads.
//
// PHP equivalent: SimplePie\Cache\File.
type FileCache struct {
	dir           string
	maxEntryBytes int64
	clock         func() time.Time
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
	return &FileCache{
		dir:           abs,
		maxEntryBytes: DefaultLimits().MaxCacheEnvelopeBytes,
		clock:         time.Now,
	}, nil
}

func (c *FileCache) fileName(key string) string {
	// Always hash the key with SHA-256 so path traversal is impossible.
	return DefaultCacheNameFilter(key) + ".spc"
}

func (c *FileCache) filePath(key string) string {
	return filepath.Join(c.dir, c.fileName(key))
}

func (c *FileCache) maxBytes() int64 {
	if c.maxEntryBytes > 0 {
		return c.maxEntryBytes
	}
	return DefaultLimits().MaxCacheEnvelopeBytes
}

// Get reads the cached entry for key, refusing symlinks and special files,
// bounding read bytes before JSON decoding, and removing expired or corrupt entries.
func (c *FileCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	name := c.fileName(key)
	f, err := openCacheFileSafe(c.dir, name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, &Error{
			Kind:    ErrBlockedURL,
			Op:      "file-cache",
			Message: "cache entry is not a regular file",
		}
	}

	// Account for outer JSON envelope + base64 expansion of Data (~1.34x).
	maxRaw := c.maxBytes()*2 + 4096
	if info.Size() > maxRaw {
		return nil, false, &Error{
			Kind:    ErrLimitExceeded,
			Op:      "file-cache",
			Message: fmt.Sprintf("cache file size %d exceeds maximum %d bytes", info.Size(), maxRaw),
		}
	}

	raw, err := io.ReadAll(io.LimitReader(f, maxRaw+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(raw)) > maxRaw {
		return nil, false, &Error{
			Kind:    ErrLimitExceeded,
			Op:      "file-cache",
			Message: fmt.Sprintf("cache file exceeds maximum %d bytes", maxRaw),
		}
	}

	var env fileCacheEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		_ = c.removeSafe(name)
		return nil, false, nil
	}
	if int64(len(env.Data)) > c.maxBytes() {
		_ = c.removeSafe(name)
		return nil, false, &Error{
			Kind:    ErrLimitExceeded,
			Op:      "file-cache",
			Message: fmt.Sprintf("cache payload size %d exceeds maximum %d bytes", len(env.Data), c.maxBytes()),
		}
	}
	if env.ExpiresAt > 0 && c.clock().Unix() > env.ExpiresAt {
		_ = c.removeSafe(name)
		return nil, false, nil
	}
	return env.Data, true, nil
}

func (c *FileCache) removeSafe(name string) error {
	root, err := os.OpenRoot(c.dir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(name)
}

// Set writes data atomically via a temporary file in the cache directory with
// 0600 permissions and renames it into place.
func (c *FileCache) Set(_ context.Context, key string, data []byte, ttl time.Duration) error {
	if int64(len(data)) > c.maxBytes() {
		return &Error{
			Kind:    ErrLimitExceeded,
			Op:      "file-cache",
			Message: fmt.Sprintf("cache entry size %d exceeds maximum %d bytes", len(data), c.maxBytes()),
		}
	}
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
	err := c.removeSafe(c.fileName(key))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
