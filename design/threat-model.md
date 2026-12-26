# Threat model

`laravel-go-feed-parser` fetches, discovers, parses, sanitises, and caches untrusted RSS, Atom, and HTML documents from remote servers. Every network response, XML document, HTML fragment, HTTP header, and URL is untrusted input.

## Assets and security goals

1. **Host network and internal services** — prevent Server-Side Request Forgery (SSRF) during feed fetching, HTTP redirects, and HTML feed autodiscovery.
2. **Application availability (CPU, memory, file descriptors)** — bound document sizes, XML nesting, element/attribute/item counts, HTML DOM size, redirects, decompression expansion, autodiscovery probes, and request/connection timeouts.
3. **Browser and downstream HTML consumers** — sanitise untrusted feed item HTML/XHTML to remove executable scripts, event-handler attributes, dangerous elements, and unsafe URI schemes (`javascript:`, `vbscript:`, `data:`).
4. **Local filesystem and cache integrity** — prevent path traversal in file-based caches, avoid leaking credentials in URLs or cache keys, and never open local files from feed URLs.

## Trust boundaries

| Boundary | Untrusted input | Controls |
| --- | --- | --- |
| Feed URL / HTTP fetch | Remote URLs, DNS answers, HTTP redirects, headers, compressed bodies | Scheme allowlist (`http`/`https`), DNS resolution + IP blocklist before dial (pinned IP dial to prevent DNS rebinding), redirect hop cap and re-validation on every hop, credential header stripping on cross-origin redirects, connect/TLS/total timeouts, compressed and uncompressed response size caps |
| Autodiscovery (`Locator`) | HTML pages, `<base href>`, `<link>`, `<a>`, `<area>` | HTML size/node/depth caps, `MaxCheckedFeeds` probe cap (default 10), every candidate URL passes through the same SSRF-safe fetcher |
| XML parser | Feed bytes, XML declarations, DOCTYPEs, entities, namespaces, attributes | No external entities, no DTD expansion, reject internal `<!ENTITY` subsets, static non-recursive HTML4 named-entity table, bounds on document bytes, nesting depth, attributes per element, total elements, and item count |
| Character-set decoder | HTTP `Content-Type` charset, BOM, XML declaration encoding | Explicit encoding attempt cap, bounded input size, validated charset table |
| HTML sanitiser | Item titles, summaries, full HTML/XHTML content | `golang.org/x/net/html` parser with byte/node/depth bounds, SimplePie tag/attribute strip rules, strip all `on*` event handlers by default, strip unsafe URI schemes (`javascript:`, `vbscript:`, `data:`) in URL attributes, resolve relative URLs safely |
| Cache layer | Cache keys (URLs), cached payloads, file paths | Hashed cache filenames (`sha256` by default, no raw path components), atomic write + rename with `0600` permissions in `FileCache`, bounded entry count in `MemoryCache` |

## Threats and mitigations

### T1: SSRF and DNS rebinding (fetching, redirects, autodiscovery)
- **Attack:** Attacker supplies `http://169.254.169.254/latest/meta-data/`, `http://127.0.0.1/`, `http://[::ffff:127.0.0.1]/`, `http://0.0.0.0/`, `http://100.64.0.1/`, `file:///etc/passwd`, a redirect from a public URL to an internal IP, an HTML `<link rel="alternate" href="http://10.0.0.1/feed">` during autodiscovery, or a DNS name that resolves to a public IP on first lookup and `127.0.0.1` on dial.
- **Mitigation:**
  - Reject all URL schemes except `http` and `https`, reject URL credentials (userinfo), and reject scoped IPv6 zone literals/addresses (`%zone`).
  - Resolve DNS once in a custom `DialContext`, reject any zoned IPv6 address, unmap IPv4-mapped IPv6 addresses, reject if **any** returned IP falls into loopback, private (RFC 1918 / ULA), link-local, CGNAT (`100.64.0.0/10`), multicast, unspecified, documentation, benchmarking, NAT64 (`64:ff9b::/96`), 6to4 (`2002::/16`), Teredo (`2001::/32`), or reserved ranges, and dial the validated IP directly while preserving the original hostname for TLS SNI and certificate verification.
  - Re-validate scheme, host, userinfo, and resolved IPs on every redirect hop via the shared `NewSafeCheckRedirect` policy; cap hops at `MaxRedirects` (default 5).
  - Disable implicit environment proxies (`HTTP_PROXY`) on the default safe transport so proxy resolution cannot bypass IP checks.
  - Permanently strip `Authorization`, `Proxy-Authorization`, and `Cookie` headers on every remaining hop once any redirect crosses an origin boundary.
  - Allow private networks only when explicitly opted in via `WithAllowPrivateNetworks(true)` (intended for tests or explicitly trusted internal networks; default `false`).

### T2: XXE and Billion Laughs (XML entity expansion)
- **Attack:** Malicious feed declares external entities (`<!ENTITY xxe SYSTEM "file:///etc/passwd">`) or nested internal entities (`&lol9;`).
- **Mitigation:**
  - Go's `encoding/xml` does not fetch external entities or expand DTD entities.
  - The pre-parser explicitly rejects any `<!DOCTYPE` containing an `<!ENTITY` declaration (`ErrInvalidXML`) and strips simple header-only `<!DOCTYPE ...>` declarations (such as legacy RSS 0.91 DOCTYPEs) without network access.
  - Named HTML4 entities (`&nbsp;`, `&mdash;`, etc.) are resolved via a static, non-recursive map in `xml.Decoder.Entity`.

