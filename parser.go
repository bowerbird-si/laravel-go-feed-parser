// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"
)

// Option configures a [*Parser].
type Option func(*Parser)

// Parser fetches, discovers, caches, parses, and sanitises RSS and Atom feeds.
// A Parser is safe for concurrent use once constructed via [New].
//
// PHP equivalent: SimplePie\SimplePie.
type Parser struct {
	fetchOpts                  FetchOptions
	httpClient                 HTTPClient
	cache                      Cache
	cacheEnabled               bool
	cacheDuration              time.Duration
	autodiscoveryCacheDuration time.Duration
	cacheNameFilter            NameFilter
	forceCacheFallback         bool
	autodiscovery              LocatorLevel
	maxCheckedFeeds            int
	maxCheckedFeedsSet         bool
	forceFeed                  bool
	orderByDate                bool
	itemLimit                  int
	inputEncoding              string
	sanitizer                  *Sanitizer
	dateParser                 *DateParser
	limits                     Limits
	clock                      func() time.Time
	configErr                  error
}

// New constructs a [*Parser] with secure defaults and applies opts.
func New(opts ...Option) (*Parser, error) {
	p := &Parser{
		fetchOpts:                  DefaultFetchOptions(),
		cacheEnabled:               false,
		cacheDuration:              3600 * time.Second,
		autodiscoveryCacheDuration: 604800 * time.Second,
		cacheNameFilter:            DefaultCacheNameFilter,
		autodiscovery:              LocatorAll,
		maxCheckedFeeds:            DefaultLimits().MaxCheckedFeeds,
		orderByDate:                true,
		sanitizer:                  NewSanitizer(),
		dateParser:                 NewDateParser(),
		limits:                     DefaultLimits(),
		clock:                      time.Now,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(p)
		}
	}
	if p.configErr != nil {
		return nil, p.configErr
	}
	if err := p.limits.Validate(); err != nil {
		return nil, err
	}
	p.limits = p.limits.withDefaults()
	if !p.maxCheckedFeedsSet {
		p.maxCheckedFeeds = p.limits.MaxCheckedFeeds
	}
	p.sanitizer.Limits = p.limits
	p.fetchOpts.MaxRedirects = p.limits.MaxRedirects
	p.fetchOpts.MaxResponseBytes = p.limits.MaxResponseBytes
	if p.httpClient == nil {
		p.httpClient = NewSafeHTTPClient(p.fetchOpts)
	}
	return p, nil
}

// Limits returns a copy of the parser's effective safety bounds.
func (p *Parser) Limits() Limits {
	if p == nil {
		return DefaultLimits()
	}
	return p.limits
}

// FetchOptions returns a copy of the parser's effective HTTP fetch options.
func (p *Parser) FetchOptions() FetchOptions {
	if p == nil {
		return DefaultFetchOptions()
	}
	return p.fetchOpts
}

// WithLimits sets parser, HTML, and HTTP size/count/depth bounds.
func WithLimits(l Limits) Option {
	return func(p *Parser) {
		p.limits = l
		if l.MaxCheckedFeeds > 0 && !p.maxCheckedFeedsSet {
			p.maxCheckedFeeds = l.MaxCheckedFeeds
		}
	}
}

// WithTimeout sets the total HTTP request timeout (default 10s).
//
// PHP equivalent: SimplePie\SimplePie::set_timeout().
func WithTimeout(d time.Duration) Option {
	return func(p *Parser) {
		if d <= 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "timeout must be > 0"}
			return
		}
		p.fetchOpts.Timeout = d
	}
}

// WithConnectTimeout sets the TCP connect timeout (default 5s).
func WithConnectTimeout(d time.Duration) Option {
	return func(p *Parser) {
		if d <= 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "connect timeout must be > 0"}
			return
		}
		p.fetchOpts.ConnectTimeout = d
	}
}

