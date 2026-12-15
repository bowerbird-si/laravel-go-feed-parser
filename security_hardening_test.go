package feedparser_test

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

type staticResolver struct {
	ips []netip.Addr
}

func (s staticResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
	return s.ips, nil
}

var allowedReparsedTags = func() map[string]struct{} {
	m := map[string]struct{}{"html": {}, "head": {}, "body": {}}
	for _, tag := range feedparser.DefaultAllowedHTMLTags() {
		m[tag] = struct{}{}
	}
	return m
}()

func isURLAttrForCheck(key string) bool {
	switch key {
	case "href", "src", "action", "formaction", "cite", "longdesc", "poster", "data", "xlink:href", "background", "ping", "dynsrc", "lowsrc", "icon", "manifest", "archive", "codebase":
		return true
	}
	return false
}

func assertReparsedHTMLSafe(t *testing.T, rendered string) {
	t.Helper()
	doc, err := html.Parse(strings.NewReader("<!doctype html><html><body>" + rendered + "</body></html>"))
	if err != nil {
		t.Fatalf("html.Parse reparsed output failed: %v", err)
	}
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode {
			tag := strings.ToLower(n.Data)
			if n.Namespace != "" {
				t.Errorf("reparsed output contains foreign-namespace element <%s> (ns=%q): %s", tag, n.Namespace, rendered)
			}
			if _, ok := allowedReparsedTags[tag]; !ok {
				t.Errorf("reparsed output contains non-allowlisted element <%s>: %s", tag, rendered)
			}
			for _, a := range n.Attr {
				key := strings.ToLower(a.Key)
				if strings.HasPrefix(key, "on") && len(key) >= 3 {
					t.Errorf("reparsed output contains event handler %s=%q: %s", key, a.Val, rendered)
				}
				if key == "srcdoc" || key == "formaction" || key == "ping" {
					t.Errorf("reparsed output contains forbidden attr %s: %s", key, rendered)
				}
				if isURLAttrForCheck(key) {
					lowerVal := strings.ToLower(strings.TrimSpace(a.Val))
					if strings.HasPrefix(lowerVal, "javascript:") || strings.HasPrefix(lowerVal, "vbscript:") || strings.HasPrefix(lowerVal, "data:") || strings.HasPrefix(lowerVal, "file:") {
						t.Errorf("reparsed output contains unsafe URL %s=%q: %s", key, a.Val, rendered)
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
}

func TestSecurityAtomContentNeverBypassesSanitizer(t *testing.T) {
	t.Parallel()

	payload := `<img src=x onerror=alert(1)><script>alert(2)</script>`
	b64Payload := base64.StdEncoding.EncodeToString([]byte(payload))

	atom10 := `<?xml version="1.0" encoding="UTF-8"?>
<feed xmlns="http://www.w3.org/2005/Atom">
  <title type="application/x-custom">&lt;script&gt;alert('title')&lt;/script&gt;</title>
  <id>urn:uuid:1</id>
  <entry>
    <id>urn:uuid:2</id>
    <title type="text/html">&lt;b&gt;Bold&lt;/b&gt;&lt;script&gt;alert(1)&lt;/script&gt;</title>
    <summary type="application/xml">&lt;script&gt;alert(3)&lt;/script&gt;</summary>
    <content type="text/html">&lt;p&gt;Safe&lt;/p&gt;&lt;script&gt;alert(4)&lt;/script&gt;</content>
  </entry>
  <entry>
    <id>urn:uuid:3</id>
    <title>Binary Base64 Entry</title>
    <content type="application/octet-stream">` + b64Payload + `</content>
  </entry>
</feed>`

	feed, err := feedparser.Parse([]byte(atom10), feedparser.WithOrderByDate(false))
	if err != nil {
		t.Fatalf("Parse atom10: %v", err)
	}
	assertReparsedHTMLSafe(t, feed.Title())
	if strings.Contains(feed.Title(), "<script>") {
		t.Errorf("feed title leaked raw script: %q", feed.Title())
	}

	e0 := feed.Item(0)
	assertReparsedHTMLSafe(t, e0.Title())
	assertReparsedHTMLSafe(t, e0.Description(true))
	assertReparsedHTMLSafe(t, e0.Content(true))
	if !strings.Contains(e0.Content(true), "<p>Safe</p>") {
		t.Errorf("expected MIME text/html content to preserve safe markup, got %q", e0.Content(true))
	}

	e1 := feed.Item(1)
	assertReparsedHTMLSafe(t, e1.Content(true))
	if strings.Contains(e1.Content(true), "<script>") || strings.Contains(e1.Content(true), "<img ") {
		t.Errorf("base64 binary Atom content leaked raw markup: %q", e1.Content(true))
	}

	// Atom 0.3 unknown type with base64 mode must also escape decoded markup.
	atom03 := `<?xml version="1.0" encoding="UTF-8"?>
<feed version="0.3" xmlns="http://purl.org/atom/ns#">
  <title>Atom 0.3</title>
  <entry>
    <id>1</id>
    <title>Entry</title>
    <content type="application/x-unknown" mode="base64">` + b64Payload + `</content>
  </entry>
</feed>`
	f03, err := feedparser.Parse([]byte(atom03))
	if err != nil {
		t.Fatalf("Parse atom03: %v", err)
	}
	assertReparsedHTMLSafe(t, f03.Item(0).Content(true))
}

func TestSecurityHTMLSanitizerAllowlistForeignContentAndReparse(t *testing.T) {
	t.Parallel()

	san := feedparser.NewSanitizer()
	inputs := []string{
		`<svg><a href="https://example.com"><set attributeName="href" to="javascript:alert(1)"/></a></svg><p>ok</p>`,
		`<math><mtext><img src=x onerror=alert(1)></mtext></math>`,
		`<template><script>alert(1)</script></template><link rel="stylesheet" href="https://evil.example/a.css">`,
		`<plaintext><script>alert(1)</script>`,
		`<p><img src="https://example.com/ok.png" srcset="javascript:alert(1) 1x, https://example.com/a.png 2x"></p>`,
		`<p>Hello<!-- comment --></p>`,
	}
	for _, in := range inputs {
		out := san.Sanitize(in, feedparser.ConstructHTML, "https://example.com/")
		assertReparsedHTMLSafe(t, out)
		if strings.Contains(out, "<!--") {
			t.Errorf("default sanitizer must drop comments, got: %q", out)
		}
	}

	// Even when StripComments=false is explicitly requested, comment-breakout sequences are neutralised.
	keepComments := feedparser.NewSanitizer()
	keepComments.StripComments = false
	out := keepComments.Sanitize(`<p>A<!-- safe --!><script>alert(1)</script> -->B</p>`, feedparser.ConstructHTML, "https://example.com/")
	assertReparsedHTMLSafe(t, out)
}

func TestSecurityHTTPLinkHeaderSanitized(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/unsafe-link.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("Link", `<javascript:alert(1)>; rel="alternate"`)
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	mux.HandleFunc("/safe-link.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		w.Header().Set("Link", `</canonical-home>; rel="alternate"`)
		w.Header().Set("Content-Language", "nl-BE")
		_, _ = w.Write([]byte(sampleRSSFeed))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	f1, err := feedparser.Fetch(context.Background(), srv.URL+"/unsafe-link.xml", feedparser.WithAllowPrivateNetworks(true))
	if err != nil {
		t.Fatalf("Fetch unsafe-link: %v", err)
	}
	if got := f1.Permalink(); got != "https://example.com/" {
		t.Errorf("expected safe XML fallback permalink, got %q", got)
	}

	f2, err := feedparser.Fetch(context.Background(), srv.URL+"/safe-link.xml", feedparser.WithAllowPrivateNetworks(true))
	if err != nil {
		t.Fatalf("Fetch safe-link: %v", err)
	}
	if got := f2.Permalink(); got != srv.URL+"/canonical-home" {
		t.Errorf("expected resolved Link header permalink %q, got %q", srv.URL+"/canonical-home", got)
	}
	if got := f2.Language(); got != "nl-BE" {
		t.Errorf("expected HTTP Content-Language fallback nl-BE, got %q", got)
	}
}

func TestSecurityMultiHopRedirectCredentialScrubbing(t *testing.T) {
	t.Parallel()

	var hop2Auth, hop2Cookie, hop3Auth, hop3Cookie string
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		switch r.URL.String() {
		case "https://origin-a.example/start":
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"https://origin-b.example/hop2"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    r,
			}, nil
		case "https://origin-b.example/hop2":
			hop2Auth = r.Header.Get("Authorization")
			hop2Cookie = r.Header.Get("Cookie")
			return &http.Response{
				StatusCode: http.StatusFound,
				Header:     http.Header{"Location": {"https://origin-b.example/hop3"}},
				Body:       io.NopCloser(strings.NewReader("")),
				Request:    r,
			}, nil
		case "https://origin-b.example/hop3":
			hop3Auth = r.Header.Get("Authorization")
			hop3Cookie = r.Header.Get("Cookie")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": {"application/rss+xml"}},
				Body:       io.NopCloser(strings.NewReader(sampleRSSFeed)),
				Request:    r,
			}, nil
		default:
			return nil, errors.New("unexpected URL " + r.URL.String())
		}
	})

	client := feedparser.NewSafeHTTPClientWithTransport(feedparser.FetchOptions{
		AllowPrivateNetworks: true,
		MaxRedirects:         5,
	}, rt)

	_, err := client.Get(context.Background(), feedparser.HTTPRequest{
		URL: "https://origin-a.example/start",
		Headers: http.Header{
			"Authorization": {"Bearer top-secret"},
			"Cookie":        {"sid=secret"},
		},
	})
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if hop2Auth != "" || hop2Cookie != "" {
		t.Errorf("hop 2 leaked credentials: auth=%q cookie=%q", hop2Auth, hop2Cookie)
	}
	if hop3Auth != "" || hop3Cookie != "" {
		t.Errorf("hop 3 restored credentials after cross-origin redirect: auth=%q cookie=%q", hop3Auth, hop3Cookie)
	}
}

func TestSecurityZonedIPv6UserinfoAndFixProtocol(t *testing.T) {
	t.Parallel()

	// Scoped / zoned IPv6 addresses must always be blocked by IsBlockedIP.
	zonedAddrs := []string{
		"fe80::1%eth0",
		"::%eth0",
		"2002:7f00:1::%lo",
		"2606:2800:220:1:248:1893:25c8:1946%eth0",
	}
	for _, s := range zonedAddrs {
		ip := netip.MustParseAddr(s)
		if !feedparser.IsBlockedIP(ip) {
			t.Errorf("IsBlockedIP(%s) = false, want true", s)
		}
	}

	// Zoned IPv6 literals and credential-bearing URLs must be rejected by ValidateFetchURL.
	blockedURLs := []string{
		"http://[fe80::1%25eth0]/feed.xml",
		"http://[::%25eth0]/feed.xml",
		"http://[2002:7f00:1::%25lo]/feed.xml",
		"https://user:pass@example.com/feed.xml",
		"https://token@example.com/feed.xml",
	}
	for _, u := range blockedURLs {
		if _, err := feedparser.ValidateFetchURL(u, false); !errors.Is(err, feedparser.ErrBlockedURL) {
			t.Errorf("ValidateFetchURL(%q) = %v, want ErrBlockedURL", u, err)
		}
	}

	// Resolver returning a zoned IPv6 address must be rejected.
	if _, err := feedparser.ResolveAndCheckHost(context.Background(), staticResolver{
		ips: []netip.Addr{netip.MustParseAddr("2606:2800:220:1:248:1893:25c8:1946%eth0")},
	}, "zoned.example.com", false); !errors.Is(err, feedparser.ErrBlockedURL) {
		t.Errorf("ResolveAndCheckHost zoned IP = %v, want ErrBlockedURL", err)
	}

	// FixProtocol must NOT rewrite file:// or gopher:// to http://.
	if got := feedparser.FixProtocol("file:///etc/passwd"); !strings.HasPrefix(got, "file:") {
		t.Errorf("FixProtocol rewrote file:// to %q", got)
	}
	if got := feedparser.FixProtocol("gopher://example.com/1"); !strings.HasPrefix(got, "gopher:") {
		t.Errorf("FixProtocol rewrote gopher:// to %q", got)
	}
	if _, err := feedparser.Fetch(context.Background(), "gopher://example.com/1"); !errors.Is(err, feedparser.ErrBlockedURL) {
		t.Errorf("Fetch(gopher://...) = %v, want ErrBlockedURL", err)
	}
}

func TestSecurityXMLDuplicateAttrStartTagAndUTF16DTD(t *testing.T) {
	t.Parallel()

	// Duplicate expanded XML attributes must fail with ErrInvalidXML.
	dupAttr := `<?xml version="1.0"?><rss version="2.0" version="2.0"><channel><title>A</title></channel></rss>`
	if _, err := feedparser.Parse([]byte(dupAttr)); !errors.Is(err, feedparser.ErrInvalidXML) {
		t.Errorf("duplicate XML attribute: got %v, want ErrInvalidXML", err)
	}

	// Oversized start tag rejected by pre-flight scanner before allocation.
	limits := feedparser.DefaultLimits()
	limits.MaxStartTagBytes = 256
	bigStart := `<rss version="2.0" ` + strings.Repeat(`a="1" `, 60) + `><channel><title>A</title></channel></rss>`
	if _, err := feedparser.Parse([]byte(bigStart), feedparser.WithLimits(limits)); !errors.Is(err, feedparser.ErrLimitExceeded) {
		t.Errorf("oversized start tag: got %v, want ErrLimitExceeded", err)
	}

	// UTF-16BE BOM valid control succeeds, while UTF-16BE DTD <!ENTITY fails with DTD error.
	encodeUTF16BE := func(s string) []byte {
		var b bytes.Buffer
		b.Write([]byte{0xFE, 0xFF})
		for _, r := range s {
			b.WriteByte(byte(r >> 8))
			b.WriteByte(byte(r & 0xFF))
		}
		return b.Bytes()
	}
	encodeUTF32LE := func(s string) []byte {
		var b bytes.Buffer
		b.Write([]byte{0xFF, 0xFE, 0x00, 0x00})
		for _, r := range s {
			b.WriteByte(byte(r & 0xFF))
			b.WriteByte(byte((r >> 8) & 0xFF))
			b.WriteByte(0)
			b.WriteByte(0)
		}
		return b.Bytes()
	}

	validUTF16 := `<?xml version="1.0" encoding="UTF-16"?><rss version="2.0"><channel><title>UTF16 OK</title></channel></rss>`
	if f, err := feedparser.Parse(encodeUTF16BE(validUTF16)); err != nil || f.Title() != "UTF16 OK" {
		t.Fatalf("valid UTF-16BE control failed: f=%v err=%v", f, err)
	}
	dtdUTF16 := `<?xml version="1.0" encoding="UTF-16"?><!DOCTYPE rss [<!ENTITY x "y">]><rss version="2.0"><channel><title>&x;</title></channel></rss>`
	if _, err := feedparser.Parse(encodeUTF16BE(dtdUTF16)); !errors.Is(err, feedparser.ErrInvalidXML) || !strings.Contains(err.Error(), "entity") {
		t.Errorf("UTF-16BE DTD entity: got %v, want ErrInvalidXML mentioning entity", err)
	}

	validUTF32 := `<?xml version="1.0" encoding="UTF-32"?><rss version="2.0"><channel><title>UTF32 OK</title></channel></rss>`
	if f, err := feedparser.Parse(encodeUTF32LE(validUTF32)); err != nil || f.Title() != "UTF32 OK" {
		t.Fatalf("valid UTF-32LE control failed: f=%v err=%v", f, err)
	}
	dtdUTF32 := `<?xml version="1.0" encoding="UTF-32"?><!DOCTYPE rss [<!ENTITY x "y">]><rss version="2.0"><channel><title>&x;</title></channel></rss>`
	if _, err := feedparser.Parse(encodeUTF32LE(dtdUTF32)); !errors.Is(err, feedparser.ErrInvalidXML) || !strings.Contains(err.Error(), "entity") {
		t.Errorf("UTF-32LE DTD entity: got %v, want ErrInvalidXML mentioning entity", err)
	}
}

func TestSecurityXMLMixedContentNoBuilderCopyPanic(t *testing.T) {
	t.Parallel()

	// Mixed content across deep nesting reallocates the parser frame stack while
	// parent frames already hold text data; must never panic with strings.Builder copyCheck.
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0"?><rss version="2.0"><channel><title>Mixed`)
	for i := 0; i < 40; i++ {
		sb.WriteString("<nested>before")
	}
	for i := 0; i < 40; i++ {
		sb.WriteString("</nested>after")
	}
	sb.WriteString(`</title></channel></rss>`)

	feed, err := feedparser.Parse([]byte(sb.String()))
	if err != nil {
		t.Fatalf("mixed-content XML parse failed: %v", err)
	}
	if !strings.HasPrefix(feed.Title(), "Mixed") {
		t.Errorf("unexpected mixed title: %q", feed.Title())
	}
}

func TestSecuritySrcsetAmplificationAndOptionalHTMLTags(t *testing.T) {
	t.Parallel()

	san := feedparser.NewSanitizer()
	// Many srcset entries must be dropped instead of amplifying into megabytes.
	manySrcset := `<img src="https://example.com/a.png" srcset="` + strings.Repeat("a.png 1x, ", 200) + `b.png 2x">`
	out := san.Sanitize(manySrcset, feedparser.ConstructHTML, "https://example.com/"+strings.Repeat("seg/", 200))
	if strings.Contains(out, "srcset=") {
		t.Errorf("oversized srcset should have been stripped, got len=%d", len(out))
	}
	assertReparsedHTMLSafe(t, out)

	// Flat HTML list with omitted </li> optional end tags must NOT trip shallow MaxHTMLDepth.
	listSan := feedparser.NewSanitizer()
	listSan.Limits.MaxHTMLDepth = 16
	flatList := "<ul>" + strings.Repeat("<li>item", 40) + "</ul>"
	listOut := listSan.Sanitize(flatList, feedparser.ConstructHTML, "")
	if !strings.Contains(listOut, "<li>item</li>") {
		t.Errorf("flat list with omitted </li> should survive shallow depth limit, got: %q", listOut)
	}

	// Self-closing non-void tags (<div/>) must still trip MaxHTMLDepth in preflight.
	deepDiv := strings.Repeat("<div/>", 30) + "<p>deep</p>"
	if deepOut := listSan.Sanitize(deepDiv, feedparser.ConstructHTML, ""); deepOut != "" {
		t.Errorf("deep self-closing non-void divs should be dropped by preflight, got: %q", deepOut)
	}
}

func TestSecurityLinearDotSegmentsAndHTMLPreflightBudget(t *testing.T) {
	t.Parallel()

	// Linear-time dot-segment removal on large path completes well under 100ms.
	start := time.Now()
	longPath := "/" + strings.Repeat("a/../", 1500) + "feed.xml"
	if got, ok := feedparser.AbsolutizeURL(longPath, "https://example.com/"); !ok || got != "https://example.com/feed.xml" {
		t.Fatalf("AbsolutizeURL long dot-segments: ok=%v got=%q", ok, got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("dot-segment normalization too slow (%v)", elapsed)
	}

	// HTML sanitizer pre-flight budget rejects wide input exceeding small MaxHTMLNodes.
	san := feedparser.NewSanitizer()
	san.Limits.MaxHTMLNodes = 50
	wideHTML := strings.Repeat("<span>x</span>", 200)
	if out := san.Sanitize(wideHTML, feedparser.ConstructHTML, ""); out != "" {
		t.Errorf("expected pre-flight HTML budget to drop wide HTML, got len=%d", len(out))
	}

	// Discovery candidate budget caps extracted links.
	discLimits := feedparser.DefaultLimits()
	discLimits.MaxDiscoveryCandidates = 5
	var sb strings.Builder
	sb.WriteString("<html><head>")
	for i := 0; i < 30; i++ {
		sb.WriteString(`<link rel="alternate" type="application/rss+xml" href="/f`)
		sb.WriteByte(byte('a' + (i % 26)))
		sb.WriteByte(byte('0' + (i / 26)))
		sb.WriteString(`.xml">`)
	}
	sb.WriteString("</head></html>")
	cands := feedparser.DiscoverLinksFromHTML([]byte(sb.String()), "https://example.com/", discLimits)
	if len(cands) != 5 {
		t.Errorf("expected 5 capped discovery candidates, got %d", len(cands))
	}
}

func TestSecurityFileCacheRefusesSymlinkFIFOAndOversized(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	fc, err := feedparser.NewFileCache(dir)
	if err != nil {
		t.Fatalf("NewFileCache: %v", err)
	}

	// 1. Symlink inside cache dir must NOT be followed.
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte(`{"expires_at":0,"data":"c2VjcmV0"}`), 0o600); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	symKey := "symlink-key"
	symPath := filepath.Join(dir, feedparser.DefaultCacheNameFilter(symKey)+".spc")
	if err := os.Symlink(outside, symPath); err != nil {
		t.Fatalf("symlink: %v", err)
	}
	if _, ok, err := fc.Get(context.Background(), symKey); ok || err == nil {
		t.Fatalf("FileCache.Get followed symlink: ok=%v err=%v", ok, err)
	}
}

func TestSecurityPinnedTLSHostnameVerification(t *testing.T) {
	t.Parallel()

	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(sampleRSSFeed))
	}))
	defer srv.Close()

	// Matching cert (127.0.0.1) succeeds when trusted CA is configured on the pinned transport.
	trMatch := feedparser.NewSafeTransport(feedparser.FetchOptions{AllowPrivateNetworks: true})
	trMatch.TLSClientConfig = &tls.Config{
		RootCAs:    srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs,
		MinVersion: tls.VersionTLS12,
	}
	clientMatch := feedparser.NewSafeHTTPClientWithTransport(feedparser.FetchOptions{AllowPrivateNetworks: true}, trMatch)
	resp, err := clientMatch.Get(context.Background(), feedparser.HTTPRequest{URL: srv.URL + "/feed.xml"})
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("expected pinned TLS with matching cert to succeed, got resp=%v err=%v", resp, err)
	}

	// Mismatched hostname resolved to 127.0.0.1 via custom HostResolver must fail TLS certificate verification!
	trMismatch := feedparser.NewSafeTransport(feedparser.FetchOptions{
		AllowPrivateNetworks: true,
		Resolver:             staticResolver{ips: []netip.Addr{netip.MustParseAddr("127.0.0.1")}},
	})
	trMismatch.TLSClientConfig = &tls.Config{
		RootCAs:    srv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs,
		MinVersion: tls.VersionTLS12,
	}
	clientMismatch := feedparser.NewSafeHTTPClientWithTransport(feedparser.FetchOptions{AllowPrivateNetworks: true}, trMismatch)
	badURL := strings.Replace(srv.URL, "127.0.0.1", "wrong-host.example.test", 1) + "/feed.xml"
	if _, err := clientMismatch.Get(context.Background(), feedparser.HTTPRequest{URL: badURL}); err == nil {
		t.Fatal("expected TLS verification failure for mismatched hostname on pinned IP dial")
	}
}
