# laravel-go-feed-parser

<!-- kit:badges -->
[![CI](https://img.shields.io/github/actions/workflow/status/bowerbird-si/laravel-go-feed-parser/ci.yml?branch=main&style=flat&logo=githubactions&logoColor=white&label=CI)](https://github.com/bowerbird-si/laravel-go-feed-parser/actions/workflows/ci.yml) [![status: alpha](https://img.shields.io/badge/status-alpha-orange?style=flat)](#status-and-licence) [![Go reference](https://img.shields.io/badge/pkg.go.dev-reference-blue?style=flat&logo=go)](https://pkg.go.dev/github.com/bowerbird-si/laravel-go-feed-parser) [![docs](https://img.shields.io/badge/docs-guide-blue?style=flat&logo=readthedocs)](https://oss.bowerbird.si/go-feed-parser/) [![PHP parity: full](https://img.shields.io/badge/parity-full%20%C2%B7%2094%20fixtures-brightgreen?style=flat&logo=php)](#php-parity) [![Go 1.27](https://img.shields.io/badge/Go-1.27-blue?style=flat&logo=go)](#compatibility) [![Licence: MIT AND BSD-3-Clause](https://img.shields.io/badge/licence-MIT%20AND%20BSD--3--Clause-blue?style=flat)](#status-and-licence) [![Discord](https://img.shields.io/badge/community-Discord-5865F2?style=flat&logo=discord)](https://bowerbird.si/community)
<!-- /kit:badges -->

Go port of [`simplepie/simplepie`](https://github.com/simplepie/simplepie): fault-tolerant RSS and Atom feed parser, HTML sanitiser, feed autodiscovery, and SSRF-safe fetcher for Go and Laravel for Go.

It parses RSS 0.9x/1.0/2.0 and Atom 0.3/1.0 feeds with Dublin Core, iTunes, Media RSS, GeoRSS, and `content:encoded` namespaces, normalises dates and character encodings, sanitises item HTML, and ships a framework-free core package (`feedparser`) alongside a Laravel for Go adapter (`laravelfeedparser`).

## Quick start

```sh
go get github.com/bowerbird-si/laravel-go-feed-parser
```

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

The same code lives in [`example_test.go`](example_test.go) and runs in CI. For Laravel for Go applications, register `laravelfeedparser.New()` in `laravel.Options.Packages` (compiled in [`laravelfeedparser/example_test.go`](laravelfeedparser/example_test.go)):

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

## PHP parity

<!-- kit:parity -->
Follows [simplepie/simplepie](https://github.com/simplepie/simplepie) 1.9.0 (commit `76cccb1b2c5d`).

| Parity level | Abilities | Covered | Diverged | Planned | PHP fixtures | Last verified |
| --- | --- | --- | --- | --- | --- | --- |
| full | 54 | 51 | 3 | 0 | 94 | 2026-12-15 |

Every ability is listed in [`parity.toml`](https://github.com/bowerbird-si/laravel-go-feed-parser/blob/main/parity.toml), with the tests that cover it or the reason it differs.
<!-- /kit:parity -->

## Differences from PHP

Every deliberate difference recorded in [`parity.toml`](parity.toml):

- **Legacy media embed helpers (`enclosure.legacy_embed`)**: `Enclosure::embed()`, `Enclosure::native_embed()`, and `Misc::output_javascript()` are omitted because they generated deprecated Flash, Windows Media Player, and QuickTime HTML/JS embed markup. Render `<audio>` or `<video>` tags from the typed `Enclosure` accessors instead.
- **Legacy direct cache drivers (`cache.legacy_drivers`)**: SimplePie's direct File, MySQL, Memcache, Memcached, and Redis cache drivers are replaced by the pluggable `Cache` interface (`MemoryCache` and SHA-256 atomic `FileCache` in core) plus `laravelfeedparser`, which stores entries in any configured `go.laravel.com/cache` store.
- **PHP runtime-specific APIs (`misc.legacy_php_apis`)**: `Registry` class overrides, `force_fsockopen()`, `set_curl_options()`, `handle_content_type()`, `get_favicon()`, `set_image_handler()`, locale-dependent `get_local_date()`, and optional microformats2 (`mf2`) are replaced by idiomatic Go options, interfaces, and stdlib/framework primitives.
- **Hardened security defaults**: remote fetching accepts only credential-free `http://`/`https://` URLs (local `file://` feeds are rejected with `ErrBlockedURL`; parse local bytes via `feedparser.Parse`), blocks private, loopback, link-local, and scoped IPv6 addresses after DNS resolution (with pinned IP dialing) and on every redirect, disables implicit environment proxies, permanently strips credentials after any cross-origin redirect, and caps redirects and gzip/deflate expansion; XML parsing rejects `<!ENTITY` declarations and duplicate attributes and enforces pre-flight start-tag, document, depth, element, attribute, enclosure, and item bounds; the HTML sanitiser applies a positive passive-HTML element allowlist by default (dropping `<svg>`, `<math>`, `<template>`, `<link>`, `<plaintext>`, comments, `on*` event attributes, `iframe[srcdoc]`, and `javascript:`/`vbscript:`/`data:`/`file:` URLs).
- **No `set_stupidly_fast()` shortcut**: configure `WithOrderByDate(false)` and a custom `Sanitizer` explicitly when parsing trusted feeds without sanitisation.

## Installation and configuration

Install the module with `go get github.com/bowerbird-si/laravel-go-feed-parser`. The root package (`feedparser`) depends only on the Go standard library, `golang.org/x/net`, and `golang.org/x/text`. Import `github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser` for Laravel for Go HTTP client, cache, and `FEED_PARSER_*` environment variable integration.

See the [guide](docs/index.md), [configuration reference](docs/configuration.md), [migration guide](docs/migrating-from-php.md), and [security notes](docs/security.md).

## Compatibility

<!-- kit:compatibility -->
| Module | Framework | Lowest supported | Latest tested | Go |
| --- | --- | --- | --- | --- |
| `github.com/bowerbird-si/laravel-go-feed-parser` | `go.laravel.com` v0.7.0 | v0.7.0 | v0.7.0 | 1.27 |
<!-- /kit:compatibility -->

<!-- kit:counts -->
57 tests · 94 PHP fixtures · 5 fuzz targets (counted by `kit readme`)
<!-- /kit:counts -->

<!-- kit:related -->
## Related packages

- [`laravel-rust-feed-parser`](https://github.com/bowerbird-si/laravel-rust-feed-parser): the Rust version of this package.
- [`laravel-go-feed`](https://github.com/bowerbird-si/laravel-go-feed): build and serve RSS 2.0, Atom 1.0, and JSON Feed 1.1 responses.
<!-- /kit:related -->

## Contributing

Issues and pull requests are welcome, of any size: bug reports, failing test cases, docs fixes, new
features. Contributions written with AI coding agents are welcome too; please say what you checked. Run
`scripts/kit ci` before opening a pull request, and see [CONTRIBUTING.md](CONTRIBUTING.md). If you aren't
sure, open an issue first.

## Credits

Based on [simplepie/simplepie](https://github.com/simplepie/simplepie) 1.9.0 (`BSD-3-Clause`). Translated source portions remain subject to the BSD-3-Clause terms in [LICENSES/BSD-3-Clause.txt](LICENSES/BSD-3-Clause.txt) and the upstream copyright notices in [NOTICE](NOTICE).

## Status and licence

Maintenance status: active.

Original Go code in this repository is licensed under the [MIT licence](LICENSE); translated code ported from [`simplepie/simplepie`](https://github.com/simplepie/simplepie) 1.9.0 remains subject to the BSD-3-Clause terms in [LICENSES/BSD-3-Clause.txt](LICENSES/BSD-3-Clause.txt) and [NOTICE](NOTICE).

<!-- kit:licence -->
Licence: `MIT AND BSD-3-Clause`. The [MIT licence](LICENSE) covers the code. See [NOTICE](NOTICE) and [LICENSES/](LICENSES/) for bundled data.
<!-- /kit:licence -->

Community package, not affiliated with Laravel.
