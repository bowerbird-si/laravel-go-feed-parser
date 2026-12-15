// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"compress/flate"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// HTTPRequest describes an outgoing HTTP GET request executed by an [HTTPClient].
type HTTPRequest struct {
	URL     string
	Headers http.Header
}

// HTTPResponse holds the fetched HTTP response payload and redirect metadata.
//
// PHP equivalent: SimplePie\HTTP\Response.
type HTTPResponse struct {
	StatusCode   int
	Headers      http.Header
	Body         []byte
	FinalURL     string
	PermanentURL string
}

// HTTPClient executes HTTP requests for feed fetching and autodiscovery.
// Implementations must enforce timeouts, redirect limits, response size limits,
// and SSRF protections.
//
// PHP equivalent: SimplePie\HTTP\Client.
type HTTPClient interface {
	Get(ctx context.Context, req HTTPRequest) (*HTTPResponse, error)
}

// FetchOptions configures [SafeHTTPClient] and [NewSafeTransport].
type FetchOptions struct {
	Timeout             time.Duration
	ConnectTimeout      time.Duration
	TLSHandshakeTimeout time.Duration
	MaxRedirects        int
	// DisableRedirects rejects all HTTP redirects (0 hops allowed).
	DisableRedirects     bool
	MaxResponseBytes     int64
	UserAgent            string
	AllowPrivateNetworks bool
	// Resolver overrides DNS lookup (defaults to net.DefaultResolver).
	Resolver HostResolver
}

// HostResolver resolves a hostname to IP addresses. [*net.Resolver] implements it.
type HostResolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// DefaultFetchOptions returns secure default HTTP fetching parameters.
func DefaultFetchOptions() FetchOptions {
	limits := DefaultLimits()
	return FetchOptions{
		Timeout:              10 * time.Second,
		ConnectTimeout:       5 * time.Second,
		TLSHandshakeTimeout:  5 * time.Second,
		MaxRedirects:         limits.MaxRedirects,
		MaxResponseBytes:     limits.MaxResponseBytes,
		UserAgent:            "laravel-go-feed-parser/0.1 (SimplePie-compatible)",
		AllowPrivateNetworks: false,
	}
}

func (o FetchOptions) withDefaults() FetchOptions {
	d := DefaultFetchOptions()
	if o.Timeout <= 0 {
		o.Timeout = d.Timeout
	}
	if o.ConnectTimeout <= 0 {
		o.ConnectTimeout = d.ConnectTimeout
	}
	if o.TLSHandshakeTimeout <= 0 {
		o.TLSHandshakeTimeout = d.TLSHandshakeTimeout
	}
	if o.MaxRedirects <= 0 && !o.DisableRedirects {
		o.MaxRedirects = d.MaxRedirects
	}
	if o.MaxResponseBytes <= 0 {
		o.MaxResponseBytes = d.MaxResponseBytes
	}
	if o.UserAgent == "" {
		o.UserAgent = d.UserAgent
	}
	if o.Resolver == nil {
		o.Resolver = net.DefaultResolver
	}
	return o
}

