package laravelfeedparser_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
	"github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser"
)

const testRSS = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Laravel Feed Parser Test</title>
    <link>https://example.com/</link>
    <description>Synthetic RSS feed</description>
    <item>
      <title>First Entry</title>
      <link>https://example.com/posts/1</link>
      <pubDate>Tue, 15 Dec 2026 10:00:00 GMT</pubDate>
      <description><![CDATA[<p>Hello <b>world</b><script>alert(1)</script></p>]]></description>
    </item>
  </channel>
</rss>`

type stubResolver struct {
	ips []netip.Addr
}

func (s stubResolver) LookupNetIP(_ context.Context, _, _ string) ([]netip.Addr, error) {
	return s.ips, nil
}

type namedCachePackage struct {
	name  string
	store cache.Store
}

func (p namedCachePackage) Register(app *laravel.Registrar) error {
	app.CacheStore(p.name, p.store)
	return nil
}

func TestFetchCacheConditionalAndAutodiscovery(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	var feedHits atomic.Int32
	var sawETag atomic.Bool

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheDuration = 5 * time.Minute
				cfg.Clock = func() time.Time { return now }
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/parse", func(r *web.Request) *web.Response {
					feed, err := laravelfeedparser.Fetch(r, r.URL.Query().Get("url"))
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
					return web.Text(feed.Title() + "|" + feed.Items()[0].Description(false))
				})
				route.Get("/discover", func(r *web.Request) *web.Response {
					found, err := laravelfeedparser.Discover(r, r.URL.Query().Get("url"))
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
					return web.Text(found[0].URL)
				})
			},
		},
	})

	fake := httpclienttest.New(client).PreventStrayRequests().
		Respond("https://example.com/", httpclienttest.Text(
			`<!doctype html><html><head><link rel="alternate" type="application/rss+xml" href="/feed.xml"></head></html>`,
		).WithHeader("Content-Type", "text/html; charset=utf-8")).
		Respond("https://example.com/feed.xml", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			feedHits.Add(1)
			if req.Header.Get("If-None-Match") == `"v1"` {
				sawETag.Store(true)
				return httpclienttest.Status(http.StatusNotModified)
			}
			return httpclienttest.Text(testRSS).
				WithHeader("Content-Type", "application/rss+xml").
				WithHeader("ETag", `"v1"`)
		}))

	// 1. First request discovers /feed.xml from HTML, parses & sanitises, and caches in Laravel cache.
	client.Get("/parse?url=https://example.com/").
		AssertOK().
		AssertSee("Laravel Feed Parser Test|<p>Hello <b>world</b></p>")
	if feedHits.Load() != 1 {
		t.Fatalf("expected 1 feed HTTP hit, got %d", feedHits.Load())
	}

	// 2. Second request hits Laravel cache (both autodiscovery pointer and feed body).
	client.Get("/parse?url=https://example.com/").
		AssertOK().
		AssertSee("Laravel Feed Parser Test")
	if feedHits.Load() != 1 {
		t.Fatalf("expected cache hit (still 1 HTTP call), got %d", feedHits.Load())
	}

	// 3. Advance clock past CacheDuration -> sends If-None-Match and refreshes on 304.
	now = now.Add(6 * time.Minute)
	client.Get("/parse?url=https://example.com/feed.xml").
		AssertOK().
		AssertSee("Laravel Feed Parser Test")
	if !sawETag.Load() {
		t.Errorf("expected conditional If-None-Match header on stale refresh")
	}

	// 4. Discover helper finds the feed URL.
	client.Get("/discover?url=https://example.com/").
		AssertOK().
		AssertSee("https://example.com/feed.xml")

	fake.AssertSent(func(req *httpclienttest.Request) bool {
		return req.URL == "https://example.com/feed.xml" && strings.Contains(req.Header.Get("Accept"), "application/rss+xml")
	})
}

func TestNamedCacheStoreAndFetchAllAndParse(t *testing.T) {
	t.Parallel()

	namedStore := cache.NewMemoryStore()
	var hits atomic.Int32

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			namedCachePackage{name: "feeds", store: namedStore},
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheStore = "feeds"
				cfg.CachePrefix = "custom:"
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/all", func(r *web.Request) *web.Response {
					merged, errs := laravelfeedparser.FetchAll(r, []string{
						"https://example.com/a.xml",
						"http://127.0.0.1/blocked.xml",
					})
					if merged == nil || len(merged.Items()) != 1 || len(errs) != 1 || !errors.Is(errs[0], feedparser.ErrBlockedURL) {
						return web.Text("unexpected").WithStatus(http.StatusInternalServerError)
					}
					parsed, err := laravelfeedparser.Parse(r, []byte(testRSS), "https://example.com/local.xml")
					if err != nil || parsed.Title() != "Laravel Feed Parser Test" {
						return web.Text("parse failed").WithStatus(http.StatusInternalServerError)
					}
					expectedKey := "custom:" + feedparser.DefaultCacheNameFilter("https://example.com/a.xml")
					inFeeds, err := cache.Use("feeds").Has(r, expectedKey)
					if err != nil || !inFeeds {
						return web.Text("missing in named store").WithStatus(http.StatusInternalServerError)
					}
					inDefault, err := cache.Has(r, expectedKey)
					if err != nil || inDefault {
						return web.Text("unexpectedly in default store").WithStatus(http.StatusInternalServerError)
					}
					return web.Text("ok")
				})
			},
		},
	})

	httpclienttest.New(client).PreventStrayRequests().
		Respond("https://example.com/a.xml", httpclienttest.AnswerFunc(func(*httpclienttest.Request) httpclienttest.Answer {
			hits.Add(1)
			return httpclienttest.Text(testRSS).WithHeader("Content-Type", "application/rss+xml")
		}))

	client.Get("/all").AssertOK().AssertSee("ok")
	client.Get("/all").AssertOK().AssertSee("ok")
	if hits.Load() != 1 {
		t.Fatalf("expected named cache store hit (1 HTTP request), got %d", hits.Load())
	}
}

func TestSSRFRedirectBoundsAndGzipBombThroughLaravelHTTPClient(t *testing.T) {
	t.Parallel()

	var gzBuf bytes.Buffer
	gzw := gzip.NewWriter(&gzBuf)
	_, _ = gzw.Write(bytes.Repeat([]byte("A"), 200*1024))
	_ = gzw.Close()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheEnabled = false
				cfg.MaxRedirects = 2
				cfg.Limits.MaxResponseBytes = 4096
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/fetch", func(r *web.Request) *web.Response {
					_, err := laravelfeedparser.Fetch(r, r.URL.Query().Get("url"))
					switch {
					case err == nil:
						return web.Text("ok")
					case errors.Is(err, feedparser.ErrBlockedURL):
						return web.Text("blocked").WithStatus(http.StatusForbidden)
					case errors.Is(err, feedparser.ErrRedirectLimit):
						return web.Text("redirect-limit").WithStatus(http.StatusLoopDetected)
					case errors.Is(err, feedparser.ErrLimitExceeded):
						return web.Text("limit-exceeded").WithStatus(http.StatusRequestEntityTooLarge)
					default:
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
				})
			},
		},
	})

	httpclienttest.New(client).PreventStrayRequests().
		Respond("https://example.com/to-private", httpclienttest.Status(http.StatusFound).WithHeader("Location", "http://169.254.169.254/latest/meta-data/")).
		Respond("https://example.com/hop1", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://example.com/hop2")).
		Respond("https://example.com/hop2", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://example.com/hop3")).
		Respond("https://example.com/hop3", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://example.com/hop4")).
		Respond("https://example.com/bomb", httpclienttest.Status(http.StatusOK).WithHeader("Content-Encoding", "gzip").WithBody(gzBuf.Bytes()))

	// Direct private IP, localhost, zoned IPv6, userinfo, and non-HTTP scheme blocked.
	client.Get("/fetch?url=http://127.0.0.1/feed.xml").AssertStatus(http.StatusForbidden)
	client.Get("/fetch?url=http://localhost/feed.xml").AssertStatus(http.StatusForbidden)
	client.Get("/fetch?url=http://%5B2002:7f00:1::%2525lo%5D/feed.xml").AssertStatus(http.StatusForbidden)
	client.Get("/fetch?url=https://user:pass@example.com/feed.xml").AssertStatus(http.StatusForbidden)
	client.Get("/fetch?url=file:///etc/passwd").AssertStatus(http.StatusForbidden)

	// Redirect to cloud metadata blocked.
	client.Get("/fetch?url=https://example.com/to-private").AssertStatus(http.StatusForbidden)

	// Exceeding MaxRedirects blocked.
	client.Get("/fetch?url=https://example.com/hop1").AssertStatus(http.StatusLoopDetected)

	// Gzip decompression bomb blocked.
	client.Get("/fetch?url=https://example.com/bomb").AssertStatus(http.StatusRequestEntityTooLarge)
}

func TestSSRFPostDNSBlockedOnRealTransport(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheEnabled = false
				cfg.HostResolver = stubResolver{ips: []netip.Addr{netip.MustParseAddr("10.0.0.42")}}
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/fetch", func(r *web.Request) *web.Response {
					_, err := laravelfeedparser.Fetch(r, "https://internal.example.com/feed.xml")
					if errors.Is(err, feedparser.ErrBlockedURL) {
						return web.Text("blocked").WithStatus(http.StatusForbidden)
					}
					return web.Text("unexpected").WithStatus(http.StatusInternalServerError)
				})
			},
		},
	})

	client.Get("/fetch").AssertStatus(http.StatusForbidden)
}

func TestRealHTTPServerWithAllowPrivateNetworksAndPermanent301(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	mux.HandleFunc("/old.xml", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/new.xml", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/new.xml", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(testRSS))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.AllowPrivateNetworks = true
				cfg.CacheEnabled = false
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/go", func(r *web.Request) *web.Response {
					feed, err := laravelfeedparser.Fetch(r, srv.URL+"/old.xml")
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
					return web.Text(feed.SubscribeURL(true))
				})
			},
		},
	})

	client.Get("/go").AssertOK().AssertSee(srv.URL + "/new.xml")
}

func TestEnvConfigAndFailClosedValidation(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/cfg", func(r *web.Request) *web.Response {
					cfg := laravelfeedparser.ConfigFrom(r)
					if cfg.Timeout != 25*time.Second || cfg.MaxRedirects != 3 || cfg.CacheDuration != 15*time.Minute ||
						cfg.CachePrefix != "fp:" || cfg.Autodiscovery != feedparser.LocatorAutodiscovery ||
						cfg.OrderByDate != false || cfg.Limits.MaxItems != 50 {
						return web.Text(cfg.String()).WithStatus(http.StatusInternalServerError)
					}
					return web.Text("ok")
				})
			},
		},
	}, laraveltest.Env(map[string]string{
		"FEED_PARSER_TIMEOUT":        "25s",
		"FEED_PARSER_MAX_REDIRECTS":  "3",
		"FEED_PARSER_CACHE_DURATION": "900",
		"FEED_PARSER_CACHE_PREFIX":   "fp:",
		"FEED_PARSER_AUTODISCOVERY":  "autodiscovery",
		"FEED_PARSER_ORDER_BY_DATE":  "false",
		"FEED_PARSER_MAX_ITEMS":      "50",
	}))

	client.Get("/cfg").AssertOK().AssertSee("ok")

	// Invalid Config fails Validate with ErrInvalidConfig.
	bad := laravelfeedparser.DefaultConfig()
	bad.Timeout = -1 * time.Second
	if err := bad.Validate(); !errors.Is(err, feedparser.ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for negative timeout, got %v", err)
	}

	badUA := laravelfeedparser.DefaultConfig()
	badUA.UserAgent = "bad\r\nX-Injected: 1"
	if err := badUA.Validate(); !errors.Is(err, feedparser.ErrInvalidConfig) {
		t.Errorf("expected ErrInvalidConfig for CR/LF in UserAgent, got %v", err)
	}

	// Malformed env var fails application startup closed.
	_, err := laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_KEY":             "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"FEED_PARSER_TIMEOUT": "not-a-duration",
		}),
		Packages: []laravel.Package{
			laravelfeedparser.New(),
		},
	})
	if err == nil {
		t.Fatal("expected laravel.New to fail on malformed FEED_PARSER_TIMEOUT")
	}

	// Overflowing integer cache duration fails startup closed.
	_, err = laravel.New(laravel.Options{
		Env: config.NewEnv(map[string]string{
			"APP_KEY":                    "base64:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=",
			"FEED_PARSER_CACHE_DURATION": "999999999999999999",
		}),
		Packages: []laravel.Package{
			laravelfeedparser.New(),
		},
	})
	if err == nil {
		t.Fatal("expected laravel.New to fail on overflowing FEED_PARSER_CACHE_DURATION")
	}
}

func TestParserOptionsPropagateLimitsToLaravelHTTPTransport(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/rss+xml")
		_, _ = w.Write([]byte(testRSS))
	}))
	defer srv.Close()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.AllowPrivateNetworks = true
				cfg.CacheEnabled = false
				cfg.ParserOptions = []feedparser.Option{
					feedparser.WithLimits(feedparser.Limits{MaxResponseBytes: 64}),
				}
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/go", func(r *web.Request) *web.Response {
					_, err := laravelfeedparser.Fetch(r, srv.URL+"/feed.xml")
					if errors.Is(err, feedparser.ErrLimitExceeded) {
						return web.Text("limit-exceeded").WithStatus(http.StatusRequestEntityTooLarge)
					}
					return web.Text("unexpected").WithStatus(http.StatusInternalServerError)
				})
			},
		},
	})

	client.Get("/go").AssertStatus(http.StatusRequestEntityTooLarge)
}

func TestLaravelZeroMaxRedirectsBlocksAllRedirects(t *testing.T) {
	t.Parallel()

	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheEnabled = false
				cfg.MaxRedirects = 0
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/go", func(r *web.Request) *web.Response {
					_, err := laravelfeedparser.Fetch(r, "https://example.com/start")
					if errors.Is(err, feedparser.ErrRedirectLimit) {
						return web.Text("redirect-blocked").WithStatus(http.StatusLoopDetected)
					}
					return web.Text("unexpected").WithStatus(http.StatusInternalServerError)
				})
			},
		},
	})

	httpclienttest.New(client).PreventStrayRequests().
		Respond("https://example.com/start", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://example.com/next")).
		Respond("https://example.com/next", httpclienttest.Text(testRSS).WithHeader("Content-Type", "application/rss+xml"))

	client.Get("/go").AssertStatus(http.StatusLoopDetected)
}

func TestLaravelMultiHopRedirectScrubsCredentials(t *testing.T) {
	t.Parallel()

	var hop2Auth, hop3Auth string
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheEnabled = false
			}),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/go", func(r *web.Request) *web.Response {
					p := laravelfeedparser.From(r)
					// Fetch via the parser's underlying HTTPClient by testing redirect through Fetch.
					if _, err := p.Fetch(r, "https://origin-a.example/start"); err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
					return web.Text("ok")
				})
			},
		},
	})

	httpclienttest.New(client).PreventStrayRequests().
		Respond("https://origin-a.example/start", httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://origin-b.example/hop2")).
		Respond("https://origin-b.example/hop2", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			hop2Auth = req.Header.Get("Authorization")
			return httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://origin-b.example/hop3")
		})).
		Respond("https://origin-b.example/hop3", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			hop3Auth = req.Header.Get("Authorization")
			return httpclienttest.Text(testRSS).WithHeader("Content-Type", "application/rss+xml")
		}))

	client.Get("/go").AssertOK().AssertSee("ok")
	if hop2Auth != "" || hop3Auth != "" {
		t.Errorf("credentials leaked across redirects: hop2=%q hop3=%q", hop2Auth, hop3Auth)
	}
}
