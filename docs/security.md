# Security

Trust boundaries, defences enforced by `laravel-go-feed-parser`, and application responsibilities when fetching and rendering untrusted feeds.

## Trust boundaries

Every remote URL, HTTP header, redirect `Location`, HTML page, XML document, and feed content string is treated as untrusted input. See the full threat model in [`design/threat-model.md`](../design/threat-model.md).

## What the package enforces

- **No XXE or DTD expansion**: XML is parsed with Go's `encoding/xml` decoder without external entity loading. `<!ENTITY` declarations inside or outside `DOCTYPE` subsets are rejected with `ErrInvalidXML`. Named HTML4 character references are resolved from a fixed static table.
- **Bounded parsing**: `Limits` caps XML document bytes (`10 MiB`), nesting depth (`128`), attributes per element (`256`), total XML elements (`250,000`), items (`10,000`), HTML bytes (`5 MiB`), HTML DOM nodes (`100,000`), HTML depth (`128`), and encoding retries (`8`).
- **SSRF protection on fetch and autodiscovery**:
  - Only `http://` and `https://` schemes are allowed.
  - `localhost`, `*.localhost`, loopback (`127.0.0.0/8`, `::1`), RFC 1918 private ranges, IPv6 ULA (`fc00::/7`), CGNAT (`100.64.0.0/10`), link-local / cloud metadata (`169.254.0.0/16`, `fe80::/10`), multicast, documentation, unspecified, and IPv4-mapped IPv6 addresses (`::ffff:127.0.0.1`) are blocked by default.
  - `NewSafeTransport` disables implicit environment proxies (`Proxy = nil`), resolves DNS once via `ResolveAndCheckHost`, rejects any host if **any** returned IP is blocked, and dials the validated IP directly to prevent DNS-rebinding TOCTOU races.
  - Redirects are capped (`MaxRedirects = 5`), re-validated on every hop, and strip `Authorization`, `Proxy-Authorization`, and `Cookie` headers across origins.
  - Both raw wire bytes and gzip/deflate decompressed output bytes are bounded by `MaxResponseBytes` (`10 MiB`) to prevent decompression bombs.
  - Total request wall-clock timeout (`10s`) and TCP/TLS handshake timeouts (`5s`) are enforced on every fetch, including streamed responses in `laravelfeedparser`.
- **HTML sanitisation**: removes dangerous tags (`script`, `style`, `iframe`, `object`, `embed`, `form`, `meta`, `base`, etc.), strips all `on*` event handler attributes and `iframe[srcdoc]`, and blocks `javascript:`, `vbscript:`, and `data:` URLs (including whitespace/control-character obfuscated variants).
- **Safe cache keys and file permissions**: `DefaultCacheNameFilter` hashes URLs with SHA-256; `FileCache` writes atomically with mode `0600` inside the cache root directory.

## What your application must still do

- **Apply Content-Security-Policy (CSP)**: feed HTML is sanitised for parity with SimplePie plus XSS hardening, not as a replacement for a strict browser CSP when rendering third-party HTML in web views.
- **Rate-limit feed fetches**: cap how often users can trigger fetches or autodiscovery against arbitrary URLs to avoid outbound bandwidth abuse and worker starvation.
- **Keep `AllowPrivateNetworks` false**: do not enable `FEED_PARSER_ALLOW_PRIVATE_NETWORKS=true` in applications accepting untrusted URLs.
- **Do not leak raw internal errors**: map `ErrBlockedURL`, `ErrFetchFailed`, and `ErrLimitExceeded` to generic client-facing messages rather than echoing internal DNS or IP diagnostics.

## Reporting a vulnerability

Report security issues privately following [`SECURITY.md`](../SECURITY.md).