// blockedPrefixes lists non-global RFC 6890 / IANA special-purpose IPv4 and IPv6
// ranges blocked in addition to netip.Addr's built-in IsLoopback / IsPrivate /
// IsLinkLocal / IsMulticast / IsUnspecified checks.
var blockedPrefixes = []netip.Prefix{
	// IPv4 special-purpose ranges
	netip.MustParsePrefix("0.0.0.0/8"),       // "This" network (RFC 1122)
	netip.MustParsePrefix("100.64.0.0/10"),   // Shared Address Space / CGNAT (RFC 6598)
	netip.MustParsePrefix("192.0.0.0/24"),    // IETF Protocol Assignments (RFC 6890)
	netip.MustParsePrefix("192.0.2.0/24"),    // TEST-NET-1 (RFC 5737)
	netip.MustParsePrefix("198.18.0.0/15"),   // Benchmarking (RFC 2544)
	netip.MustParsePrefix("198.51.100.0/24"), // TEST-NET-2 (RFC 5737)
	netip.MustParsePrefix("203.0.113.0/24"),  // TEST-NET-3 (RFC 5737)
	netip.MustParsePrefix("240.0.0.0/4"),     // Reserved (RFC 1112)
	netip.MustParsePrefix("255.255.255.255/32"),

	// IPv6 special-purpose ranges (including IPv4-embedding transition prefixes)
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("64:ff9b::/96"),   // NAT64 well-known (RFC 6052)
	netip.MustParsePrefix("64:ff9b:1::/48"), // NAT64 local-use (RFC 8215)
	netip.MustParsePrefix("100::/64"),       // Discard-only (RFC 6666)
	netip.MustParsePrefix("2001::/23"),      // IETF Protocol Assignments / Teredo (RFC 2928/4380)
	netip.MustParsePrefix("2001:db8::/32"),  // Documentation (RFC 3849)
	netip.MustParsePrefix("2002::/16"),      // 6to4 (RFC 3056)
	netip.MustParsePrefix("fc00::/7"),       // Unique Local Addresses (RFC 4193)
	netip.MustParsePrefix("fe80::/10"),      // Link-local unicast
	netip.MustParsePrefix("fec0::/10"),      // Deprecated site-local
	netip.MustParsePrefix("ff00::/8"),       // Multicast
}

// IsBlockedIP reports whether ip belongs to a loopback, private, link-local,
// CGNAT, multicast, unspecified, transition, scoped (zoned), or reserved
// address range. Scoped IPv6 addresses (with a non-empty zone) are always
// blocked under public-only policy; IPv4-mapped IPv6 addresses (such as
// ::ffff:127.0.0.1) are unmapped before classification.
func IsBlockedIP(ip netip.Addr) bool {
	if !ip.IsValid() || ip.Zone() != "" {
		return true
	}
	ip = ip.Unmap()
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}

// ValidateFetchURL validates that rawURL uses http or https, has a valid host,
// contains no control characters or URL credentials (userinfo), fits within
// the URL length cap, and (when allowPrivate is false) does not directly target
// a blocked or zoned IP literal or localhost.
func ValidateFetchURL(rawURL string, allowPrivate bool) (*url.URL, error) {
	if rawURL == "" {
		return nil, &Error{Kind: ErrBlockedURL, Op: "validate-url", Message: "empty URL"}
	}
	if len(rawURL) > maxAbsolutizedURLLength {
		return nil, &Error{Kind: ErrBlockedURL, Op: "validate-url", Message: "URL exceeds maximum allowed length"}
	}
	for i := 0; i < len(rawURL); i++ {
		if rawURL[i] < 0x20 || rawURL[i] == 0x7f {
			return nil, &Error{Kind: ErrBlockedURL, Op: "validate-url", Message: "URL contains control characters"}
		}
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, &Error{Kind: ErrBlockedURL, Op: "validate-url", URL: RemoveURLCredentials(rawURL), Message: "malformed URL", Err: err}
	}
	if u.User != nil {
		return nil, &Error{
			Kind:    ErrBlockedURL,
			Op:      "validate-url",
			URL:     RemoveURLCredentials(rawURL),
			Message: "URLs containing credentials (userinfo) are rejected",
		}
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return nil, &Error{
			Kind:    ErrBlockedURL,
			Op:      "validate-url",
			URL:     rawURL,
			Message: fmt.Sprintf("unsupported URL scheme %q (only http and https are allowed)", u.Scheme),
		}
	}
	host := u.Hostname()
	if host == "" {
		return nil, &Error{Kind: ErrBlockedURL, Op: "validate-url", URL: rawURL, Message: "URL is missing a host"}
	}
	if !allowPrivate {
		if strings.ContainsRune(host, '%') {
			return nil, &Error{
				Kind:    ErrBlockedURL,
				Op:      "validate-url",
				URL:     rawURL,
				Message: fmt.Sprintf("scoped IPv6 host %q is blocked by private-network policy", host),
			}
		}
		lowerHost := strings.ToLower(strings.TrimSuffix(host, "."))
		if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") {
			return nil, &Error{
				Kind:    ErrBlockedURL,
				Op:      "validate-url",
				URL:     rawURL,
				Message: fmt.Sprintf("host %q is blocked by private-network policy", host),
			}
		}
		if ip, err := netip.ParseAddr(host); err == nil {
			if IsBlockedIP(ip) {
				return nil, &Error{
					Kind:    ErrBlockedURL,
					Op:      "validate-url",
					URL:     rawURL,
					Message: fmt.Sprintf("IP address %s is blocked by private-network policy", ip),
				}
			}
		}
	}
	return u, nil
}

