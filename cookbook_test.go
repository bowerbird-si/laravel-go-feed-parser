package feedparser_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func TestCookbookParsePodcastNamespaces(t *testing.T) {
	t.Parallel()

	const podcastXML = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"
     xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"
     xmlns:media="http://search.yahoo.com/mrss/">
  <channel>
    <title>Synthetic Audio Show</title>
    <link>https://example.com/podcast</link>
    <description>Weekly engineering notes.</description>
    <item>
      <title>Episode 12: Feed Parsing</title>
      <link>https://example.com/podcast/12</link>
      <pubDate>Tue, 15 Dec 2026 09:00:00 GMT</pubDate>
      <enclosure url="https://cdn.example.com/ep12.mp3" length="10485760" type="audio/mpeg" />
      <itunes:duration>42:15</itunes:duration>
      <media:thumbnail url="https://cdn.example.com/ep12.jpg" width="640" height="360" />
    </item>
  </channel>
</rss>`

	feed, err := feedparser.Parse([]byte(podcastXML))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	item := feed.Item(0)
	if item == nil {
		t.Fatal("expected item 0")
	}
	enc := item.Enclosure(0)
	if enc == nil {
		t.Fatal("expected enclosure 0")
	}
	if enc.Link != "https://cdn.example.com/ep12.mp3" {
		t.Errorf("enclosure link = %q", enc.Link)
	}
	if enc.GetDurationHMS() != "42:15" {
		t.Errorf("duration = %q, want 42:15", enc.GetDurationHMS())
	}
	thumb := item.Thumbnail()
	if thumb == nil || thumb.URL != "https://cdn.example.com/ep12.jpg" {
		t.Errorf("thumbnail = %+v", thumb)
	}
}

func TestCookbookMergeMultipleFeeds(t *testing.T) {
	t.Parallel()

	const feedA = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Feed A</title>
  <item><title>Older Post</title><link>https://example.com/a1</link><pubDate>Mon, 14 Dec 2026 08:00:00 GMT</pubDate></item>
  <item><title>Oldest Post</title><link>https://example.com/a2</link><pubDate>Sun, 13 Dec 2026 08:00:00 GMT</pubDate></item>
</channel></rss>`

	const feedB = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Feed B</title>
  <item><title>Newest Post</title><link>https://example.com/b1</link><pubDate>Tue, 15 Dec 2026 12:00:00 GMT</pubDate></item>
</channel></rss>`

	a, err := feedparser.Parse([]byte(feedA))
	if err != nil {
		t.Fatalf("Parse A: %v", err)
	}
	b, err := feedparser.Parse([]byte(feedB))
	if err != nil {
		t.Fatalf("Parse B: %v", err)
	}

	merged := feedparser.MergeItems([]*feedparser.Feed{a, b}, 0, 0, 1)
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged items (1 per feed), got %d", len(merged))
	}
	if merged[0].Title() != "Newest Post" || merged[1].Title() != "Older Post" {
		t.Errorf("unexpected order: %q, %q", merged[0].Title(), merged[1].Title())
	}
}

func TestCookbookCustomSanitizerAndDateCallback(t *testing.T) {
	t.Parallel()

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
		t.Fatalf("New: %v", err)
	}

	const raw = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0"><channel><title>Customised Feed</title>
  <item>
    <title>Custom Date</title>
    <pubDate>2026/12/15 14:30</pubDate>
    <description><![CDATA[<p><img src="http://media.example.com/pic.png" onclick="evil()"></p>]]></description>
  </item>
</channel></rss>`

	feed, err := p.ParseBytes([]byte(raw), "https://example.com/feed.xml")
	if err != nil {
		t.Fatalf("ParseBytes: %v", err)
	}
	item := feed.Item(0)
	if dt := item.Date(); dt == nil || dt.UTC().Format(time.RFC3339) != "2026-12-15T14:30:00Z" {
		t.Errorf("date = %v", dt)
	}
	if got := item.Description(false); got != `<p><img src="https://media.example.com/pic.png"></p>` {
		t.Errorf("description = %q", got)
	}
}

func TestCookbookFetchWithFileCacheAndConditional304(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"etag-42"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("ETag", `"etag-42"`)
		_, _ = w.Write([]byte(sampleRSSFeed))
	}))
	defer srv.Close()

	fc, err := feedparser.NewFileCache(t.TempDir())
	if err != nil {
		t.Fatalf("NewFileCache: %v", err)
	}

	p, err := feedparser.New(
		feedparser.WithAllowPrivateNetworks(true),
		feedparser.WithCache(fc),
		feedparser.WithCacheDuration(15*time.Minute),
		feedparser.WithForceCacheFallback(true),
	)
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	feed, err := p.Fetch(context.Background(), srv.URL+"/feed.xml")
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if feed.Title() != "Synthetic Live Feed" {
		t.Errorf("title = %q", feed.Title())
	}
}
