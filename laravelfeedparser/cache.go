package laravelfeedparser

import (
	"context"
	"fmt"
	"time"

	"go.laravel.com/cache"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

// laravelCache adapts Laravel for Go's [cache.Cache] to [feedparser.Cache].
// It resolves the configured cache store (default or named) from ctx on each
// call so parallel tests and multiple application instances remain isolated,
// and bounds read/written cache payloads.
type laravelCache struct {
	store         string
	prefix        string
	maxEntryBytes int64
}

func newLaravelCache(store, prefix string, maxEntryBytes int64) *laravelCache {
	if maxEntryBytes <= 0 {
		maxEntryBytes = feedparser.DefaultLimits().MaxCacheEnvelopeBytes
	}
	return &laravelCache{
		store:         store,
		prefix:        prefix,
		maxEntryBytes: maxEntryBytes,
	}
}

func (c *laravelCache) cacheFor(ctx context.Context) *cache.Cache {
	if c.store != "" {
		return cache.Use(c.store)
	}
	return cache.From(ctx)
}

func (c *laravelCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	raw, ok, err := c.cacheFor(ctx).Get[[]byte](ctx, c.prefix+key)
	if err != nil || !ok {
		return nil, false, err
	}
	if int64(len(raw)) > c.maxEntryBytes {
		_ = c.cacheFor(ctx).Forget(ctx, c.prefix+key)
		return nil, false, &feedparser.Error{
			Kind:    feedparser.ErrLimitExceeded,
			Op:      "cache-get",
			Message: fmt.Sprintf("cached entry size %d exceeds maximum %d bytes", len(raw), c.maxEntryBytes),
		}
	}
	return raw, true, nil
}

func (c *laravelCache) Set(ctx context.Context, key string, data []byte, ttl time.Duration) error {
	if int64(len(data)) > c.maxEntryBytes {
		return &feedparser.Error{
			Kind:    feedparser.ErrLimitExceeded,
			Op:      "cache-set",
			Message: fmt.Sprintf("cache entry size %d exceeds maximum %d bytes", len(data), c.maxEntryBytes),
		}
	}
	return c.cacheFor(ctx).Put(ctx, c.prefix+key, data, ttl)
}

func (c *laravelCache) Delete(ctx context.Context, key string) error {
	return c.cacheFor(ctx).Forget(ctx, c.prefix+key)
}