// ResolveAndCheckHost resolves host via resolver and validates that every
// resolved IP is allowed under allowPrivate. Returns the validated IPs so
// callers can dial a verified IP directly without a second DNS lookup.
func ResolveAndCheckHost(ctx context.Context, resolver HostResolver, host string, allowPrivate bool) ([]netip.Addr, error) {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if !allowPrivate && IsBlockedIP(ip) {
			return nil, &Error{
				Kind:    ErrBlockedURL,
				Op:      "dial",
				Message: fmt.Sprintf("IP address %s is blocked by private-network policy", ip),
			}
		}
		return []netip.Addr{ip.Unmap()}, nil
	}

	if !allowPrivate {
		lowerHost := strings.ToLower(strings.TrimSuffix(host, "."))
		if lowerHost == "localhost" || strings.HasSuffix(lowerHost, ".localhost") {
			return nil, &Error{
				Kind:    ErrBlockedURL,
				Op:      "dial",
				Message: fmt.Sprintf("host %q is blocked by private-network policy", host),
			}
		}
	}

	ips, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, &Error{
			Kind:    ErrFetchFailed,
			Op:      "dns",
			Message: fmt.Sprintf("DNS lookup failed for %q", host),
			Err:     err,
		}
	}
	if len(ips) == 0 {
		return nil, &Error{
			Kind:    ErrFetchFailed,
			Op:      "dns",
			Message: fmt.Sprintf("DNS lookup returned no addresses for %q", host),
		}
	}
	validated := make([]netip.Addr, 0, len(ips))
	for _, ip := range ips {
		if !allowPrivate && IsBlockedIP(ip) {
			return nil, &Error{
				Kind:    ErrBlockedURL,
				Op:      "dns",
				Message: fmt.Sprintf("host %q resolved to blocked IP %s", host, ip),
			}
		}
		validated = append(validated, ip.Unmap())
	}
	return validated, nil
}

// NewSafeTransport returns an [*http.Transport] that resolves DNS once, blocks
// private/link-local/reserved IP ranges (unless AllowPrivateNetworks is true),
// dials the validated IP directly to prevent DNS rebinding, and disables
// implicit environment proxy bypasses.
func NewSafeTransport(opts FetchOptions) *http.Transport {
	opts = opts.withDefaults()
	baseDialer := &net.Dialer{
		Timeout:   opts.ConnectTimeout,
		KeepAlive: 30 * time.Second,
	}

	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil // Do not route through environment proxies that bypass IP validation.
	tr.TLSHandshakeTimeout = opts.TLSHandshakeTimeout
	tr.ResponseHeaderTimeout = opts.Timeout
	tr.DisableCompression = true // We handle gzip/deflate explicitly with a decompression size cap.
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, &Error{Kind: ErrBlockedURL, Op: "dial", Message: "invalid address " + addr, Err: err}
		}
		ips, err := ResolveAndCheckHost(ctx, opts.Resolver, host, opts.AllowPrivateNetworks)
		if err != nil {
			return nil, err
		}
		var lastErr error
		for _, ip := range ips {
			target := net.JoinHostPort(ip.String(), port)
			conn, dialErr := baseDialer.DialContext(ctx, network, target)
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, &Error{
			Kind:    ErrFetchFailed,
			Op:      "dial",
			Message: fmt.Sprintf("failed to connect to %s", host),
			Err:     lastErr,
		}
	}
	return tr
}

// SafeHTTPClient fetches feeds over HTTP/HTTPS with SSRF protection, redirect
// validation, header scrubbing on cross-origin redirects, timeouts, and
// compressed/uncompressed response size caps.
type SafeHTTPClient struct {
	opts      FetchOptions
	transport http.RoundTripper
}

// NewSafeHTTPClient creates a [*SafeHTTPClient] with the given options.
func NewSafeHTTPClient(opts FetchOptions) *SafeHTTPClient {
	opts = opts.withDefaults()
	return &SafeHTTPClient{
		opts:      opts,
		transport: NewSafeTransport(opts),
	}
}

