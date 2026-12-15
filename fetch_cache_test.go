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

func TestFetchAllRepeatedAccessors(t *testing.T) {
	t.Parallel()

	const feedB = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Feed B</title>
  <item><title>Entry Two</title><link>https://example.com/2</link><pubDate>Wed, 16 Dec 2026 10:00:00 GMT</pubDate></item>
</channel></rss>`

	mux := http.NewServeMux()
	mux.HandleFunc("/a.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	mux.HandleFunc("/b.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(feedB))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	p, err := feedparser.New(feedparser.WithAllowPrivateNetworks(true))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	merged, errs := p.FetchAll(context.Background(), []string{srv.URL + "/a.xml", srv.URL + "/b.xml"})
	if len(errs) != 0 {
		t.Fatalf("unexpected FetchAll errors: %v", errs)
	}
	// Call multiple accessors repeatedly to ensure ItemsSlice caches the complete merged list.
	if qty := merged.ItemQuantity(0); qty != 2 {
		t.Fatalf("first ItemQuantity = %d, want 2", qty)
	}
	items1 := merged.Items()
	if len(items1) != 2 || items1[0].Title() != "Entry Two" || items1[1].Title() != "Entry One" {
		t.Fatalf("first Items() = %d items", len(items1))
	}
	if it0 := merged.Item(0); it0 == nil || it0.Title() != "Entry Two" {
		t.Fatalf("Item(0) after Items() = %v", it0)
	}
	if it1 := merged.Item(1); it1 == nil || it1.Title() != "Entry One" {
		t.Fatalf("Item(1) after Items() = %v", it1)
	}
	if sliced := merged.ItemsSlice(1, 1); len(sliced) != 1 || sliced[0].Title() != "Entry One" {
		t.Fatalf("ItemsSlice(1,1) = %v", sliced)
	}
	if qty2 := merged.ItemQuantity(0); qty2 != 2 {
		t.Fatalf("second ItemQuantity = %d, want 2", qty2)
	}
}

func TestAutodiscoveryPointerExpiry(t *testing.T) {
	t.Parallel()

	var targetFeed atomic.Value
	targetFeed.Store("/v1.xml")
	var htmlHits atomic.Int32

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		htmlHits.Add(1)
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<!doctype html><html><head><link rel="alternate" type="application/rss+xml" href="` + targetFeed.Load().(string) + `"></head></html>`))
	})
	mux.HandleFunc("/v1.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Feed V1</title></channel></rss>`))
	})
	mux.HandleFunc("/v2.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Feed V2</title></channel></rss>`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	p, err := feedparser.New(
		feedparser.WithAllowPrivateNetworks(true),
		feedparser.WithCache(feedparser.NewMemoryCache(32)),
		feedparser.WithCacheDuration(5*time.Minute),
		feedparser.WithAutodiscoveryCacheDuration(5*time.Minute),
		feedparser.WithClock(func() time.Time { return now }),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	f1, err := p.Fetch(context.Background(), srv.URL+"/")
	if err != nil || f1.Title() != "Feed V1" {
		t.Fatalf("fetch 1: title=%q err=%v", f1.Title(), err)
	}
	if htmlHits.Load() != 1 {
		t.Fatalf("expected 1 HTML hit, got %d", htmlHits.Load())
	}

	// Switch HTML target and advance clock past autodiscovery TTL (still within 2x backend TTL).
	targetFeed.Store("/v2.xml")
	now = now.Add(6 * time.Minute)
	f2, err := p.Fetch(context.Background(), srv.URL+"/")
	if err != nil || f2.Title() != "Feed V2" {
		t.Fatalf("fetch 2 after pointer expiry: title=%q err=%v", f2.Title(), err)
	}
	if htmlHits.Load() != 2 {
		t.Fatalf("expected HTML page re-fetched after pointer expiry (2 hits), got %d", htmlHits.Load())
	}
}

