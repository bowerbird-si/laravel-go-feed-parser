# Troubleshooting

Diagnose and resolve common failures when fetching, discovering, parsing, sanitising, or caching feeds.

## `ErrBlockedURL` when fetching a local test server

**Symptom:** `Fetch` or `Discover` fails with `feedparser: blocked URL: IP address 127.0.0.1 is blocked by private-network policy` or `host "localhost" is blocked`.

**Cause:** SSRF protection blocks loopback, RFC 1918 private networks, CGNAT, and link-local addresses by default.

**Fix:**
- In unit tests using `httptest.Server`, pass `feedparser.WithAllowPrivateNetworks(true)` (or set `cfg.AllowPrivateNetworks = true` in `laravelfeedparser.New`).
- In Laravel feature tests, stub remote URLs with `httpclienttest.New(client)` instead of running a loopback server.
- Never enable `AllowPrivateNetworks` in production endpoints that accept user-supplied URLs.

## `ErrAutodiscoveryFailed` on a valid RSS or Atom URL

**Symptom:** `Fetch` returns `ErrAutodiscoveryFailed` with `content-type "text/plain"` or `"application/octet-stream"` even though the URL serves XML.

**Cause:** Some servers mislabel feeds with `Content-Type: text/plain` or a non-HTML/non-XML MIME type that the content sniffer refuses to treat as a feed.

**Fix:** Pass `feedparser.WithForceFeed(true)` (or `FEED_PARSER_FORCE_FEED=true`) when fetching known feed endpoints that send incorrect `Content-Type` headers.

## `ErrInvalidXML` mentioning a namespace prefix

**Symptom:** `Parse` returns `ErrInvalidXML` with `an element or an attribute uses a namespace prefix that is not declared`, `a namespace prefix is declared with an empty namespace name`, or `a namespace declaration binds a prefix or a namespace name that XML reserves`.

**Cause:** The feed uses a prefix that no `xmlns` declaration binds, declares a prefix with an empty namespace name, or binds `xml` or `xmlns` to another namespace. SimplePie's parser refuses these feeds too. `Parse` also refuses a closing tag that differs from its opening tag, and more than 256 namespace declarations in scope at once (`ErrLimitExceeded`; the bound `MaxXMLNamespaceDeclarations` is fixed and not a field of `Limits`).

**Fix:** Declare every prefix the feed uses, and declare namespaces on the outer elements instead of again on each element inside. A namespace name may be written with character references: `http://www.w3.org/2005&#47;Atom` is the namespace of Atom.

## `ErrInvalidXML` mentioning `DOCTYPE` or entity declarations

**Symptom:** `Parse` returns `ErrInvalidXML` with `DOCTYPE internal entity declarations are forbidden`.

**Cause:** To prevent XXE and billion-laughs expansion attacks, `feedparser` rejects XML documents containing `<!ENTITY` declarations. Named HTML4 entities such as `&nbsp;`, `&mdash;`, and `&copy;` work without a DTD via the built-in static entity map.

**Fix:** Reject untrusted feeds that carry custom DTD entity definitions; do not bypass entity rejection.

## `ErrLimitExceeded` on a large feed or podcast archive

**Symptom:** `Parse` or `Fetch` returns `ErrLimitExceeded` with a message naming document bytes, response bytes, element count, or item count.

**Cause:** The feed exceeds `DefaultLimits()` (10 MiB response/document, 10,000 items, 250,000 elements, 128 nesting depth).

**Fix:** For trusted large archive feeds, raise only the specific limit needed via `feedparser.WithLimits(limits)` or `FEED_PARSER_MAX_RESPONSE_BYTES` / `FEED_PARSER_MAX_DOCUMENT_BYTES` / `FEED_PARSER_MAX_ITEMS`.

## `Item.Date()` returns `nil` on a feed with a custom timestamp format

**Symptom:** `item.Date()` is `nil` even though `item.RawDate()` is non-empty.

**Cause:** The feed uses a non-standard date format outside W3C-DTF, RFC 2822, RFC 850, and `asctime`.

**Fix:** Construct a `DateParser` with `feedparser.NewDateParser()`, register a custom callback via `dp.AddCallback(...)`, and pass `feedparser.WithDateParser(dp)` when building the parser.

## Cached feed does not update in tests

**Symptom:** Changing a stubbed feed response in a test still returns the first feed title.

**Cause:** `laravelfeedparser` enables caching for `1h` by default, so repeated fetches of the same URL hit Laravel's in-memory test cache.

**Fix:** Set `cfg.CacheEnabled = false` in tests that do not test caching, or inject `cfg.Clock = func() time.Time { return now }` to advance time deterministically past `cfg.CacheDuration`.