// WithUserAgent sets the HTTP User-Agent header.
//
// PHP equivalent: SimplePie\SimplePie::set_useragent().
func WithUserAgent(ua string) Option {
	return func(p *Parser) {
		p.fetchOpts.UserAgent = ua
	}
}

// WithHTTPClient injects a custom [HTTPClient] implementation.
//
// PHP equivalent: SimplePie\SimplePie::set_http_client().
func WithHTTPClient(c HTTPClient) Option {
	return func(p *Parser) {
		p.httpClient = c
	}
}

// WithAllowPrivateNetworks opts in to fetching private, loopback, or link-local
// addresses (default: false). Use only for tests or explicitly trusted internal feeds.
func WithAllowPrivateNetworks(allow bool) Option {
	return func(p *Parser) {
		p.fetchOpts.AllowPrivateNetworks = allow
	}
}

// WithHostResolver sets a custom DNS resolver for SSRF validation and dialing.
func WithHostResolver(r HostResolver) Option {
	return func(p *Parser) {
		p.fetchOpts.Resolver = r
	}
}

// WithCache enables feed caching with the provided [Cache] backend.
//
// PHP equivalent: SimplePie\SimplePie::set_cache() and enable_cache(true).
func WithCache(c Cache) Option {
	return func(p *Parser) {
		p.cache = c
		p.cacheEnabled = c != nil
	}
}

// WithCacheDuration sets how long fetched feeds stay fresh in cache (default 1 hour).
//
// PHP equivalent: SimplePie\SimplePie::set_cache_duration().
func WithCacheDuration(d time.Duration) Option {
	return func(p *Parser) {
		if d < 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "cache duration must be >= 0"}
			return
		}
		p.cacheDuration = d
	}
}

// WithAutodiscoveryCacheDuration sets how long autodiscovered feed URLs are
// cached (default 7 days).
//
// PHP equivalent: SimplePie\SimplePie::set_autodiscovery_cache_duration().
func WithAutodiscoveryCacheDuration(d time.Duration) Option {
	return func(p *Parser) {
		if d < 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "autodiscovery cache duration must be >= 0"}
			return
		}
		p.autodiscoveryCacheDuration = d
	}
}

// WithCacheNameFilter sets a custom function to derive cache keys from URLs.
//
// PHP equivalent: SimplePie\SimplePie::set_cache_namefilter().
func WithCacheNameFilter(fn NameFilter) Option {
	return func(p *Parser) {
		if fn != nil {
			p.cacheNameFilter = fn
		}
	}
}

// WithForceCacheFallback serves stale cached data if a conditional refresh fails.
//
// PHP equivalent: SimplePie\SimplePie::force_cache_fallback().
func WithForceCacheFallback(enable bool) Option {
	return func(p *Parser) {
		p.forceCacheFallback = enable
	}
}

// WithAutodiscovery configures the HTML autodiscovery level bitmask (default LocatorAll).
//
// PHP equivalent: SimplePie\SimplePie::set_autodiscovery_level().
func WithAutodiscovery(level LocatorLevel) Option {
	return func(p *Parser) {
		p.autodiscovery = level
	}
}

// WithMaxCheckedFeeds caps candidate feed URLs probed during autodiscovery (default 10).
// Setting 0 disables candidate probing.
//
// PHP equivalent: SimplePie\SimplePie::set_max_checked_feeds().
func WithMaxCheckedFeeds(n int) Option {
	return func(p *Parser) {
		if n < 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "max checked feeds must be >= 0"}
			return
		}
		p.maxCheckedFeeds = n
		p.maxCheckedFeedsSet = true
	}
}

// WithForceFeed treats responses as feeds directly without MIME sniffing or autodiscovery.
//
// PHP equivalent: SimplePie\SimplePie::force_feed().
func WithForceFeed(force bool) Option {
	return func(p *Parser) {
		p.forceFeed = force
	}
}

