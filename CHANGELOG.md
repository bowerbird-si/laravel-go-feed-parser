# Changelog

All notable changes to this project are documented in this file.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to
[Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

## [0.5.0] - 2026-12-30

### Changed

- **Breaking:** Retained HTML comments keep their original character references. Preformatted text keeps its leading newline and a table header after a caption keeps its cell.

### Migration from 0.4

Update saved HTML snapshots. For example, `<pre>` followed by a newline and `x</pre>` used to produce `<pre>x</pre>`. The output now includes the newline before x. The default still strips comments.

## [0.4.1] - 2026-12-29

### Changed

- XML feed parsing now refuses malformed colon-delimited element, attribute, and `xmlns` names (such as `<:entry>`, `<entry:>`, or `<p:a:entry>`) with `ErrInvalidXML`, matching SimplePie 1.9.0; feeds that were previously read are now refused.

## [0.4.0] - 2026-12-28

Requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.7.0 (was v0.5.0).

### Migration from 0.3

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.3.0
    go.laravel.com v0.5.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.7.0 github.com/bowerbird-si/laravel-go-feed-parser@v0.4.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.4.0
    go.laravel.com v0.7.0
)
```

No package API changes are needed.

## [0.3.0] - 2026-12-26

Requires `go.laravel.com` v0.5.0 (was v0.4.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.5.0 (was v0.4.0).
- Upgrades the package kit to kit-v0.3.31.
- XML: at most 256 namespace declarations (`MaxXMLNamespaceDeclarations`, a fixed bound) may be in scope at one time. A feed with more is refused with `ErrLimitExceeded`; before, any number was read.
- XML: the decoded-bytes budget counts the name of the namespace of every element outside XHTML content and of every attribute with a prefix, next to their names and values. A feed that passed the budget before may now exceed it. See [Configuration](docs/configuration.md).
- XML: a closing tag must repeat the name of its opening tag as it is written. `</b:x>` does not close `<a:x>`; before, it did.
- XML: namespace names are resolved once per declaration.

### Added

- A Discord community badge, a "Questions and help" contact in the issue chooser and `SUPPORT.md`.

### Fixed

- XML: an element or an attribute whose namespace prefix is not declared, a prefix declared with an empty namespace name, and a declaration that XML forbids (such as `xml` bound to another namespace) are refused with `ErrInvalidXML`. SimplePie's parser refuses them; the port read the feed and treated those elements as being in no namespace.

### Migration from 0.2

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.2.0
    go.laravel.com v0.4.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.5.0 github.com/bowerbird-si/laravel-go-feed-parser@v0.3.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.3.0
    go.laravel.com v0.5.0
)
```

No package API changes are needed.

## [0.2.1] - 2026-12-30

### Fixed

- Handle XML namespace declarations more strictly.

## [0.2.0] - 2026-12-17

Requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Changed

- **Breaking:** requires `go.laravel.com` v0.4.0 (was v0.3.0).

### Migration from 0.1

Before, your application's `go.mod` listed:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.1.0
    go.laravel.com v0.3.0
)
```

Update both dependencies:

```sh
go get go.laravel.com@v0.4.0 github.com/bowerbird-si/laravel-go-feed-parser@v0.2.0
go mod tidy
```

After, your `go.mod` should list:

```go
require (
    github.com/bowerbird-si/laravel-go-feed-parser v0.2.0
    go.laravel.com v0.4.0
)
```

No package API changes are needed.

## [0.1.1] - 2026-12-30

### Fixed

- Handle XML namespace declarations more strictly.

## [0.1.0] - 2026-12-15

### Added

- Framework-free core package (`feedparser`, Go 1.27+, stdlib + `golang.org/x/net` + `golang.org/x/text`) ported from `simplepie/simplepie` 1.9.0 (`MIT AND BSD-3-Clause`):
  - RSS 0.90, 0.91 (Netscape and Userland), 0.92–0.94, 1.0 (RDF), 2.0 and Atom 0.3 / 1.0 parsing with Dublin Core, `content:encoded`, iTunes, Media RSS, GeoRSS/W3C Geo, `xml:base`, and `xml:lang`.
  - Character-set detection (BOM, XML declaration, HTTP `Content-Type`, RFC 3023) and legacy charset transcoding via `golang.org/x/text`.
  - W3C-DTF, RFC 2822 (comments, multilingual day/month names, timezone abbreviations), RFC 850, and `asctime` date normalisation plus custom `DateParser` callbacks.
  - SimplePie HTML sanitiser hardened with a positive passive-HTML element allowlist, pre-flight `html.Tokenizer` resource budgets, comment stripping, `on*` event handler removal, and unsafe URL scheme / `srcdoc` / `srcset` filtering.
  - Content-type sniffer, HTML feed autodiscovery (`<link>`, `<a>`, `<area>`, `<base href>`, local/remote extension and keyword heuristics), multifeed `MergeItems` / `FetchAll`, conditional GET (`ETag` / `Last-Modified` / `304`), 301 permanent URL tracking, `MemoryCache`, and SHA-256 atomic `FileCache`.
  - SSRF-safe `SafeHTTPClient` and `NewSafeTransport` (post-DNS private/link-local/zoned-IPv6 blocking with pinned dialing and TLS SNI preservation, URL userinfo rejection, shared multi-hop cross-origin credential scrubbing, redirect caps, proxy bypass disabled, bounded gzip/deflate decompression).
- Laravel for Go adapter package (`laravelfeedparser`, tested with `go.laravel.com` v0.3.0) wiring `go.laravel.com/httpclient`, `go.laravel.com/cache`, and fail-closed `FEED_PARSER_*` environment variable configuration.
- 94 shared PHP parity fixtures synced from `bowerbird-si/laravel-rust-feed-parser`, 5 Go fuzz targets, security regression suite, and user documentation in `docs/`.
