# Cookbook

End-to-end recipes for common feed-reading tasks, each backed by compiled tests in `cookbook_test.go` and `laravelfeedparser/cookbook_test.go`.

## Recipe 1: Build a feed preview API route in Laravel for Go

**Goal:** expose an endpoint that accepts a feed URL, blocks private-network SSRF targets with HTTP 422, caches responses in Laravel's cache, and returns sanitised feed items as JSON.

**Setup:** register `laravelfeedparser.New(...)` in `laravel.Options.Packages` and import `github.com/bowerbird-si/laravel-go-feed-parser` for sentinel error matching.

```go
type itemDTO struct {
	Title     string `json:"title"`
	Permalink string `json:"permalink"`
	Date      string `json:"date"`
}

opts := laravel.Options{
	Packages: []laravel.Package{
		laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
			cfg.CacheDuration = 30 * time.Minute
			cfg.Timeout = 10 * time.Second
		}),
	},
	Routes: laravel.Routes{
		API: func(route *routing.Router, _ *config.Config) {
			route.Get("/feeds/preview", func(r *web.Request) *web.Response {
				target := r.URL.Query().Get("url")
				feed, err := laravelfeedparser.Fetch(r, target)
				if err != nil {
					if errors.Is(err, feedparser.ErrBlockedURL) {
						return web.JSON(map[string]string{"error": "URL is not allowed"}).WithStatus(http.StatusUnprocessableEntity)
					}
					return web.JSON(map[string]string{"error": "feed unavailable"}).WithStatus(http.StatusBadGateway)
				}
				items := make([]itemDTO, 0, len(feed.Items()))
				for _, it := range feed.Items() {
					dateStr := ""
					if dt := it.Date(); dt != nil {
						dateStr = dt.UTC().Format(time.RFC3339)
					}
					items = append(items, itemDTO{
						Title:     it.Title(),
						Permalink: it.Permalink(),
						Date:      dateStr,
					})
				}
				return web.JSON(map[string]any{
					"title": feed.Title(),
					"items": items,
				})
			})
		},
	},
}
```

**How it works and pitfalls:**
- `laravelfeedparser.Fetch` validates the URL, blocks loopback/private/link-local targets on the initial request and every redirect, and caches both autodiscovery pointers and feed bodies in Laravel's cache.
- In feature tests, use `httpclienttest.New(app).PreventStrayRequests()` to stub remote feeds without touching the network; `ErrBlockedURL` still fires on private IP literals and metadata URLs.

## Recipe 2: Extract podcast audio, iTunes duration, and Media RSS thumbnails

**Goal:** parse an RSS 2.0 podcast feed and read episode audio URLs, formatted `HH:MM:SS` durations, and thumbnail dimensions.

**Setup:** core package only (`github.com/bowerbird-si/laravel-go-feed-parser`).

```go
feed, err := feedparser.Parse([]byte(podcastXML))
if err != nil {
	return err
}
item := feed.Item(0)
enc := item.Enclosure(0)
if enc != nil {
	fmt.Println("Audio:", enc.Link)
	fmt.Println("Duration:", enc.GetDurationHMS()) // e.g. "42:15"
}
if thumb := item.Thumbnail(); thumb != nil {
	fmt.Println("Thumbnail:", thumb.URL, thumb.Width, thumb.Height)
}
```

**How it works and pitfalls:**
- `enc.GetDurationHMS()` formats raw seconds or `MM:SS` strings into `HH:MM:SS`; read `enc.Duration` (`*int`) for raw seconds.
- Always check `enc != nil` and `thumb != nil`: feeds without enclosures or thumbnails return `nil`.

## Recipe 3: Merge multiple feeds sorted newest-first with a per-feed cap

**Goal:** combine items from several feeds into one chronological timeline while limiting each source to at most one item so a noisy feed cannot crowd out others.

**Setup:** core package only.

```go
a, err := feedparser.Parse([]byte(feedA))
if err != nil {
	return err
}
b, err := feedparser.Parse([]byte(feedB))
if err != nil {
	return err
}

// start=0, end=0 (all), per-feed limit=1
merged := feedparser.MergeItems([]*feedparser.Feed{a, b}, 0, 0, 1)
for _, item := range merged {
	fmt.Println(item.Title(), item.Date())
}
```

**How it works and pitfalls:**
- Each item retains a pointer to its originating `*Feed` via `item.Feed()`, so you can still display the source blog's title alongside each merged entry.
- For remote feeds, `parser.FetchAll(ctx, urls)` fetches each URL, merges all successful feeds, and returns partial errors in a slice rather than failing the whole batch on one broken source.

## Recipe 4: Add a custom date parser and HTTPS domain rewrite

**Goal:** parse a non-standard publisher timestamp format (`YYYY/MM/DD HH:MM`) and automatically upgrade `http://media.example.com` image URLs to `https://`.

**Setup:** core package only.

```go
dp := feedparser.NewDateParser()
dp.AddCallback(func(s string) (time.Time, bool) {
	if tVal, err := time.Parse("2006/01/02 15:04", s); err == nil {
		return tVal.UTC(), true
	}
	return time.Time{}, false
})

san := feedparser.NewSanitizer()
san.HTTPSDomains = []string{"media.example.com"}

p, err := feedparser.New(
	feedparser.WithSanitizer(san),
	feedparser.WithDateParser(dp),
)
if err != nil {
	return err
}
feed, err := p.ParseBytes([]byte(raw), "https://example.com/feed.xml")
```

**How it works and pitfalls:**
- Custom date callbacks run before the built-in W3C-DTF, RFC 2822, RFC 850, and asctime parsers, so you can handle publisher-specific formats first.
- `Sanitizer.HTTPSDomains` matches hostnames case-insensitively and preserves paths, query strings, and fragments.

## Recipe 5: Cache feeds on disk with conditional 304 and stale fallback

**Goal:** run a standalone Go CLI or worker that caches fetched feeds on disk, revalidates with `ETag` / `Last-Modified`, and serves stale cached content during upstream 5xx outages.

**Setup:** core package only.

```go
fc, err := feedparser.NewFileCache("/var/cache/my-reader")
if err != nil {
	return err
}

p, err := feedparser.New(
	feedparser.WithCache(fc),
	feedparser.WithCacheDuration(15*time.Minute),
	feedparser.WithForceCacheFallback(true),
)
if err != nil {
	return err
}

feed, err := p.Fetch(ctx, "https://example.com/feed.xml")
```

**How it works and pitfalls:**
- `FileCache` hashes every key with SHA-256 and writes atomically via temporary files with mode `0600`, so untrusted URLs cannot cause path traversal.
- `WithForceCacheFallback(true)` serves the last valid cached entry when a conditional refresh fails due to a network error or non-2xx HTTP status.
