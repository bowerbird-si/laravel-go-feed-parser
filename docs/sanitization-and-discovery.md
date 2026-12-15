# Sanitisation and autodiscovery

Control how item HTML is sanitised, how relative links are resolved, how feeds are discovered from HTML pages, and how responses are cached.

## HTML sanitisation

Every HTML construct extracted from a feed (`Item.Content`, `Item.Description`, `Item.Title`, `Feed.Title`, `Feed.Description`) passes through `Sanitizer`, parsed with `golang.org/x/net/html` and serialised to match SimplePie's DOM output.

Default rules follow SimplePie 1.9.0 plus additional XSS defences:

- **Stripped elements**: `base`, `blink`, `body`, `doctype`, `embed`, `font`, `form`, `frame`, `frameset`, `html`, `iframe`, `input`, `marquee`, `meta`, `noscript`, `object`, `param`, `script`, `style` (plus `plaintext`). Set `Sanitizer.EncodeInsteadOfStrip = true` to HTML-escape stripped tags instead of dropping them.
- **Stripped attributes**: SimplePie's default attribute strip list (`bgsound`, `class`, `expr`, `id`, `style`, `onclick`, `onerror`, `onfinish`, `onmouseover`, `onmouseout`, `onfocus`, `onblur`, `lowsrc`, `dynsrc`) **plus** every `on*` event handler attribute and `iframe[srcdoc]` when `StripAllEventHandlers` is enabled (default `true`).
- **URL resolution and scheme blocking**: relative URLs in `a[href]`, `img[src]`, `blockquote[cite]`, and SimplePie's URL-bearing attributes are resolved against the effective `xml:base` / feed URL via RFC 3986/3987 `AbsolutizeURL`. When `BlockUnsafeURLSchemes` is enabled (default `true`), `javascript:`, `vbscript:`, and `data:` URLs are stripped even after whitespace or control-character obfuscation.
- **Comments, wrapper `<div>`, and HTTPS domains**: `StripComments` defaults to `false`, `RemoveDiv` defaults to `true`, and `HTTPSDomains` rewrites matching `http://` links to `https://`.

Customise the sanitiser by cloning or constructing one and passing `WithSanitizer(san)`:

```go
san := feedparser.NewSanitizer()
san.HTTPSDomains = []string{"media.example.com"}

p, err := feedparser.New(feedparser.WithSanitizer(san))
```

## Feed autodiscovery and MIME sniffing

When `Parser.Fetch` or `Parser.Discover` receives a response whose sniffed MIME type is `text/html` (and `WithForceFeed(true)` is not set), `Locator` searches for feeds in SimplePie's order:

1. `LocatorAutodiscovery`: `<link>`, `<a>`, and `<area>` elements with `rel="feed"` or `rel="alternate"` and a feed MIME type, honouring `<base href>` document order.
2. `LocatorLocalExtension`: same-host `<a>` links ending in `.rss`, `.rdf`, `.atom`, or `.xml`.
3. `LocatorLocalBody`: same-host `<a>` links containing `feed`, `rss`, `rdf`, `atom`, or `xml`.
4. `LocatorRemoteExtension`: external-host `<a>` links with feed extensions.
5. `LocatorRemoteBody`: external-host `<a>` links with feed keywords.

Probing stops once a working feed is found or `MaxCheckedFeeds` (default `10`) candidates have been checked. Every probed candidate passes through the same SSRF-safe HTTP client.

Use `feedparser.DiscoverLinksFromHTML(htmlBytes, pageURL, limits)` to extract `<link>`/`<a>`/`<area>` candidates offline without making any network requests.

## Caching and conditional GET

Feed caching reduces bandwidth and prevents repeated autodiscovery probes:

- **Core package**: pass `WithCache(feedparser.NewMemoryCache(256))` or `WithCache(fileCache)` (`feedparser.NewFileCache(dir)` writes SHA-256-keyed files atomically with mode `0600`).
- **Laravel for Go adapter**: caching is enabled by default using `go.laravel.com/cache` (default store, or a named store via `FEED_PARSER_CACHE_STORE`).

When a cached feed expires, the parser sends `If-None-Match` (from cached `ETag`) and `If-Modified-Since` (from cached `Last-Modified`). A `304 Not Modified` refreshes the cache TTL and returns the cached feed without re-downloading the body. Enable `WithForceCacheFallback(true)` (or `FEED_PARSER_FORCE_CACHE_FALLBACK=true`) to serve stale cached data if an upstream refresh fails.
