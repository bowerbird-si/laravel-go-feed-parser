package feedparser_test

import (
	"testing"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func FuzzParseXML(f *testing.F) {
	f.Add([]byte(`<?xml version="1.0"?><rss version="2.0"><channel><title>A</title><item><title>B</title><description>&lt;p&gt;hi&lt;/p&gt;</description></item></channel></rss>`))
	f.Add([]byte(`<feed xmlns="http://www.w3.org/2005/Atom"><title>A</title><entry><id>1</id><title>B</title><content type="xhtml"><div xmlns="http://www.w3.org/1999/xhtml"><p>x</p></div></content></entry></feed>`))
	f.Add([]byte(`<!DOCTYPE rss [<!ENTITY a "b">]><rss version="2.0"/>`))
	f.Add([]byte("\xef\xbb\xbf<rdf:RDF xmlns:rdf=\"http://www.w3.org/1999/02/22-rdf-syntax-ns#\" xmlns=\"http://purl.org/rss/1.0/\"><channel><title>R</title></channel></rdf:RDF>"))
	f.Add([]byte{})

	limits := feedparser.DefaultLimits()
	limits.MaxDocumentBytes = 64 * 1024
	limits.MaxNestingDepth = 32
	limits.MaxTotalElements = 2000
	limits.MaxItems = 200

	f.Fuzz(func(t *testing.T, data []byte) {
		feed, err := feedparser.Parse(data, feedparser.WithLimits(limits))
		if err != nil || feed == nil {
			return
		}
		_ = feed.Title()
		_ = feed.Description()
		_ = feed.Permalink()
		_ = feed.Authors()
		_ = feed.Categories()
		for _, item := range feed.Items() {
			_ = item.ID(false)
			_ = item.Title()
			_ = item.Description(false)
			_ = item.Content(false)
			_ = item.Date()
			_ = item.Enclosures()
			_ = item.Authors()
		}
	})
}

func FuzzSanitizeHTML(f *testing.F) {
	f.Add(`<p>Hello <a href="/post">link</a></p><script>alert(1)</script>`, "https://example.com/")
	f.Add(`<img src="javascript:alert(1)" onload="x()"><iframe src="x"></iframe>`, "https://example.com/a/b")
	f.Add(`<div xmlns="http://www.w3.org/1999/xhtml"><video src="a.mp4"><source src="b.webm"></video></div>`, "")
	f.Add(`2 < 3 &amp; 4 > 1`, "")

	san := feedparser.NewSanitizer()
	san.Limits.MaxHTMLInputBytes = 32 * 1024
	san.Limits.MaxHTMLNodes = 2000
	san.Limits.MaxHTMLDepth = 32

	f.Fuzz(func(t *testing.T, input, base string) {
		outHTML := san.Sanitize(input, feedparser.ConstructHTML, base)
		assertReparsedHTMLSafe(t, outHTML)
		outMaybe := san.Sanitize(input, feedparser.ConstructMaybeHTML, base)
		assertReparsedHTMLSafe(t, outMaybe)
		outXHTML := san.Sanitize(input, feedparser.ConstructXHTML, base)
		assertReparsedHTMLSafe(t, outXHTML)
		_ = san.Sanitize(input, feedparser.ConstructText, base)
	})
}

func FuzzParseDate(f *testing.F) {
	f.Add("2026-12-15T10:30:45Z")
	f.Add("Tue, 15 Dec 2026 10:30:00 +0100 (CET (nested))")
	f.Add("Sunday, 06-Nov-94 08:49:37 GMT")
	f.Add("Sun Nov  6 08:49:37 1994")
	f.Add("dinsdag, 15 mei 2026 10:30:00 +0200")
	f.Add("")

	f.Fuzz(func(t *testing.T, input string) {
		if len(input) > 1024 {
			return
		}
		_, _ = feedparser.ParseDate(input)
	})
}

func FuzzLocatorDiscover(f *testing.F) {
	f.Add(`<!doctype html><html><head><base href="https://cdn.example.test/"><link rel="alternate" type="application/rss+xml" href="feed.xml"></head><body><a href="/a.rss">rss</a></body></html>`, "https://example.com/")
	f.Add(`<link rel="feed" href="//feeds.example.org/atom.xml">`, "https://example.com/blog/")
	f.Add(``, "https://example.com/")

	limits := feedparser.DefaultLimits()
	limits.MaxHTMLInputBytes = 32 * 1024
	limits.MaxHTMLNodes = 2000
	limits.MaxHTMLDepth = 32

	f.Fuzz(func(t *testing.T, htmlDoc, pageURL string) {
		_ = feedparser.DiscoverLinksFromHTML([]byte(htmlDoc), pageURL, limits)
	})
}

func FuzzIRIResolve(f *testing.F) {
	f.Add("https://example.com/a/b/c", "../../d?x=1#y")
	f.Add("http://EXAMPLE.COM:80/path", "//other.example.test/feed")
	f.Add("", "relative")

	f.Fuzz(func(t *testing.T, base, rel string) {
		if len(base) > 2048 || len(rel) > 2048 {
			return
		}
		_, _ = feedparser.AbsolutizeURL(rel, base)
		_ = feedparser.NormalizeURL(rel)
		_ = feedparser.FixProtocol(rel)
	})
}