// WithOrderByDate controls whether [Feed.Items] orders items newest-first (default true).
//
// PHP equivalent: SimplePie\SimplePie::enable_order_by_date().
func WithOrderByDate(enable bool) Option {
	return func(p *Parser) {
		p.orderByDate = enable
	}
}

// WithItemLimit sets the per-feed item limit when merging multifeeds (0 = unlimited).
//
// PHP equivalent: SimplePie\SimplePie::set_item_limit().
func WithItemLimit(limit int) Option {
	return func(p *Parser) {
		if limit < 0 {
			p.configErr = &Error{Kind: ErrInvalidConfig, Op: "option", Message: "item limit must be >= 0"}
			return
		}
		p.itemLimit = limit
	}
}

// WithInputEncoding forces an input character encoding tried before autodetection.
//
// PHP equivalent: SimplePie\SimplePie::set_input_encoding().
func WithInputEncoding(encoding string) Option {
	return func(p *Parser) {
		p.inputEncoding = encoding
	}
}

// WithOutputEncoding sets the output character encoding (default "UTF-8").
//
// PHP equivalent: SimplePie\SimplePie::set_output_encoding().
func WithOutputEncoding(encoding string) Option {
	return func(p *Parser) {
		p.sanitizer.OutputEncoding = encoding
	}
}

// WithSanitizer replaces the parser's HTML [*Sanitizer] with a copy of s.
func WithSanitizer(s *Sanitizer) Option {
	return func(p *Parser) {
		if s != nil {
			p.sanitizer = s.Clone()
		}
	}
}

// WithStripHTMLTags overrides the list of HTML tags stripped by the sanitiser.
//
// PHP equivalent: SimplePie\SimplePie::strip_htmltags().
func WithStripHTMLTags(tags []string) Option {
	return func(p *Parser) {
		p.sanitizer.StripHTMLTags = slices.Clone(tags)
	}
}

// WithStripAttributes overrides the list of HTML attributes stripped by the sanitiser.
//
// PHP equivalent: SimplePie\SimplePie::strip_attributes().
func WithStripAttributes(attrs []string) Option {
	return func(p *Parser) {
		p.sanitizer.StripAttributes = slices.Clone(attrs)
	}
}

// WithRenameAttributes sets HTML attributes renamed to `data-sanitized-<name>`.
//
// PHP equivalent: SimplePie\SimplePie::rename_attributes().
func WithRenameAttributes(attrs []string) Option {
	return func(p *Parser) {
		p.sanitizer.RenameAttributes = slices.Clone(attrs)
	}
}

// WithAddAttributes sets attributes added to specific HTML tags.
//
// PHP equivalent: SimplePie\SimplePie::add_attributes().
func WithAddAttributes(attrs map[string]map[string]string) Option {
	return func(p *Parser) {
		cp := make(map[string]map[string]string, len(attrs))
		for k, v := range attrs {
			m := make(map[string]string, len(v))
			for ak, av := range v {
				m[ak] = av
			}
			cp[k] = m
		}
		p.sanitizer.AddAttributes = cp
	}
}

// WithStripComments controls whether HTML comments are removed by the sanitiser.
//
// PHP equivalent: SimplePie\SimplePie::strip_comments().
func WithStripComments(strip bool) Option {
	return func(p *Parser) {
		p.sanitizer.StripComments = strip
	}
}

// WithEncodeInsteadOfStrip encodes stripped HTML tags as text instead of dropping them.
//
// PHP equivalent: SimplePie\SimplePie::encode_instead_of_strip().
func WithEncodeInsteadOfStrip(encode bool) Option {
	return func(p *Parser) {
		p.sanitizer.EncodeInsteadOfStrip = encode
	}
}

// WithRemoveDiv controls whether the outer `<div>` wrapper is removed from HTML/XHTML constructs.
//
// PHP equivalent: SimplePie\SimplePie::remove_div().
func WithRemoveDiv(remove bool) Option {
	return func(p *Parser) {
		p.sanitizer.RemoveDiv = remove
	}
}

