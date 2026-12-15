package feedparser_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

const sampleRSSFeed = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Synthetic Live Feed</title>
    <link>https://example.com/</link>
    <description>Synthetic test feed</description>
    <item>
      <title>Entry One</title>
      <link>https://example.com/1</link>
      <pubDate>Tue, 15 Dec 2026 10:00:00 GMT</pubDate>
      <description>Hello world</description>
    </item>
  </channel>
</rss>`

func TestFetchConditional304AndCacheAndPermanent301(t *testing.T) {
	var hits atomic.Int32
	var sawIfNoneMatch atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("/old.xml", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/feed.xml", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/feed.xml", func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("If-None-Match") == `"v1"` {
			sawIfNoneMatch.Store(true)
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Last-Modified", "Tue, 15 Dec 2026 10:00:00 GMT")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	memCache := feedparser.NewMemoryCache(32)

	p, err := feedparser.New(
		feedparser.WithAllowPrivateNetworks(true),
		feedparser.WithCache(memCache),
		feedparser.WithCacheDuration(5*time.Minute),
		feedparser.WithClock(clock),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	// 1. First fetch follows 301 redirect and caches under final URL.
	f1, err := p.Fetch(context.Background(), srv.URL+"/old.xml")
	if err != nil {
		t.Fatalf("Fetch 1: %v", err)
	}
	if f1.Title() != "Synthetic Live Feed" {
		t.Fatalf("title = %q", f1.Title())
	}
	if f1.SubscribeURL(true) != srv.URL+"/feed.xml" {
		t.Errorf("permanent URL = %q, want %q", f1.SubscribeURL(true), srv.URL+"/feed.xml")
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 hit, got %d", hits.Load())
	}

	// 2. Second fetch directly against final URL hits fresh cache (no HTTP call).
	f2, err := p.Fetch(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("Fetch 2: %v", err)
	}
	if f2.Title() != "Synthetic Live Feed" {
		t.Fatalf("cached title = %q", f2.Title())
	}
	if hits.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 HTTP call), got %d", hits.Load())
	}

	// 3. Advance clock past TTL; parser sends If-None-Match and handles 304.
	now = now.Add(6 * time.Minute)
	f3, err := p.Fetch(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("Fetch 3 (304): %v", err)
	}
	if !sawIfNoneMatch.Load() {
		t.Errorf("expected conditional If-None-Match header")
	}
	if f3.StatusCode() != http.StatusNotModified {
		t.Errorf("status = %d, want 304", f3.StatusCode())
	}
	if f3.Title() != "Synthetic Live Feed" {
		t.Errorf("304 cached title = %q", f3.Title())
	}
}

func TestFetchForceCacheFallback(t *testing.T) {
	var fail atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	}))
	defer srv.Close()

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	p, err := feedparser.New(
		feedparser.WithAllowPrivateNetworks(true),
		feedparser.WithCache(feedparser.NewMemoryCache(8)),
		feedparser.WithCacheDuration(1*time.Minute),
		feedparser.WithForceCacheFallback(true),
		feedparser.WithClock(func() time.Time { return now }),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, err := p.Fetch(context.Background(), srv.URL+"/feed.xml"); err != nil {
		t.Fatalf("initial fetch: %v", err)
	}
	fail.Store(true)
	now = now.Add(90 * time.Second)
	f, err := p.Fetch(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("expected cache fallback on 503, got error: %v", err)
	}
	if f.Title() != "Synthetic Live Feed" {
		t.Fatalf("fallback title = %q", f.Title())
	}
}

func TestAutodiscoveryEndToEndAndForceFeed(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html><html><head>
			<link rel="alternate" type="application/rss+xml" href="/feeds/main.xml" title="Main RSS">
		</head><body><a href="/other.rss">Other</a></body></html>`))
	})
	mux.HandleFunc("/body-only", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><body><a href="/feeds/main.rss">RSS</a></body></html>`))
	})
	mux.HandleFunc("/feeds/main.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	mux.HandleFunc("/feeds/main.rss", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	mux.HandleFunc("/mislabelled", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	// Link autodiscovery
	feed, err := feedparser.Fetch(context.Background(), srv.URL+"/", feedparser.WithAllowPrivateNetworks(true))
	if err != nil {
		t.Fatalf("Fetch via autodiscovery: %v", err)
	}
	if feed.Title() != "Synthetic Live Feed" {
		t.Errorf("title = %q", feed.Title())
	}
	if len(feed.DiscoveredFeeds()) != 1 {
		t.Errorf("expected 1 discovered feed, got %d", len(feed.DiscoveredFeeds()))
	}

	// Extension autodiscovery
	discovered, err := feedparser.Discover(context.Background(), srv.URL+"/body-only", feedparser.WithAllowPrivateNetworks(true))
	if err != nil {
		t.Fatalf("Discover body extension: %v", err)
	}
	if len(discovered) != 1 || discovered[0].URL != srv.URL+"/feeds/main.rss" {
		t.Fatalf("unexpected discovered feeds: %+v", discovered)
	}

	// ForceFeed bypasses Content-Type sniffing on text/plain
	if _, err := feedparser.Fetch(context.Background(), srv.URL+"/mislabelled", feedparser.WithAllowPrivateNetworks(true)); !errors.Is(err, feedparser.ErrAutodiscoveryFailed) {
		t.Fatalf("expected ErrAutodiscoveryFailed without ForceFeed, got %v", err)
	}
	forced, err := feedparser.Fetch(context.Background(), srv.URL+"/mislabelled", feedparser.WithAllowPrivateNetworks(true), feedparser.WithForceFeed(true))
	if err != nil {
		t.Fatalf("expected ForceFeed to succeed, got %v", err)
	}
	if forced.Title() != "Synthetic Live Feed" {
		t.Errorf("forced title = %q", forced.Title())
	}
}

func TestFetchAllAndOutputEncodingAndCustomDateCallback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	}))
	defer srv.Close()

	p, err := feedparser.New(
		feedparser.WithAllowPrivateNetworks(true),
		feedparser.WithOutputEncoding("ISO-8859-1"),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	merged, errs := p.FetchAll(context.Background(), []string{srv.URL + "/a", "file:///etc/passwd"})
	if merged == nil || len(merged.Items()) != 1 {
		t.Fatalf("expected 1 merged item, got %v", merged)
	}
	if len(errs) != 1 || !errors.Is(errs[0], feedparser.ErrBlockedURL) {
		t.Fatalf("expected 1 ErrBlockedURL, got %v", errs)
	}
	if merged.Encoding() != "ISO-8859-1" {
		t.Errorf("encoding = %q, want ISO-8859-1", merged.Encoding())
	}

	// Custom DateParser callback
	dp := feedparser.NewDateParser()
	want := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	dp.AddCallback(func(s string) (time.Time, bool) {
		if s == "CUSTOM-EPOCH" {
			return want, true
		}
		return time.Time{}, false
	})
	got, ok := dp.Parse("CUSTOM-EPOCH")
	if !ok || !got.Equal(want) {
		t.Fatalf("custom date callback failed: ok=%v got=%v", ok, got)
	}
}
