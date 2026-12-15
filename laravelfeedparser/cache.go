package laravelfeedparser

import (
	"context"
	"time"

	"go.laravel.com/cache"
)

// laravelCache adapts Laravel for Go's [cache.Cache] to [feedparser.Cache].
// It resolves the configured cache store (default or named) from ctx on each
// call so parallel tests and multiple application instances remain isolated.
type laravelCache struct {
	store  string
	prefix string
}

func newLaravelCache(store, prefix string) *laravelCache {
	return &laravelCache{
		store:  store,
		prefix: prefix,
	}
}

func (c *laravelCache) cacheFor(ctx context.Context) *cache.Cache {
	if c.store != "" {
		return cache.Use(c.store)
	}
	return cache.From(ctx)
}

func (c *laravelCache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	return c.cacheFor(ctx).Get[[]byte](ctx, c.prefix+key)
}

func (c *laravelCache) Set(ctx context.Context, key string, data []byte, ttl time.Duration) error {
	return c.cacheFor(ctx).Put(ctx, c.prefix+key, data, ttl)
}

func (c *laravelCache) Delete(ctx context.Context, key string) error {
	return c.cacheFor(ctx).Forget(ctx, c.prefix+key)
}