// WithHTTPSDomains sets domain suffixes forced from http:// to https:// during sanitisation.
//
// PHP equivalent: SimplePie\SimplePie::set_https_domains().
func WithHTTPSDomains(domains []string) Option {
	return func(p *Parser) {
		p.sanitizer.HTTPSDomains = slices.Clone(domains)
	}
}

// WithDateParser sets a custom [*DateParser].
func WithDateParser(dp *DateParser) Option {
	return func(p *Parser) {
		if dp != nil {
			p.dateParser = dp
		}
	}
}

// WithClock overrides the clock used for cache expiration checks (useful in tests).
func WithClock(clock func() time.Time) Option {
	return func(p *Parser) {
		if clock != nil {
			p.clock = clock
		}
	}
}

// Parse parses raw RSS or Atom XML bytes using the default [Parser] configuration.
//
// PHP equivalent: SimplePie::set_raw_data() + SimplePie::init().
func Parse(data []byte, opts ...Option) (*Feed, error) {
	p, err := New(opts...)
	if err != nil {
		return nil, err
	}
	return p.ParseBytes(data, "")
}

// Fetch fetches and parses a remote RSS/Atom feed (performing HTML
// autodiscovery if needed) using the default [Parser] configuration.
//
// PHP equivalent: SimplePie::set_feed_url() + SimplePie::init().
func Fetch(ctx context.Context, feedURL string, opts ...Option) (*Feed, error) {
	p, err := New(opts...)
	if err != nil {
		return nil, err
	}
	return p.Fetch(ctx, feedURL)
}

// Discover fetches an HTML page and returns all autodiscovered feeds.
//
// PHP equivalent: SimplePie\Locator::find() + SimplePie::get_all_discovered_feeds().
func Discover(ctx context.Context, pageURL string, opts ...Option) ([]DiscoveredFeed, error) {
	p, err := New(opts...)
	if err != nil {
		return nil, err
	}
	return p.Discover(ctx, pageURL)
}

// ParseBytes parses raw RSS or Atom bytes with an optional base URL for
// resolving relative links.
func (p *Parser) ParseBytes(data []byte, baseURL string) (*Feed, error) {
	return p.parseResponse(data, baseURL, baseURL, 0, nil, "", nil)
}

// ParseString parses a raw RSS or Atom XML string.
func (p *Parser) ParseString(data string, baseURL string) (*Feed, error) {
	return p.ParseBytes([]byte(data), baseURL)
}