// NewSafeHTTPClientWithTransport creates a [*SafeHTTPClient] using a custom
// [http.RoundTripper] (for example, in tests or framework adapters), while
// keeping URL validation, redirect enforcement, and response size caps.
func NewSafeHTTPClientWithTransport(opts FetchOptions, transport http.RoundTripper) *SafeHTTPClient {
	opts = opts.withDefaults()
	if transport == nil {
		transport = NewSafeTransport(opts)
	}
	return &SafeHTTPClient{
		opts:      opts,
		transport: transport,
	}
}

// NewSafeCheckRedirect returns an [http.Client.CheckRedirect] policy shared by
// [SafeHTTPClient] and framework adapters. It caps redirects, re-validates
// every redirect target (and resolves DNS when checkDNS is true), records the
// first 301 permanent redirect URL into permanentURL, and permanently strips
// Authorization, Proxy-Authorization, and Cookie headers on every remaining hop
// once any redirect crosses an origin boundary.
func NewSafeCheckRedirect(opts FetchOptions, initialURL string, permanentURL *string, checkDNS bool) func(*http.Request, []*http.Request) error {
	opts = opts.withDefaults()
	maxRedirects := opts.MaxRedirects
	if opts.DisableRedirects {
		maxRedirects = 0
	}
	recorded301 := false
	crossedOrigin := false

	return func(nextReq *http.Request, via []*http.Request) error {
		if len(via) > maxRedirects {
			return &Error{
				Kind:    ErrRedirectLimit,
				Op:      "fetch",
				URL:     initialURL,
				Message: fmt.Sprintf("stopped after %d redirects", maxRedirects),
			}
		}
		if _, err := ValidateFetchURL(nextReq.URL.String(), opts.AllowPrivateNetworks); err != nil {
			return err
		}
		if checkDNS && !opts.AllowPrivateNetworks {
			if _, err := ResolveAndCheckHost(nextReq.Context(), opts.Resolver, nextReq.URL.Hostname(), false); err != nil {
				return err
			}
		}
		prev := via[len(via)-1]
		initial := via[0]
		if !recorded301 && permanentURL != nil && nextReq.Response != nil && nextReq.Response.StatusCode == http.StatusMovedPermanently {
			*permanentURL = nextReq.URL.String()
			recorded301 = true
		}
		// Once any hop crosses an origin boundary (scheme, host, or port), strip
		// sensitive headers on this hop and EVERY subsequent hop so Go's
		// initial-request header copying can never restore them later in the chain.
		if !crossedOrigin && (!sameOrigin(initial.URL, nextReq.URL) || !sameOrigin(prev.URL, nextReq.URL)) {
			crossedOrigin = true
		}
		if crossedOrigin {
			nextReq.Header.Del("Authorization")
			nextReq.Header.Del("Proxy-Authorization")
			nextReq.Header.Del("Cookie")
		}
		return nil
	}
}

// Get executes an HTTP GET request with full SSRF, redirect, timeout, and body
// size protections.
func (c *SafeHTTPClient) Get(ctx context.Context, req HTTPRequest) (*HTTPResponse, error) {
	if _, err := ValidateFetchURL(req.URL, c.opts.AllowPrivateNetworks); err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()

	permanentURL := req.URL

	httpClient := &http.Client{
		Transport:     c.transport,
		CheckRedirect: NewSafeCheckRedirect(c.opts, req.URL, &permanentURL, true),
	}

	hreq, err := http.NewRequestWithContext(reqCtx, http.MethodGet, req.URL, nil)
	if err != nil {
		return nil, &Error{Kind: ErrFetchFailed, Op: "fetch", URL: req.URL, Message: err.Error(), Err: err}
	}
	hreq.Header.Set("User-Agent", c.opts.UserAgent)
	hreq.Header.Set("Accept", DefaultHTTPAcceptHeader)
	hreq.Header.Set("Accept-Encoding", "gzip, deflate")
	for k, vals := range req.Headers {
		for i, v := range vals {
			if i == 0 {
				hreq.Header.Set(k, v)
			} else {
				hreq.Header.Add(k, v)
			}
		}
	}

	resp, err := httpClient.Do(hreq)
	if err != nil {
		var fpErr *Error
		if errors.As(err, &fpErr) {
			return nil, fpErr
		}
		return nil, &Error{Kind: ErrFetchFailed, Op: "fetch", URL: req.URL, Message: err.Error(), Err: err}
	}
	defer resp.Body.Close()

	body, err := ReadBoundedHTTPBody(resp.Body, resp.Header.Get("Content-Encoding"), c.opts.MaxResponseBytes)
	if err != nil {
		return nil, err
	}

	finalURL := req.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	headers := resp.Header.Clone()
	return &HTTPResponse{
		StatusCode:   resp.StatusCode,
		Headers:      headers,
		Body:         body,
		FinalURL:     finalURL,
		PermanentURL: permanentURL,
	}, nil
}

