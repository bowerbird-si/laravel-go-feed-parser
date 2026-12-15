package feedparser_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

type stubResolver struct {
	ips map[string][]netip.Addr
}

func (r stubResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	if addrs, ok := r.ips[host]; ok {
		return addrs, nil
	}
	return nil, errors.New("no such host")
}

func TestSecurityXMLRejectsXXEAndBillionLaughs(t *testing.T) {
	cases := []struct {
		name string
		xml  string
	}{
		{
			name: "xxe-file-entity",
			xml: `<?xml version="1.0"?>
<!DOCTYPE rss [
  <!ENTITY xxe SYSTEM "file:///etc/passwd">
]>
<rss version="2.0"><channel><title>&xxe;</title></channel></rss>`,
		},
		{
			name: "xxe-http-parameter-entity",
			xml: `<?xml version="1.0"?>
<!DOCTYPE rss [
  <!ENTITY % remote SYSTEM "http://169.254.169.254/latest/meta-data/">
  %remote;
]>
<rss version="2.0"><channel><title>Test</title></channel></rss>`,
		},
		{
			name: "billion-laughs",
			xml: `<?xml version="1.0"?>
<!DOCTYPE lolz [
  <!ENTITY lol "lol">
  <!ENTITY lol2 "&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;&lol;">
  <!ENTITY lol3 "&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;&lol2;">
]>
<rss version="2.0"><channel><title>&lol3;</title></channel></rss>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := feedparser.Parse([]byte(tc.xml))
			if !errors.Is(err, feedparser.ErrInvalidXML) {
				t.Fatalf("expected ErrInvalidXML for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestSecurityXMLBounds(t *testing.T) {
	t.Run("document-size-cap", func(t *testing.T) {
		big := `<rss version="2.0"><channel><title>` + strings.Repeat("a", 2048) + `</title></channel></rss>`
		limits := feedparser.DefaultLimits()
		limits.MaxDocumentBytes = 512
		_, err := feedparser.Parse([]byte(big), feedparser.WithLimits(limits))
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("nesting-depth-cap", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`<rss version="2.0"><channel><title>Deep</title>`)
		for i := 0; i < 40; i++ {
			b.WriteString("<a>")
		}
		for i := 0; i < 40; i++ {
			b.WriteString("</a>")
		}
		b.WriteString(`</channel></rss>`)
		limits := feedparser.DefaultLimits()
		limits.MaxNestingDepth = 16
		_, err := feedparser.Parse([]byte(b.String()), feedparser.WithLimits(limits))
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("attribute-count-cap", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`<rss version="2.0"><channel><title`)
		for i := 0; i < 30; i++ {
			fmt.Fprintf(&b, ` a%d="v"`, i)
		}
		b.WriteString(`>T</title></channel></rss>`)
		limits := feedparser.DefaultLimits()
		limits.MaxAttributesPerElement = 10
		_, err := feedparser.Parse([]byte(b.String()), feedparser.WithLimits(limits))
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("item-count-cap", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`<rss version="2.0"><channel><title>Many</title>`)
		for i := 0; i < 15; i++ {
			fmt.Fprintf(&b, `<item><title>Item %d</title></item>`, i)
		}
		b.WriteString(`</channel></rss>`)
		limits := feedparser.DefaultLimits()
		limits.MaxItems = 5
		_, err := feedparser.Parse([]byte(b.String()), feedparser.WithLimits(limits))
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})

	t.Run("total-element-count-cap", func(t *testing.T) {
		var b strings.Builder
		b.WriteString(`<rss version="2.0"><channel><title>Elems</title>`)
		for i := 0; i < 20; i++ {
			b.WriteString(`<category>c</category>`)
		}
		b.WriteString(`</channel></rss>`)
		limits := feedparser.DefaultLimits()
		limits.MaxTotalElements = 10
		_, err := feedparser.Parse([]byte(b.String()), feedparser.WithLimits(limits))
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded, got %v", err)
		}
	})
}

func TestSecurityBlockedIPsAndSchemes(t *testing.T) {
	blockedIPs := []string{
		"127.0.0.1",
		"127.255.255.254",
		"10.0.0.1",
		"172.16.0.1",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"224.0.0.1",
		"240.0.0.1",
		"255.255.255.255",
		"192.0.2.1",
		"198.18.0.1",
		"::1",
		"::",
		"fe80::1",
		"fc00::1",
		"fd12:3456::1",
		"ff02::1",
		"::ffff:127.0.0.1",
		"::ffff:169.254.169.254",
		"::ffff:10.0.0.5",
		"64:ff9b::10.0.0.1",
		"2002:0a00:0001::1",
		"2001:db8::1",
	}
	for _, s := range blockedIPs {
		ip := netip.MustParseAddr(s)
		if !feedparser.IsBlockedIP(ip) {
			t.Errorf("expected IP %s to be blocked", s)
		}
	}

	allowedIPs := []string{
		"93.184.216.34",
		"1.1.1.1",
		"8.8.8.8",
		"2606:2800:220:1:248:1893:25c8:1946",
	}
	for _, s := range allowedIPs {
		ip := netip.MustParseAddr(s)
		if feedparser.IsBlockedIP(ip) {
			t.Errorf("expected public IP %s to be allowed", s)
		}
	}

	blockedURLs := []string{
		"file:///etc/passwd",
		"gopher://example.com/",
		"ftp://example.com/feed.xml",
		"javascript:alert(1)",
		"http://127.0.0.1/feed.xml",
		"http://169.254.169.254/latest/meta-data/",
		"http://[::1]/feed.xml",
		"http://[::ffff:127.0.0.1]/feed.xml",
		"http://localhost/feed.xml",
		"http://sub.localhost/feed.xml",
		"http://example.com/\r\nX-Injected: 1",
	}
	for _, u := range blockedURLs {
		if _, err := feedparser.ValidateFetchURL(u, false); !errors.Is(err, feedparser.ErrBlockedURL) {
			t.Errorf("expected ErrBlockedURL for %q, got %v", u, err)
		}
	}
}

func TestSecuritySSRFPostDNSAndRedirectAndDecompression(t *testing.T) {
	t.Run("dns-resolves-to-private-ip", func(t *testing.T) {
		res := stubResolver{
			ips: map[string][]netip.Addr{
				"rebind.example.test": {
					netip.MustParseAddr("93.184.216.34"),
					netip.MustParseAddr("169.254.169.254"),
				},
			},
		}
		_, err := feedparser.ResolveAndCheckHost(context.Background(), res, "rebind.example.test", false)
		if !errors.Is(err, feedparser.ErrBlockedURL) {
			t.Fatalf("expected ErrBlockedURL when any resolved IP is private, got %v", err)
		}
	})

	t.Run("redirect-to-loopback-blocked", func(t *testing.T) {
		// Server runs on loopback; test with custom resolver that lets initial host
		// appear public until redirect hits 127.0.0.1 literal.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://127.0.0.1/secret", http.StatusFound)
		}))
		defer srv.Close()

		// Use round-tripper pointing directly to srv so initial request reaches srv,
		// while AllowPrivateNetworks stays false so redirect to 127.0.0.1 is rejected.
		client := feedparser.NewSafeHTTPClientWithTransport(feedparser.FetchOptions{
			AllowPrivateNetworks: false,
			Resolver: stubResolver{
				ips: map[string][]netip.Addr{
					"public.example.test": {netip.MustParseAddr("93.184.216.34")},
				},
			},
		}, roundTripFunc(func(req *http.Request) (*http.Response, error) {
			u := *req.URL
			srvURL := srv.URL
			req2 := req.Clone(req.Context())
			req2.URL, _ = req.URL.Parse(srvURL + u.Path)
			return srv.Client().Transport.RoundTrip(req2)
		}))

		_, err := client.Get(context.Background(), feedparser.HTTPRequest{URL: "http://public.example.test/start"})
		if !errors.Is(err, feedparser.ErrBlockedURL) {
			t.Fatalf("expected ErrBlockedURL on redirect to 127.0.0.1, got %v", err)
		}
	})

	t.Run("redirect-hop-limit", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "/loop", http.StatusFound)
		}))
		defer srv.Close()

		opts := feedparser.DefaultFetchOptions()
		opts.AllowPrivateNetworks = true
		opts.MaxRedirects = 3
		client := feedparser.NewSafeHTTPClient(opts)
		_, err := client.Get(context.Background(), feedparser.HTTPRequest{URL: srv.URL + "/loop"})
		if !errors.Is(err, feedparser.ErrRedirectLimit) {
			t.Fatalf("expected ErrRedirectLimit, got %v", err)
		}
	})

	t.Run("cross-origin-strips-auth-and-cookie", func(t *testing.T) {
		var leakedAuth, leakedCookie string
		target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			leakedAuth = r.Header.Get("Authorization")
			leakedCookie = r.Header.Get("Cookie")
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = w.Write([]byte(`<rss version="2.0"><channel><title>Target</title></channel></rss>`))
		}))
		defer target.Close()

		redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, target.URL+"/feed.xml", http.StatusFound)
		}))
		defer redirector.Close()

		opts := feedparser.DefaultFetchOptions()
		opts.AllowPrivateNetworks = true
		client := feedparser.NewSafeHTTPClient(opts)
		h := http.Header{
			"Authorization": {"Bearer secret-token"},
			"Cookie":        {"session=secret"},
		}
		_, err := client.Get(context.Background(), feedparser.HTTPRequest{URL: redirector.URL, Headers: h})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if leakedAuth != "" || leakedCookie != "" {
			t.Fatalf("credentials leaked across origin redirect: auth=%q cookie=%q", leakedAuth, leakedCookie)
		}
	})

	t.Run("gzip-bomb-capped", func(t *testing.T) {
		var gzBuf bytes.Buffer
		gw := gzip.NewWriter(&gzBuf)
		_, _ = gw.Write(bytes.Repeat([]byte("A"), 64*1024))
		_ = gw.Close()

		_, err := feedparser.ReadBoundedHTTPBody(&gzBuf, "gzip", 4096)
		if !errors.Is(err, feedparser.ErrLimitExceeded) {
			t.Fatalf("expected ErrLimitExceeded on gzip bomb, got %v", err)
		}
	})
}

func TestSecurityHTMLSanitizerXSSHardening(t *testing.T) {
	san := feedparser.NewSanitizer()
	cases := []struct {
		name      string
		in        string
		forbidden []string
	}{
		{
			name:      "onload-and-ontoggle-stripped",
			in:        `<img src="https://example.com/a.png" onload="alert(1)" onanimationstart="evil()"><details open ontoggle="xss()">hi</details>`,
			forbidden: []string{"onload", "onanimationstart", "ontoggle", "alert(", "evil(", "xss("},
		},
		{
			name:      "javascript-scheme-and-whitespace-bypass",
			in:        `<a href="  j&#x09;avascript:alert(1)">click</a><a href="vbscript:msgbox(1)">vb</a><img src="data:image/svg+xml,<svg onload=alert(1)>">`,
			forbidden: []string{"javascript:", "vbscript:", "data:"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := san.Sanitize(tc.in, feedparser.ConstructHTML, "https://example.com/")
			lower := strings.ToLower(got)
			for _, bad := range tc.forbidden {
				if strings.Contains(lower, bad) {
					t.Errorf("sanitized output still contains %q: %s", bad, got)
				}
			}
		})
	}

	t.Run("iframe-srcdoc-stripped-when-iframe-allowed", func(t *testing.T) {
		iframeSan := feedparser.NewSanitizer()
		iframeSan.StripHTMLTags = []string{"script", "style"}
		got := iframeSan.Sanitize(
			`<iframe src="https://example.com/embed" srcdoc="<script>alert(1)</script>"></iframe>`,
			feedparser.ConstructHTML,
			"https://example.com/",
		)
		lower := strings.ToLower(got)
		if strings.Contains(lower, "srcdoc") || strings.Contains(lower, "alert(1)") {
			t.Errorf("iframe srcdoc not stripped: %s", got)
		}
		if !strings.Contains(lower, `src="https://example.com/embed"`) || !strings.Contains(lower, `sandbox=`) {
			t.Errorf("expected sandboxed iframe src to survive, got: %s", got)
		}
	})
}

func TestSecurityFileCacheNoPathTraversal(t *testing.T) {
	dir := t.TempDir()
	fc, err := feedparser.NewFileCache(dir)
	if err != nil {
		t.Fatalf("NewFileCache: %v", err)
	}
	evilKey := "../../../../etc/evil"
	if err := fc.Set(context.Background(), evilKey, []byte("payload"), 0); err != nil {
		t.Fatalf("Set: %v", err)
	}
	got, ok, err := fc.Get(context.Background(), evilKey)
	if err != nil || !ok || string(got) != "payload" {
		t.Fatalf("Get mismatch: ok=%v err=%v got=%q", ok, err, got)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, "*.spc"))
	if len(matches) != 1 {
		t.Fatalf("expected 1 hashed file inside cache dir, got %v", matches)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}