func (p *Parser) parseResponse(
	data []byte,
	feedURL string,
	permanentURL string,
	statusCode int,
	headers http.Header,
	sniffed string,
	discovered []DiscoveredFeed,
) (*Feed, error) {
	if len(data) == 0 {
		return nil, &Error{
			Kind:    ErrEmptyBody,
			Op:      "parse",
			URL:     feedURL,
			Message: "feed body is empty",
		}
	}
	if len(data) > p.limits.MaxDocumentBytes {
		return nil, &Error{
			Kind:    ErrLimitExceeded,
			Op:      "parse",
			URL:     feedURL,
			Message: fmt.Sprintf("feed document size %d exceeds maximum %d bytes", len(data), p.limits.MaxDocumentBytes),
		}
	}

	candidates := detectCandidateEncodings(data, p.inputEncoding, headers, sniffed)
	maxAttempts := p.limits.MaxEncodingAttempts
	if len(candidates) > maxAttempts {
		candidates = candidates[:maxAttempts]
	}

	var lastParseErr error
	var lastEncErr error
	for _, enc := range candidates {
		utf8Data, err := ChangeEncoding(data, enc, "UTF-8")
		if err != nil {
			lastEncErr = err
			continue
		}
		root, err := parseXML(utf8Data, p.limits)
		if err != nil {
			// Immediately propagate limit violations and forbidden DTD/entity errors.
			if errors.Is(err, ErrLimitExceeded) {
				return nil, err
			}
			var fpErr *Error
			if errors.As(err, &fpErr) && fpErr.Kind == ErrInvalidXML &&
				(fpErr.Message == "DOCTYPE internal entity declarations are forbidden" ||
					fpErr.Message == "XML entity declarations are forbidden") {
				return nil, err
			}
			lastParseErr = err
			continue
		}

		rawCopy := make([]byte, len(data))
		copy(rawCopy, data)
		feed := &Feed{
			root:          root,
			rawData:       rawCopy,
			feedURL:       RemoveURLCredentials(feedURL),
			permanentURL:  RemoveURLCredentials(permanentURL),
			statusCode:    statusCode,
			headers:       headers,
			discovered:    discovered,
			sanitizer:     p.sanitizer.Clone(),
			dateParser:    p.dateParser,
			orderByDate:   p.orderByDate,
			itemLimit:     p.itemLimit,
			maxItems:      p.limits.MaxItems,
			maxEnclosures: p.limits.MaxEnclosuresPerItem,
		}
		if feed.Type() == TypeNone {
			return nil, &Error{
				Kind:    ErrNotAFeed,
				Op:      "parse",
				URL:     feedURL,
				Message: "document is not a valid RSS or Atom feed",
			}
		}
		return feed, nil
	}

	if lastParseErr != nil {
		var fpErr *Error
		if errors.As(lastParseErr, &fpErr) {
			fpErr.URL = feedURL
			return nil, fpErr
		}
		return nil, &Error{Kind: ErrInvalidXML, Op: "parse", URL: feedURL, Message: lastParseErr.Error(), Err: lastParseErr}
	}
	if lastEncErr != nil {
		return nil, lastEncErr
	}
	return nil, &Error{Kind: ErrEncoding, Op: "parse", URL: feedURL, Message: "could not convert feed to UTF-8"}
}

// Fetch retrieves feedURL over HTTP/HTTPS (using cache and conditional GET when
// enabled, and running HTML autodiscovery unless [WithForceFeed] is set) and
// parses it into a [*Feed].
func (p *Parser) Fetch(ctx context.Context, feedURL string) (*Feed, error) {
	normalizedURL := FixProtocol(feedURL)
	if _, err := ValidateFetchURL(normalizedURL, p.fetchOpts.AllowPrivateNetworks); err != nil {
		return nil, err
	}
	return p.fetchWithDepth(ctx, normalizedURL, 0)
}