// ReadBoundedHTTPBody reads up to maxBytes from r, transparently decoding gzip
// or deflate Content-Encoding while capping BOTH raw wire bytes and decompressed
// output bytes to prevent decompression bombs.
func ReadBoundedHTTPBody(r io.Reader, contentEncoding string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = DefaultLimits().MaxResponseBytes
	}
	rawLimited := io.LimitReader(r, maxBytes+1)

	enc := strings.ToLower(strings.TrimSpace(contentEncoding))
	switch enc {
	case "", "identity":
		data, err := io.ReadAll(rawLimited)
		if err != nil {
			return nil, &Error{Kind: ErrFetchFailed, Op: "read-body", Message: err.Error(), Err: err}
		}
		if int64(len(data)) > maxBytes {
			return nil, &Error{
				Kind:    ErrLimitExceeded,
				Op:      "read-body",
				Message: fmt.Sprintf("response body exceeds maximum %d bytes", maxBytes),
			}
		}
		return data, nil

	case "gzip", "x-gzip":
		gr, err := gzip.NewReader(rawLimited)
		if err != nil {
			return nil, &Error{Kind: ErrFetchFailed, Op: "decompress", Message: "invalid gzip response: " + err.Error(), Err: err}
		}
		defer gr.Close()
		out, err := io.ReadAll(io.LimitReader(gr, maxBytes+1))
		if err != nil {
			return nil, &Error{Kind: ErrFetchFailed, Op: "decompress", Message: err.Error(), Err: err}
		}
		if int64(len(out)) > maxBytes {
			return nil, &Error{
				Kind:    ErrLimitExceeded,
				Op:      "decompress",
				Message: fmt.Sprintf("decompressed response body exceeds maximum %d bytes", maxBytes),
			}
		}
		return out, nil

	case "deflate":
		fr := flate.NewReader(rawLimited)
		defer fr.Close()
		out, err := io.ReadAll(io.LimitReader(fr, maxBytes+1))
		if err != nil {
			return nil, &Error{Kind: ErrFetchFailed, Op: "decompress", Message: err.Error(), Err: err}
		}
		if int64(len(out)) > maxBytes {
			return nil, &Error{
				Kind:    ErrLimitExceeded,
				Op:      "decompress",
				Message: fmt.Sprintf("decompressed response body exceeds maximum %d bytes", maxBytes),
			}
		}
		return out, nil

	default:
		// Unsupported content encoding; read raw bounded bytes.
		data, err := io.ReadAll(rawLimited)
		if err != nil {
			return nil, &Error{Kind: ErrFetchFailed, Op: "read-body", Message: err.Error(), Err: err}
		}
		if int64(len(data)) > maxBytes {
			return nil, &Error{
				Kind:    ErrLimitExceeded,
				Op:      "read-body",
				Message: fmt.Sprintf("response body exceeds maximum %d bytes", maxBytes),
			}
		}
		return data, nil
	}
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(a.Hostname(), b.Hostname()) &&
		effectivePort(a) == effectivePort(b)
}

func effectivePort(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	switch strings.ToLower(u.Scheme) {
	case "http":
		return "80"
	case "https":
		return "443"
	default:
		return ""
	}
}

func isAcceptedHTTPStatus(code int) bool {
	return code == http.StatusOK || (code > 206 && code < 300)
}