func TestParityTargetedEvidence(t *testing.T) {
	t.Parallel()

	// 1. RSS 0.91 Netscape (hour 0), Userland (hour 24), and combined TypeRSS091.
	rss091Userland := `<rss version="0.91"><skiphours><hour>24</hour></skiphours><channel><title>Userland 0.91</title></channel></rss>`
	fu, err := feedparser.Parse([]byte(rss091Userland))
	if err != nil {
		t.Fatalf("Parse RSS 0.91 Userland: %v", err)
	}
	if fu.Type() != feedparser.TypeRSS091Userland {
		t.Errorf("Userland type = %v, want TypeRSS091Userland", fu.Type())
	}
	rss091Netscape := `<rss version="0.91"><skiphours><hour>0</hour></skiphours><channel><title>Netscape 0.91</title></channel></rss>`
	fn, err := feedparser.Parse([]byte(rss091Netscape))
	if err != nil {
		t.Fatalf("Parse RSS 0.91 Netscape: %v", err)
	}
	if fn.Type() != feedparser.TypeRSS091Netscape {
		t.Errorf("Netscape type = %v, want TypeRSS091Netscape", fn.Type())
	}
	rss091Both := `<rss version="0.91"><channel><title>Plain 0.91</title></channel></rss>`
	fb, err := feedparser.Parse([]byte(rss091Both))
	if err != nil {
		t.Fatalf("Parse RSS 0.91 plain: %v", err)
	}
	if fb.Type() != feedparser.TypeRSS091 {
		t.Errorf("Plain 0.91 type = %v, want TypeRSS091", fb.Type())
	}

	// 2. OutputEncoding actually transcodes UTF-8 bytes to ISO-8859-1.
	utf8Feed := `<?xml version="1.0" encoding="UTF-8"?><rss version="2.0"><channel><title>Café</title></channel></rss>`
	fLatin, err := feedparser.Parse([]byte(utf8Feed), feedparser.WithOutputEncoding("ISO-8859-1"))
	if err != nil {
		t.Fatalf("Parse ISO-8859-1 output: %v", err)
	}
	if fLatin.Encoding() != "ISO-8859-1" {
		t.Errorf("Encoding() = %q", fLatin.Encoding())
	}
	if got := []byte(fLatin.Title()); len(got) != 4 || got[0] != 'C' || got[1] != 'a' || got[2] != 'f' || got[3] != 0xE9 {
		t.Errorf("transcoded ISO-8859-1 title bytes = %x, want 436166e9", got)
	}

	// 3. Explicit ItemsSlice(start, count) and ItemQuantity(max).
	fourItems := `<rss version="2.0"><channel><title>Slice</title>
		<item><title>A</title><pubDate>Mon, 14 Dec 2026 01:00:00 GMT</pubDate></item>
		<item><title>B</title><pubDate>Tue, 15 Dec 2026 01:00:00 GMT</pubDate></item>
		<item><title>C</title><pubDate>Wed, 16 Dec 2026 01:00:00 GMT</pubDate></item>
		<item><title>D</title><pubDate>Thu, 17 Dec 2026 01:00:00 GMT</pubDate></item>
	</channel></rss>`
	fs, err := feedparser.Parse([]byte(fourItems))
	if err != nil {
		t.Fatalf("Parse fourItems: %v", err)
	}
	if fs.ItemQuantity(2) != 2 || fs.ItemQuantity(0) != 4 {
		t.Errorf("ItemQuantity mismatch: max2=%d all=%d", fs.ItemQuantity(2), fs.ItemQuantity(0))
	}
	sub := fs.ItemsSlice(1, 2)
	if len(sub) != 2 || sub[0].Title() != "C" || sub[1].Title() != "B" {
		t.Errorf("ItemsSlice(1,2) = %v", sub)
	}

	// 4. Body keyword, remote extension/body discovery, and MaxCheckedFeeds(0) / (1) caps.
	remoteSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	}))
	defer remoteSrv.Close()

	var localProbes atomic.Int32
	localMux := http.NewServeMux()
	localMux.HandleFunc("/keyword-page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><a href="/subscribe-rss-stream">Feed</a></body></html>`))
	})
	localMux.HandleFunc("/subscribe-rss-stream", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	localMux.HandleFunc("/remote-page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><a href="` + remoteSrv.URL + `/podcast.xml">Remote Ext</a></body></html>`))
	})
	localMux.HandleFunc("/remote-keyword-page", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><body><a href="` + remoteSrv.URL + `/my-feed-endpoint">Remote Body</a></body></html>`))
	})
	localMux.HandleFunc("/many-links", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html><head>
			<link rel="alternate" type="application/rss+xml" href="/probe1">
			<link rel="alternate" type="application/rss+xml" href="/probe2">
			<link rel="alternate" type="application/rss+xml" href="/probe3">
		</head></html>`))
	})
	localMux.HandleFunc("/probe1", func(w http.ResponseWriter, r *http.Request) {
		localProbes.Add(1)
		w.WriteHeader(http.StatusNotFound)
	})
	localMux.HandleFunc("/probe2", func(w http.ResponseWriter, r *http.Request) {
		localProbes.Add(1)
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	localMux.HandleFunc("/probe3", func(w http.ResponseWriter, r *http.Request) {
		localProbes.Add(1)
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	localSrv := httptest.NewServer(localMux)
	defer localSrv.Close()

	// Local body keyword discovery
	if f, err := feedparser.Fetch(context.Background(), localSrv.URL+"/keyword-page", feedparser.WithAllowPrivateNetworks(true), feedparser.WithAutodiscovery(feedparser.LocatorLocalBody)); err != nil || f.Title() != "Synthetic Live Feed" {
		t.Errorf("LocatorLocalBody failed: f=%v err=%v", f, err)
	}
	// Remote extension discovery
	if f, err := feedparser.Fetch(context.Background(), localSrv.URL+"/remote-page", feedparser.WithAllowPrivateNetworks(true), feedparser.WithAutodiscovery(feedparser.LocatorRemoteExtension)); err != nil || f.Title() != "Synthetic Live Feed" {
		t.Errorf("LocatorRemoteExtension failed: f=%v err=%v", f, err)
	}
	// Remote body keyword discovery
	if f, err := feedparser.Fetch(context.Background(), localSrv.URL+"/remote-keyword-page", feedparser.WithAllowPrivateNetworks(true), feedparser.WithAutodiscovery(feedparser.LocatorRemoteBody)); err != nil || f.Title() != "Synthetic Live Feed" {
		t.Errorf("LocatorRemoteBody failed: f=%v err=%v", f, err)
	}
	// MaxCheckedFeeds(0) probes nothing
	localProbes.Store(0)
	if _, err := feedparser.Fetch(context.Background(), localSrv.URL+"/many-links", feedparser.WithAllowPrivateNetworks(true), feedparser.WithMaxCheckedFeeds(0)); !errors.Is(err, feedparser.ErrAutodiscoveryFailed) {
		t.Errorf("MaxCheckedFeeds(0) got %v, want ErrAutodiscoveryFailed", err)
	}
	if localProbes.Load() != 0 {
		t.Errorf("MaxCheckedFeeds(0) probed %d candidates, want 0", localProbes.Load())
	}
	// MaxCheckedFeeds(1) stops after 1 probe (404) without touching probe2
	localProbes.Store(0)
	if _, err := feedparser.Fetch(context.Background(), localSrv.URL+"/many-links", feedparser.WithAllowPrivateNetworks(true), feedparser.WithMaxCheckedFeeds(1)); !errors.Is(err, feedparser.ErrAutodiscoveryFailed) {
		t.Errorf("MaxCheckedFeeds(1) got %v, want ErrAutodiscoveryFailed", err)
	}
	if localProbes.Load() != 1 {
		t.Errorf("MaxCheckedFeeds(1) probed %d candidates, want 1", localProbes.Load())
	}
}