func (p *Parser) fetchWithDepth(ctx context.Context, targetURL string, autodiscoverRedirects int) (*Feed, error) {
	if autodiscoverRedirects > 2 {
		return nil, &Error{
			Kind:    ErrRedirectLimit,
			Op:      "fetch",
			URL:     targetURL,
			Message: "too many cached autodiscovery redirects",
		}
	}

	cacheKey := ""
	var cached *cachedFeedEntry
	if p.cacheEnabled && p.cache != nil {
		cacheKey = p.cacheNameFilter(targetURL)
		if raw, ok, err := p.cache.Get(ctx, cacheKey); err == nil && ok {
			if int64(len(raw)) > p.limits.MaxCacheEnvelopeBytes {
				_ = p.cache.Delete(ctx, cacheKey)
			} else {
				var entry cachedFeedEntry
				if jsonErr := json.Unmarshal(raw, &entry); jsonErr == nil && entry.Version == cacheEnvelopeVersion {
					// Always sanitize loaded cache envelopes (strip credentials & filter headers).
					entry.URL = RemoveURLCredentials(entry.URL)
					entry.FeedURL = RemoveURLCredentials(entry.FeedURL)
					entry.FinalURL = RemoveURLCredentials(entry.FinalURL)
					entry.PermanentURL = RemoveURLCredentials(entry.PermanentURL)
					entry.Headers = filterCacheHeaders(entry.Headers)

					// URL collision check (matching SimplePie::fetch_data).
					if entry.URL == targetURL {
						// Cached autodiscovery pointer: require positive autodiscovery TTL and future ExpiresAt.
						if entry.FeedURL != "" && entry.FeedURL != entry.URL {
							if p.autodiscoveryCacheDuration > 0 && entry.ExpiresAt > 0 && p.clock().Unix() < entry.ExpiresAt {
								if _, err := ValidateFetchURL(entry.FeedURL, p.fetchOpts.AllowPrivateNetworks); err == nil {
									return p.fetchWithDepth(ctx, entry.FeedURL, autodiscoverRedirects+1)
								}
							}
							_ = p.cache.Delete(ctx, cacheKey)
						} else if len(entry.RawBody) > 0 && len(entry.RawBody) <= p.limits.MaxDocumentBytes {
							cached = &entry
							if entry.ExpiresAt > 0 && p.clock().Unix() < entry.ExpiresAt {
								sniffed := SniffContentType(entry.Headers, entry.RawBody)
								parsedURL := entry.FinalURL
								if parsedURL == "" {
									parsedURL = entry.URL
								}
								return p.parseResponse(entry.RawBody, parsedURL, entry.PermanentURL, entry.StatusCode, entry.Headers, sniffed, nil)
							}
						}
					}
				}
			}
		}
	}

	// Build conditional request headers if we have a stale cached entry with ETag or Last-Modified.
	reqHeaders := http.Header{
		"Accept": {DefaultHTTPAcceptHeader},
	}
	isConditional := false
	if cached != nil && cached.Headers != nil {
		if lm := cached.Headers.Get("Last-Modified"); lm != "" {
			reqHeaders.Set("If-Modified-Since", lm)
			isConditional = true
		}
		if etag := cached.Headers.Get("ETag"); etag != "" {
			reqHeaders.Set("If-None-Match", etag)
			isConditional = true
		}
	}

	resp, err := p.httpClient.Get(ctx, HTTPRequest{
		URL:     targetURL,
		Headers: reqHeaders,
	})
	if err != nil {
		if cached != nil && p.forceCacheFallback {
			cached.ExpiresAt = p.clock().Add(p.cacheDuration).Unix()
			p.saveCacheEntry(ctx, cacheKey, cached, p.cacheDuration)
			sniffed := SniffContentType(cached.Headers, cached.RawBody)
			parsedURL := cached.FinalURL
			if parsedURL == "" {
				parsedURL = cached.URL
			}
			return p.parseResponse(cached.RawBody, parsedURL, cached.PermanentURL, cached.StatusCode, cached.Headers, sniffed, nil)
		}
		return nil, err
	}

	// 304 Not Modified: refresh TTL and parse cached body.
	if isConditional && resp.StatusCode == http.StatusNotModified && cached != nil {
		cached.ExpiresAt = p.clock().Add(p.cacheDuration).Unix()
		p.saveCacheEntry(ctx, cacheKey, cached, p.cacheDuration)
		sniffed := SniffContentType(cached.Headers, cached.RawBody)
		parsedURL := cached.FinalURL
		if parsedURL == "" {
			parsedURL = cached.URL
		}
		return p.parseResponse(cached.RawBody, parsedURL, cached.PermanentURL, http.StatusNotModified, cached.Headers, sniffed, nil)
	}

	if !isAcceptedHTTPStatus(resp.StatusCode) {
		if cached != nil && p.forceCacheFallback {
			sniffed := SniffContentType(cached.Headers, cached.RawBody)
			parsedURL := cached.FinalURL
			if parsedURL == "" {
				parsedURL = cached.URL
			}
			return p.parseResponse(cached.RawBody, parsedURL, cached.PermanentURL, resp.StatusCode, cached.Headers, sniffed, nil)
		}
		return nil, &Error{
			Kind:       ErrHTTPStatus,
			Op:         "fetch",
			URL:        targetURL,
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("unexpected HTTP status code %d", resp.StatusCode),
		}
	}

	var discovered []DiscoveredFeed
	if !p.forceFeed && !IsFeedResponse(resp, false) {
		loc := NewLocator(resp, p.httpClient, p.maxCheckedFeeds, p.limits)
		first, all := loc.Find(ctx, p.autodiscovery)
		if first == nil {
			return nil, &Error{
				Kind:       ErrAutodiscoveryFailed,
				Op:         "discover",
				URL:        targetURL,
				StatusCode: resp.StatusCode,
				Message:    fmt.Sprintf("a feed could not be found at %s (status %d, content-type %q)", RemoveURLCredentials(targetURL), resp.StatusCode, resp.Headers.Get("Content-Type")),
			}
		}
		for _, r := range all {
			discovered = append(discovered, DiscoveredFeed{
				URL:         r.FinalURL,
				ContentType: SniffContentType(r.Headers, r.Body),
				StatusCode:  r.StatusCode,
			})
		}
		// Cache the autodiscovery mapping on the original URL when TTL > 0.
		if p.cacheEnabled && p.cache != nil && cacheKey != "" && p.autodiscoveryCacheDuration > 0 {
			p.saveCacheEntry(ctx, cacheKey, &cachedFeedEntry{
				Version:   cacheEnvelopeVersion,
				URL:       RemoveURLCredentials(targetURL),
				FeedURL:   RemoveURLCredentials(first.FinalURL),
				ExpiresAt: p.clock().Add(p.autodiscoveryCacheDuration).Unix(),
			}, p.autodiscoveryCacheDuration)
		}
		resp = first
		if p.cacheEnabled && p.cache != nil {
			cacheKey = p.cacheNameFilter(resp.FinalURL)
		}
	}

	sniffed := SniffContentType(resp.Headers, resp.Body)
	feed, err := p.parseResponse(resp.Body, resp.FinalURL, resp.PermanentURL, resp.StatusCode, resp.Headers, sniffed, discovered)
	if err != nil {
		return nil, err
	}

	if p.cacheEnabled && p.cache != nil && p.cacheDuration > 0 {
		finalURL := RemoveURLCredentials(resp.FinalURL)
		if finalURL == "" {
			finalURL = RemoveURLCredentials(targetURL)
		}
		cleanTarget := RemoveURLCredentials(targetURL)
		cleanPerm := RemoveURLCredentials(resp.PermanentURL)
		safeHeaders := filterCacheHeaders(resp.Headers)
		finalKey := p.cacheNameFilter(finalURL)
		expiresAt := p.clock().Add(p.cacheDuration).Unix()
		p.saveCacheEntry(ctx, finalKey, &cachedFeedEntry{
			Version:      cacheEnvelopeVersion,
			URL:          finalURL,
			FinalURL:     finalURL,
			PermanentURL: cleanPerm,
			StatusCode:   resp.StatusCode,
			Headers:      safeHeaders,
			RawBody:      resp.Body,
			ExpiresAt:    expiresAt,
		}, p.cacheDuration)
		if len(discovered) == 0 && cacheKey != "" && cacheKey != finalKey {
			p.saveCacheEntry(ctx, cacheKey, &cachedFeedEntry{
				Version:      cacheEnvelopeVersion,
				URL:          cleanTarget,
				FinalURL:     finalURL,
				PermanentURL: cleanPerm,
				StatusCode:   resp.StatusCode,
				Headers:      safeHeaders,
				RawBody:      resp.Body,
				ExpiresAt:    expiresAt,
			}, p.cacheDuration)
		}
	}

	return feed, nil
}

