# Configuration and errors

Reference for core `feedparser` options and limits, `laravelfeedparser` configuration and `FEED_PARSER_*` environment variables, and sentinel error types.

## Core parser options

Pass functional options to `feedparser.New(...)`, `feedparser.Parse(...)`, `feedparser.Fetch(...)`, or `feedparser.Discover(...)`:

| Option | Default | Purpose |
| --- | --- | --- |
| `WithLimits(Limits)` | `DefaultLimits()` | Override XML, HTML, and HTTP safety bounds |
| `WithTimeout(d)` | `10s` | Total HTTP request timeout |
| `WithConnectTimeout(d)` | `5s` | TCP dial timeout |
| `WithUserAgent(ua)` | `laravel-go-feed-parser/0.1 (SimplePie-compatible)` | Outgoing HTTP `User-Agent` header |
| `WithHTTPClient(client)` | `NewSafeHTTPClient` | Custom `HTTPClient` implementation |
| `WithAllowPrivateNetworks(bool)` | `false` | Opt in to fetching loopback/private/link-local hosts |
| `WithHostResolver(r)` | `net.DefaultResolver` | Custom DNS resolver for SSRF validation and dialing |
| `WithCache(c)` | `nil` (disabled) | Enable caching via `MemoryCache`, `FileCache`, or custom `Cache` |
| `WithCacheDuration(d)` | `1h` | Feed cache freshness TTL |
| `WithAutodiscoveryCacheDuration(d)` | `168h` (7 days) | Cached HTML-to-feed pointer TTL |
| `WithCacheNameFilter(fn)` | `DefaultCacheNameFilter` | Cache key derivation function (default SHA-256) |
| `WithForceCacheFallback(bool)` | `false` | Serve stale cached feed if refresh fails |
| `WithAutodiscovery(level)` | `LocatorAll` | Bitmask controlling HTML feed discovery stages |
| `WithMaxCheckedFeeds(n)` | `10` | Max candidate URLs probed during autodiscovery |
| `WithForceFeed(bool)` | `false` | Skip MIME sniffing and autodiscovery |
| `WithOrderByDate(bool)` | `true` | Sort `Feed.Items()` newest-first |
| `WithItemLimit(n)` | `0` (unlimited) | Per-feed item cap in multifeed merges |
| `WithInputEncoding(enc)` | `""` (auto) | Force an input charset before autodetection |
| `WithOutputEncoding(enc)` | `"UTF-8"` | Output encoding for sanitised strings |
| `WithSanitizer(s)` | `NewSanitizer()` | Custom HTML sanitiser configuration |
| `WithDateParser(dp)` | `NewDateParser()` | Custom date parser with extra callbacks |
| `WithClock(fn)` | `time.Now` | Override clock for deterministic cache tests |

## Default safety limits (`feedparser.Limits`)

| Field | Default | Protects against |
| --- | --- | --- |
| `MaxDocumentBytes` | `10 MiB` | Oversized XML documents |
| `MaxNestingDepth` | `128` | Deeply nested XML stack exhaustion |
| `MaxItems` | `10,000` | Excessive `<item>` / `<entry>` memory growth |
| `MaxAttributesPerElement` | `256` | Attribute-flood XML elements |
| `MaxTotalElements` | `250,000` | Element-flood XML documents |
| `MaxStartTagBytes` | `64 KiB` | Oversized XML start tags before attribute allocation |
| `MaxEnclosuresPerItem` | `256` | Per-item enclosure multiplication |
| `MaxHTMLInputBytes` | `5 MiB` | Oversized HTML fragments in sanitiser/locator |
| `MaxHTMLNodes` | `100,000` | Pre-flight token and DOM traversal bombs |
| `MaxHTMLDepth` | `128` | Deeply nested HTML trees |
| `MaxURLLength` | `8,192` | Oversized resolved URLs |
| `MaxDiscoveryCandidates` | `512` | Candidate link fan-out during HTML discovery |
| `MaxDiscoveryBytes` | `1 MiB` | Aggregate retained URL bytes during HTML discovery |
| `MaxRedirects` | `5` | Redirect loops and chains |
| `MaxCheckedFeeds` | `10` | Autodiscovery SSRF fan-out |
| `MaxResponseBytes` | `10 MiB` | Oversized responses and gzip/deflate decompression bombs |
| `MaxCacheEnvelopeBytes` | `24 MiB` | Oversized cached payloads before JSON decoding |
| `MaxEncodingAttempts` | `8` | Repeated transcoding passes |

