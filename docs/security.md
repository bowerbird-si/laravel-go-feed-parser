# Security

Trust boundaries, defences enforced by `laravel-go-feed-parser`, and application responsibilities when fetching and rendering untrusted feeds.

## Trust boundaries

Every remote URL, HTTP header, redirect `Location`, HTML page, XML document, cache payload, and feed content string is treated as untrusted input. See the full threat model in [`design/threat-model.md`](../design/threat-model.md).

## What the package enforces

- **No XXE or DTD expansion**: XML is parsed with Go's `encoding/xml` decoder without external entity loading. `<!ENTITY` declarations inside or outside `DOCTYPE` subsets (including UTF-16 and UTF-32 feeds after transcoding) and duplicate expanded XML attributes are rejected with `ErrInvalidXML`. Named HTML4 character references are resolved from a fixed static table.
- **Pre-flight and parsing bounds**:
  - XML pre-flight rejects start tags over `MaxStartTagBytes` (`64 KiB`) before attribute allocation; parsing bounds document bytes (`10 MiB`), decoded text/XHTML budgets, nesting depth (`128`), attributes per element (`256`), total elements (`250,000`), items (`10,000`), enclosures per item (`256`), and encoding retries (`8`).
  - Namespace declarations: a namespace name is resolved once, at its declaration, after its character references are decoded, and the decoded-bytes budget counts it with each element and attribute in that namespace. At most 256 declarations are in scope at one time (`MaxXMLNamespaceDeclarations`, a fixed bound). A prefix that is not declared, a prefix declared with an empty namespace name, a declaration that XML forbids, and a closing tag that differs from its opening tag are refused with `ErrInvalidXML`, as SimplePie's parser refuses them.
  - HTML sanitisation and autodiscovery run a streaming `html.Tokenizer` pre-flight check against `MaxHTMLNodes` (`100,000` tokens), `MaxHTMLDepth` (`128` lexical nesting depth, handling HTML5 optional sibling close tags and treating non-void self-closing tags as open), and `MaxAttributesPerElement` (`256`) before `html.Parse` / `html.ParseFragment` allocates a DOM tree, and bound retained discovery candidates (`512`), URL length (`8,192`), `srcset` candidates (`32`), and aggregate discovery URL bytes (`1 MiB`).
- **SSRF protection on fetch and autodiscovery**:
  - Only `http://` and `https://` schemes without URL credentials (userinfo) are allowed; explicit non-feed schemes such as `file://` and `gopher://` are never rewritten to HTTP.
  - `localhost`, `*.localhost`, scoped IPv6 zone literals/addresses, loopback (`127.0.0.0/8`, `::1`), RFC 1918 private ranges, IPv6 ULA (`fc00::/7`), CGNAT (`100.64.0.0/10`), link-local / cloud metadata (`169.254.0.0/16`, `fe80::/10`), multicast, documentation, unspecified, transition ranges, and IPv4-mapped IPv6 addresses (`::ffff:127.0.0.1`) are blocked by default.
  - `NewSafeTransport` disables implicit environment proxies (`Proxy = nil`), resolves DNS once via `ResolveAndCheckHost`, rejects any host if **any** returned IP is blocked or zoned, and dials the validated IP directly while preserving the original hostname for TLS SNI and certificate verification.
  - Both `SafeHTTPClient` and `laravelfeedparser` share `NewSafeCheckRedirect`, capping redirects (`MaxRedirects = 5`, or `0` via `DisableRedirects` / `Config.MaxRedirects = 0`), re-validating every hop, and permanently stripping `Authorization`, `Proxy-Authorization`, and `Cookie` on every remaining hop once a redirect crosses an origin boundary.
  - Both raw wire bytes and gzip/deflate decompressed output bytes are bounded by `MaxResponseBytes` (`10 MiB`) to prevent decompression bombs.
  - Total request wall-clock timeout (`10s`) and TCP/TLS handshake timeouts (`5s`) are enforced on every fetch, including streamed responses in `laravelfeedparser`.
- **HTML and URL sanitisation**:
  - Enforces a positive passive-HTML element allowlist by default (`EnforceAllowlist: true`), dropping foreign-namespace subtrees (`<svg>`, `<math>`), dangerous tags (`<script>`, `<style>`, `<template>`, `<link>`, `<plaintext>`, `<iframe>`, `<object>`, `<embed>`, `<form>`, `<meta>`, `<base>`, etc.), HTML comments (dropping any comment containing `--`, `<`, or `>` even when `StripComments = false`), all `on*` event attributes, `iframe[srcdoc]`, `formaction`, `ping`, unsafe `srcset` entries, and `javascript:`/`vbscript:`/`data:`/`file:` URLs.
  - Atom MIME-form `text/html` and `application/xhtml+xml` route through HTML/XHTML sanitisation; unknown, XML, and binary/base64-only Atom constructs are HTML-escaped so active markup cannot bypass sanitisation.
  - HTTP `Link` headers pass through the same IRI sanitiser and scheme filter as XML links.
- **Safe caching**: `DefaultCacheNameFilter` hashes keys with SHA-256; cached envelopes strip credentials and retain only `Content-Type`, `Content-Language`, `ETag`, `Last-Modified`, and `Link` headers on both read and write; `FileCache` writes atomically with mode `0600`, opens entries safely (`openat(O_NOFOLLOW|O_NONBLOCK)` on Linux; `os.OpenRoot` on non-Linux) with a regular-file check, and bounds file reads before JSON decoding. In `laravelfeedparser`, `go.laravel.com/cache` exposes typed `Get[T]` decoding, so `MaxCacheEnvelopeBytes` is enforced on writes and immediately upon read return.

## What your application must still do

- **Apply Content-Security-Policy (CSP)**: feed HTML is sanitised with a passive allowlist, not as a replacement for a strict browser CSP when rendering third-party HTML in web views.
- **Rate-limit feed fetches**: cap how often users can trigger fetches or autodiscovery against arbitrary URLs to avoid outbound bandwidth abuse and worker starvation.
- **Keep `AllowPrivateNetworks` false**: do not enable `FEED_PARSER_ALLOW_PRIVATE_NETWORKS=true` in applications accepting untrusted URLs.
- **Do not leak raw internal errors**: map `ErrBlockedURL`, `ErrFetchFailed`, and `ErrLimitExceeded` to generic client-facing messages rather than echoing internal DNS or IP diagnostics.

## Reporting a vulnerability

Report security issues privately following [`SECURITY.md`](../SECURITY.md).
