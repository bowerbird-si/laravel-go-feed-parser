# Sanitisation and autodiscovery

Control how item HTML is sanitised, how relative links are resolved, how feeds are discovered from HTML pages, and how responses are cached.

## HTML sanitisation

Every HTML construct extracted from a feed (`Item.Content`, `Item.Description`, `Item.Title`, `Feed.Title`, `Feed.Description`) passes through `Sanitizer`, parsed with `golang.org/x/net/html` and serialised to match SimplePie's DOM output.

Default rules follow SimplePie 1.9.0 plus positive allowlist and XSS defences:

- **Element allowlist and stripped tags**: `EnforceAllowlist` defaults to `true`, permitting passive HTML elements (`DefaultAllowedHTMLTags()`) and dropping foreign-namespace subtrees (`<svg>`, `<math>`) plus dangerous elements (`<script>`, `<style>`, `<template>`, `<link>`, `<plaintext>`, `<xmp>`, `<noscript>`, `<iframe>`, `<object>`, `<embed>`, `<form>`, `<meta>`, `<base>`, `<frame>`, `<frameset>`). `StripHTMLTags` defaults to SimplePie's 19-tag list; set `EncodeInsteadOfStrip = true` to HTML-escape non-script/non-style stripped tags instead of removing them.
- **Stripped attributes**: SimplePie's 13-attribute strip list (`bgsound`, `expr`, `id`, `style`, `onclick`, `onerror`, `onfinish`, `onmouseover`, `onmouseout`, `onfocus`, `onblur`, `lowsrc`, `dynsrc`; `class` is preserved unless listed in `StripAttributes` or `RenameAttributes`), **plus** every `on*` event handler attribute when `StripAllEventHandlers` is enabled (default `true`).
- **URL resolution and scheme blocking**: relative URLs in `a[href]`, `img[src]`, `blockquote[cite]`, and SimplePie's URL-bearing attributes are resolved against the effective `xml:base` / feed URL via RFC 3986/3987 `AbsolutizeURL`. When `BlockUnsafeURLSchemes` is enabled (default `true`), `iframe[srcdoc]`, `formaction`, `action`, `ping`, unsafe `srcset`/`imagesrcset` entries, and `javascript:`, `vbscript:`, `data:`, and `file:` URLs are stripped even after whitespace or control-character obfuscation.
- **Comments, wrapper `<div>`, and HTTPS domains**: `StripComments` defaults to `true` (and retained comments neutralise `--!>` / `-->` sequences), `RemoveDiv` defaults to `true` (unwrapped at the DOM level), and `HTTPSDomains` rewrites matching `http://` links to `https://`.

Customise the sanitiser by cloning or constructing one and passing `WithSanitizer(san)`:

```go
san := feedparser.NewSanitizer()
san.HTTPSDomains = []string{"media.example.com"}

p, err := feedparser.New(feedparser.WithSanitizer(san))
```

## Feed autodiscovery and MIME sniffing

When `Parser.Fetch` receives a response whose sniffed MIME type is `text/html` (and `WithForceFeed(true)` is not set), or when you call `Parser.Discover` directly (which does not consult `WithForceFeed`), `Locator` searches for feeds in SimplePie's order:

1. `LocatorAutodiscovery`: `<link>`, `<a>`, and `<area>` elements with `rel="feed"` or `rel="alternate"` and a feed MIME type, honouring `<base href>` document order.
2. `LocatorLocalExtension`: same-host `<a>` links ending in `.rss`, `.rdf`, `.atom`, or `.xml`.
3. `LocatorLocalBody`: same-host `<a>` links containing `feed`, `rss`, `rdf`, `atom`, or `xml`.
4. `LocatorRemoteExtension`: external-host `<a>` links with feed extensions.
5. `LocatorRemoteBody`: external-host `<a>` links with feed keywords.

During `LocatorAutodiscovery`, `Locator` collects all working feed links up to `MaxCheckedFeeds` (default `10`; set `0` to disable candidate probing); fallback stages stop on the first working feed or when `MaxCheckedFeeds` is reached. Every probed candidate passes through the same SSRF-safe HTTP client.

Use `feedparser.DiscoverLinksFromHTML(htmlBytes, pageURL, limits)` to extract `<link>`/`<a>`/`<area>` candidates offline without making any network requests.

## Caching and conditional GET

Feed caching reduces bandwidth and prevents repeated autodiscovery probes:

- **Core package**: pass `WithCache(feedparser.NewMemoryCache(256))` or `WithCache(fileCache)` (`feedparser.NewFileCache(dir)` writes SHA-256-keyed files atomically with mode `0600`).
- **Laravel for Go adapter**: caching is enabled by default using `go.laravel.com/cache` (default store, or a named store via `FEED_PARSER_CACHE_STORE`).

When a cached feed expires, the parser sends `If-None-Match` (from cached `ETag`) and `If-Modified-Since` (from cached `Last-Modified`). A `304 Not Modified` refreshes the cache TTL and returns the cached feed without re-downloading the body. Enable `WithForceCacheFallback(true)` (or `FEED_PARSER_FORCE_CACHE_FALLBACK=true`) to serve stale cached data if an upstream refresh fails.

## HTML fragment output

With `StripComments = false`, character references in retained comments keep their original spelling. A leading newline in preformatted text survives even after a misplaced table tag.

Go builds an HTML5 tree. A header cell after an unclosed caption begins a table row and can introduce an implicit `tbody`. SimplePie 1.9.0 with libxml can leave that cell inside the caption. The Go allowlist continues to discard SVG and `noscript` subtrees, including their text.
