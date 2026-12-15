# laravel-go-feed-parser

Go port of [`simplepie/simplepie`](https://github.com/simplepie/simplepie) 1.9.0 for parsing RSS and Atom feeds, sanitising item HTML, discovering feeds from HTML pages, and fetching feeds safely.

The module splits into two packages:

- `github.com/bowerbird-si/laravel-go-feed-parser` (`feedparser`): framework-free core parser, HTML sanitiser, autodiscovery locator, cache backends, and SSRF-safe HTTP client depending only on the Go standard library, `golang.org/x/net`, and `golang.org/x/text`.
- `github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser`: Laravel for Go package wiring feed fetching through `go.laravel.com/httpclient`, caching through `go.laravel.com/cache`, and startup configuration through `FEED_PARSER_*` environment variables.

## Reading order

| If you want to... | Read |
| --- | --- |
| Install the module and parse or fetch your first feed | [Getting started](getting-started.md) |
| Read RSS, Atom, Dublin Core, iTunes, Media RSS, GeoRSS, dates, and encodings | [Parsing and namespaces](parsing-and-namespaces.md) |
| Configure HTML sanitisation, autodiscovery, and caching | [Sanitisation and autodiscovery](sanitization-and-discovery.md) |
| Ship concrete feed-reading workflows end to end | [Cookbook](cookbook.md) |
| Look up options, limits, environment variables, and error sentinels | [Configuration and errors](configuration.md) |
| Move existing PHP SimplePie code to Go and check every difference | [Migrating from PHP](migrating-from-php.md) |
| Diagnose common fetch, parse, encoding, or cache failures | [Troubleshooting](troubleshooting.md) |
| Understand trust boundaries, SSRF blocking, XML bounds, and XSS rules | [Security](security.md) |

Community package, not affiliated with Laravel.