### T3: Denial of service via oversized or pathological feeds/HTML
- **Attack:** Multi-gigabyte feed, gzip bomb, 10,000-level XML/HTML nesting, element with 100,000 attributes, 1,000,000 `<item>` entries, or slow-loris HTTP stream.
- **Mitigation:**
  - Enforce `MaxResponseBytes` (default 10 MiB) on both raw HTTP body reads and decompressed gzip/deflate streams.
  - Namespace declarations: the decoder only splits the document and the port keeps the declarations. A namespace name is resolved once, at its declaration; the name counts towards the decoded-bytes budget with each element and attribute in that namespace, before it is used as a map key; at most 256 declarations are in scope at one time (`MaxXMLNamespaceDeclarations`, a fixed bound); a prefix that is not declared and a closing tag that does not match its opening tag are refused.
  - Pre-scan XML start tags against `MaxStartTagBytes` (default 64 KiB) before attribute allocation, reject duplicate expanded attributes, and enforce `MaxDocumentBytes` (10 MiB), cumulative decoded text/XHTML budgets, `MaxNestingDepth` (128), `MaxAttributesPerElement` (256), `MaxTotalElements` (250,000), `MaxItems` (10,000), and `MaxEnclosuresPerItem` (256) with linear-time text accumulation and streaming SHA-256 enclosure deduplication.
  - Run a streaming `html.Tokenizer` pre-flight check against `MaxHTMLNodes` (100,000), `MaxHTMLDepth` (128), and `MaxAttributesPerElement` (256) before DOM allocation, and cap `MaxHTMLInputBytes` (5 MiB), `MaxURLLength` (8,192), `MaxDiscoveryCandidates` (512), and `MaxDiscoveryBytes` (1 MiB) with O(n) dot-segment normalization.
  - Enforce `MaxCacheEnvelopeBytes` (24 MiB) before JSON decoding in `FileCache`, `MemoryCache`, `Parser`, and `laravelfeedparser`.
  - Enforce `ConnectTimeout` (default 5s), `TLSHandshakeTimeout` (default 5s), and total request `Timeout` (default 10s).
  - Cap autodiscovery probes at `MaxCheckedFeeds` (default 10).

### T4: Cross-Site Scripting (XSS) in item HTML
- **Attack:** Feed items embed `<script>`, `<style>`, `<iframe>`, `<object>`, `<embed>`, `<form>`, `onload="..."`, `onerror="..."`, or `<a href="javascript:alert(1)">` / `<img src="data:image/svg+xml,...">`.
- **Mitigation:**
  - Parse HTML/XHTML using `golang.org/x/net/html` (real HTML5 parser, not regex) and enforce a positive passive-HTML element allowlist by default (`EnforceAllowlist = true`), dropping foreign-namespace subtrees (`<svg>`, `<math>`), dangerous elements (`<script>`, `<style>`, `<template>`, `<link>`, `<plaintext>`, `<xmp>`, `<iframe>`, `<object>`, `<embed>`, `<form>`, `<meta>`, `<base>`, etc.), and comments (`StripComments = true`, neutralising `--!>` / `-->` when retained).
  - Route Atom MIME-form `text/html` / `application/xhtml+xml` through HTML/XHTML sanitisation and HTML-escape unknown, XML, or base64-only Atom constructs; sanitise HTTP `Link` headers through the same IRI filter as XML links.
  - Strip all attributes in `StripAttributes`, all `on*` event-handler attributes (`StripAllEventHandlers = true`), `iframe[srcdoc]`, `formaction`, `action`, `ping`, unsafe `srcset` entries, and `javascript:`/`vbscript:`/`data:`/`file:` URLs (`BlockUnsafeURLSchemes = true`).
  - Note: If a caller overrides `StripHTMLTags` to allow `<iframe>`, SimplePie's default `AddAttributes` sets `sandbox="allow-scripts allow-same-origin"`. Applications allowing untrusted iframes should override `AddAttributes` to omit `allow-same-origin` or serve iframes from a separate origin.

### T5: Local file access and cache path traversal
- **Attack:** Passing a local filesystem path as a feed URL (which PHP SimplePie supports), or crafting a URL/cache key with `../` sequences to write outside the cache directory.
- **Mitigation:**
  - Feed fetching accepts only `http://` and `https://` URLs; local filesystem paths are never opened by `Fetch`. Callers wishing to parse local files read the bytes themselves and pass them to `Parse`.
  - `FileCache` hashes cache keys with SHA-256, writes atomically via a temporary file in the cache directory with mode `0600`, renames into place, opens entries with `openat(O_NOFOLLOW|O_NONBLOCK)` plus a regular-file `Stat` check (refusing symlinks and FIFOs), and bounds reads before JSON decoding. Cached feed envelopes strip credentials and persist only `Content-Type`, `Content-Language`, `ETag`, `Last-Modified`, and `Link` headers.

## Fuzzing

Fuzz targets cover every untrusted parser boundary:
- `FuzzParseXML`: raw feed bytes through encoding detection, XML parsing, and feed/item extraction.
- `FuzzSanitizeHTML`: untrusted HTML/XHTML fragments through the sanitiser with relative URL resolution.
- `FuzzParseDate`: arbitrary date strings through `DateParser.Parse`.
- `FuzzLocatorDiscover`: untrusted HTML documents through `<base>` and feed link extraction.
- `FuzzIRIResolve`: untrusted base and relative IRIs through parsing and absolutisation.
