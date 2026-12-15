# Getting started

Install `laravel-go-feed-parser`, parse an RSS or Atom document directly in Go, or wire the Laravel for Go adapter into an application in a few minutes.

## Prerequisites

- Go 1.27 or newer
- For the `laravelfeedparser` adapter: a Laravel for Go application using `go.laravel.com`

## Installation

```shellscript
go get github.com/bowerbird-si/laravel-go-feed-parser
```

If you only import the root package (`github.com/bowerbird-si/laravel-go-feed-parser`), Go does not compile or link `go.laravel.com` into your binary.

## Parse a feed with the core package

`feedparser.Parse` detects the character encoding, parses RSS or Atom XML with strict resource bounds, and sanitises item HTML with SimplePie's rules.

```go
package feedparser_test

import (
	"fmt"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func ExampleParse() {
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Example Engineering Blog</title>
    <link>https://example.com/blog</link>
    <description>Synthetic feed for documentation.</description>
    <item>
      <title>First Release</title>
      <link>https://example.com/blog/first-release</link>
      <pubDate>Tue, 15 Dec 2026 10:30:00 GMT</pubDate>
      <description>&lt;p&gt;Hello &lt;strong&gt;world&lt;/strong&gt;.&lt;/p&gt;&lt;script&gt;alert(1)&lt;/script&gt;</description>
    </item>
  </channel>
</rss>`

	feed, err := feedparser.Parse([]byte(xml))
	if err != nil {
		panic(err)
	}
	item := feed.Item(0)
	fmt.Println(feed.Title())
	fmt.Println(item.Title())
	fmt.Println(item.Content(false))
	// Output:
	// Example Engineering Blog
	// First Release
	// <p>Hello <strong>world</strong>.</p>
}
```

To fetch a remote URL with SSRF protection, redirect caps, and HTML autodiscovery enabled:

```go
feed, err := feedparser.Fetch(ctx, "https://example.com/blog")
if err != nil {
	return err
}
```

## Set up the Laravel for Go adapter

Register `laravelfeedparser.New()` in `laravel.Options.Packages`. Fetches then run through `go.laravel.com/httpclient` (with the SSRF-safe transport preserved) and cache responses in `go.laravel.com/cache`.

```go
opts := laravel.Options{
	Packages: []laravel.Package{
		laravelfeedparser.New(),
	},
	Routes: laravel.Routes{
		Web: func(route *routing.Router, _ *config.Config) {
			route.Get("/feed", func(r *web.Request) *web.Response {
				feed, err := laravelfeedparser.Fetch(r, "https://example.com/feed.xml")
				if err != nil {
					return web.Fail(err)
				}
				return web.Text(feed.Title())
			})
		},
	},
}
```

In tests, install `httpclienttest.New(client)` on your `laraveltest` client to stub feed responses without hitting the network.

## Next

- Read [Parsing and namespaces](parsing-and-namespaces.md) to work with enclosures, podcasts, Media RSS, dates, and encodings.
- Read [Cookbook](cookbook.md) for end-to-end recipes including multifeed merging and JSON preview routes.
- Read [Security](security.md) before accepting user-supplied feed URLs.