One bound is not a field of `Limits`: `MaxXMLNamespaceDeclarations` (`256`) is the most namespace declarations that may be in scope at one time while a feed is read. A feed with more is refused with `ErrLimitExceeded`. The declarations of an element count towards `MaxAttributesPerElement`. The decoded-bytes budget, twice `MaxDocumentBytes`, counts the name of the namespace of every element outside XHTML content and of every attribute with a prefix, next to their names and values.

## Laravel for Go environment variables (`laravelfeedparser`)

`laravelfeedparser.New(...)` loads `FEED_PARSER_*` variables before running Go configure callbacks. Malformed values fail application startup closed.

| Environment variable | `Config` field | Default |
| --- | --- | --- |
| `FEED_PARSER_TIMEOUT` | `Timeout` | `10s` |
| `FEED_PARSER_CONNECT_TIMEOUT` | `ConnectTimeout` | `5s` |
| `FEED_PARSER_TLS_HANDSHAKE_TIMEOUT` | `TLSHandshakeTimeout` | `5s` |
| `FEED_PARSER_MAX_REDIRECTS` | `MaxRedirects` | `5` |
| `FEED_PARSER_USER_AGENT` | `UserAgent` | `laravel-go-feed-parser/0.1 (SimplePie-compatible)` |
| `FEED_PARSER_ALLOW_PRIVATE_NETWORKS` | `AllowPrivateNetworks` | `false` |
| `FEED_PARSER_CACHE_ENABLED` | `CacheEnabled` | `true` |
| `FEED_PARSER_CACHE_STORE` | `CacheStore` | `""` (default store) |
| `FEED_PARSER_CACHE_PREFIX` | `CachePrefix` | `"feedparser:"` |
| `FEED_PARSER_CACHE_DURATION` | `CacheDuration` | `1h` |
| `FEED_PARSER_AUTODISCOVERY_CACHE_DURATION` | `AutodiscoveryCacheDuration` | `168h` |
| `FEED_PARSER_FORCE_CACHE_FALLBACK` | `ForceCacheFallback` | `false` |
| `FEED_PARSER_AUTODISCOVERY` | `Autodiscovery` | `all` (`none`, `autodiscovery`, `all`, or bitmask) |
| `FEED_PARSER_MAX_CHECKED_FEEDS` | `MaxCheckedFeeds` | `10` |
| `FEED_PARSER_FORCE_FEED` | `ForceFeed` | `false` |
| `FEED_PARSER_ORDER_BY_DATE` | `OrderByDate` | `true` |
| `FEED_PARSER_ITEM_LIMIT` | `ItemLimit` | `0` |
| `FEED_PARSER_INPUT_ENCODING` | `InputEncoding` | `""` |
| `FEED_PARSER_OUTPUT_ENCODING` | `OutputEncoding` | `"UTF-8"` |
| `FEED_PARSER_MAX_RESPONSE_BYTES` | `Limits.MaxResponseBytes` | `10485760` |
| `FEED_PARSER_MAX_DOCUMENT_BYTES` | `Limits.MaxDocumentBytes` | `10485760` |
| `FEED_PARSER_MAX_ITEMS` | `Limits.MaxItems` | `10000` |

## Sentinel errors

Parser, fetch, validation, and configuration errors are returned as `*feedparser.Error` values (inspectable via `errors.As`) that match these sentinel errors via `errors.Is`. Low-level `FileCache` I/O failures may also return wrapped `os` errors.

| Sentinel | Trigger |
| --- | --- |
| `ErrInvalidConfig` | Invalid option, negative/excessive limit, CR/LF in header/prefix, or bad env var |
| `ErrBlockedURL` | Non-`http`/`https` scheme, URL credentials (userinfo), `localhost`, scoped IPv6 zone, or private/link-local/reserved IP (initial URL or redirect) |
| `ErrRedirectLimit` | Redirect hops exceeded `MaxRedirects` |
| `ErrLimitExceeded` | Document, start tag, response, decompressed body, cache envelope, nesting depth, attribute count, element count, or item count exceeded `Limits` |
| `ErrFetchFailed` | DNS failure, TCP/TLS dial error, timeout, or I/O failure |
| `ErrHTTPStatus` | Upstream returned an unsupported HTTP status (such as 404 or 503) |
| `ErrAutodiscoveryFailed` | URL returned non-feed content and no valid feed could be discovered |
| `ErrEmptyBody` | Input document or HTTP response body is empty |
| `ErrInvalidXML` | Malformed XML, duplicate XML attributes, or forbidden `<!ENTITY` / DTD entity declarations |
| `ErrNotAFeed` | Valid XML whose root element is not RSS, RDF, or Atom |
| `ErrEncoding` | Input could not be transcoded to UTF-8 |