// filterCacheHeaders retains only the response headers needed for feed parsing
// and conditional revalidation, avoiding persisting sensitive headers like Set-Cookie.
func filterCacheHeaders(h http.Header) http.Header {
	if len(h) == 0 {
		return nil
	}
	out := make(http.Header, 5)
	for _, k := range []string{"Content-Type", "Content-Language", "ETag", "Last-Modified", "Link"} {
		if vals := h.Values(k); len(vals) > 0 {
			cp := make([]string, len(vals))
			copy(cp, vals)
			out[http.CanonicalHeaderKey(k)] = cp
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func (p *Parser) saveCacheEntry(ctx context.Context, key string, entry *cachedFeedEntry, ttl time.Duration) {
	if p.cache == nil || key == "" || entry == nil || ttl <= 0 {
		return
	}
	// Always sanitize URLs and filter response headers at the persistence boundary
	// (covering initial writes, 304 refreshes, and stale fallback re-saves).
	clean := *entry
	clean.Version = cacheEnvelopeVersion
	clean.URL = RemoveURLCredentials(clean.URL)
	clean.FeedURL = RemoveURLCredentials(clean.FeedURL)
	clean.FinalURL = RemoveURLCredentials(clean.FinalURL)
	clean.PermanentURL = RemoveURLCredentials(clean.PermanentURL)
	clean.Headers = filterCacheHeaders(clean.Headers)

	if raw, err := json.Marshal(&clean); err == nil && int64(len(raw)) <= p.limits.MaxCacheEnvelopeBytes {
		// Store for 2x ttl so stale entries remain available for conditional GET / force_cache_fallback.
		storeTTL := ttl * 2
		_ = p.cache.Set(ctx, key, raw, storeTTL)
	}
}

// FetchAll fetches multiple feed URLs and returns a merged [*Feed] containing
// items from every feed that succeeded alongside per-URL errors for failures.
//
// PHP equivalent: SimplePie::set_feed_url(array) + SimplePie::init().
func (p *Parser) FetchAll(ctx context.Context, feedURLs []string) (*Feed, []error) {
	var feeds []*Feed
	var errs []error
	for _, u := range feedURLs {
		f, err := p.Fetch(ctx, u)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		feeds = append(feeds, f)
	}
	if len(feeds) == 0 {
		return nil, errs
	}
	return &Feed{
		multifeedFeeds: feeds,
		sanitizer:      p.sanitizer.Clone(),
		dateParser:     p.dateParser,
		orderByDate:    p.orderByDate,
		itemLimit:      p.itemLimit,
		maxItems:       p.limits.MaxItems,
	}, errs
}

// Discover fetches pageURL and runs HTML autodiscovery, returning all working
// feed candidates found.
func (p *Parser) Discover(ctx context.Context, pageURL string) ([]DiscoveredFeed, error) {
	normalizedURL := FixProtocol(pageURL)
	if _, err := ValidateFetchURL(normalizedURL, p.fetchOpts.AllowPrivateNetworks); err != nil {
		return nil, err
	}
	resp, err := p.httpClient.Get(ctx, HTTPRequest{
		URL:     normalizedURL,
		Headers: http.Header{"Accept": {DefaultHTTPAcceptHeader}},
	})
	if err != nil {
		return nil, err
	}
	if !isAcceptedHTTPStatus(resp.StatusCode) {
		return nil, &Error{
			Kind:       ErrHTTPStatus,
			Op:         "discover",
			URL:        normalizedURL,
			StatusCode: resp.StatusCode,
			Message:    fmt.Sprintf("unexpected HTTP status code %d", resp.StatusCode),
		}
	}
	loc := NewLocator(resp, p.httpClient, p.maxCheckedFeeds, p.limits)
	_, all := loc.Find(ctx, p.autodiscovery)
	if len(all) == 0 {
		return nil, &Error{
			Kind:    ErrAutodiscoveryFailed,
			Op:      "discover",
			URL:     normalizedURL,
			Message: "no feeds discovered at " + RemoveURLCredentials(normalizedURL),
		}
	}
	out := make([]DiscoveredFeed, 0, len(all))
	for _, r := range all {
		out = append(out, DiscoveredFeed{
			URL:         r.FinalURL,
			ContentType: SniffContentType(r.Headers, r.Body),
			StatusCode:  r.StatusCode,
		})
	}
	return out, nil
}
