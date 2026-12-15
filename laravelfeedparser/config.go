package laravelfeedparser

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

const (
	// DefaultCachePrefix prefixes cache keys written to Laravel's cache store.
	DefaultCachePrefix = "feedparser:"

	// MaxConfigTimeout bounds FEED_PARSER_TIMEOUT, FEED_PARSER_CONNECT_TIMEOUT,
	// and FEED_PARSER_TLS_HANDSHAKE_TIMEOUT.
	MaxConfigTimeout = 10 * time.Minute
)

// Config holds Laravel for Go feed-parser settings. [New] loads FEED_PARSER_*
// environment variables first, then applies any configure callbacks in order.
type Config struct {
	// Timeout is the total wall-clock and idle timeout for each HTTP fetch
	// (FEED_PARSER_TIMEOUT, default 10s).
	Timeout time.Duration

	// ConnectTimeout is the TCP dial timeout (FEED_PARSER_CONNECT_TIMEOUT,
	// default 5s).
	ConnectTimeout time.Duration

	// TLSHandshakeTimeout bounds the TLS handshake
	// (FEED_PARSER_TLS_HANDSHAKE_TIMEOUT, default 5s).
	TLSHandshakeTimeout time.Duration

	// MaxRedirects caps HTTP redirects followed per fetch
	// (FEED_PARSER_MAX_REDIRECTS, default 5).
	MaxRedirects int

	// UserAgent sets the outgoing HTTP User-Agent header
	// (FEED_PARSER_USER_AGENT, default feedparser.DefaultFetchOptions().UserAgent).
	UserAgent string

	// AllowPrivateNetworks allows fetching loopback, private, and link-local
	// hosts (FEED_PARSER_ALLOW_PRIVATE_NETWORKS, default false). Leave false
	// in production unless fetching explicitly trusted internal feeds.
	AllowPrivateNetworks bool

	// CacheEnabled toggles Laravel cache integration for feeds and
	// autodiscovered feed URLs (FEED_PARSER_CACHE_ENABLED, default true).
	CacheEnabled bool

	// CacheStore names the Laravel cache store to use via cache.Use(name).
	// Empty uses the application's default cache store (FEED_PARSER_CACHE_STORE).
	CacheStore string

	// CachePrefix prefixes cache keys in the Laravel cache store
	// (FEED_PARSER_CACHE_PREFIX, default "feedparser:").
	CachePrefix string

	// CacheDuration sets how long fetched feeds stay fresh in cache
	// (FEED_PARSER_CACHE_DURATION, default 1h).
	CacheDuration time.Duration

	// AutodiscoveryCacheDuration sets how long autodiscovered feed URLs stay
	// cached (FEED_PARSER_AUTODISCOVERY_CACHE_DURATION, default 168h / 7 days).
	AutodiscoveryCacheDuration time.Duration

	// ForceCacheFallback serves stale cached feeds when a conditional refresh
	// fails (FEED_PARSER_FORCE_CACHE_FALLBACK, default false).
	ForceCacheFallback bool

	// Autodiscovery configures the HTML autodiscovery level bitmask
	// (FEED_PARSER_AUTODISCOVERY, default feedparser.LocatorAll).
	Autodiscovery feedparser.LocatorLevel

	// MaxCheckedFeeds caps candidate URLs probed during HTML autodiscovery
	// (FEED_PARSER_MAX_CHECKED_FEEDS, default 10).
	MaxCheckedFeeds int

	// ForceFeed treats responses as feeds directly without MIME sniffing or
	// autodiscovery (FEED_PARSER_FORCE_FEED, default false).
	ForceFeed bool

	// OrderByDate controls whether Feed.Items sorts items newest-first
	// (FEED_PARSER_ORDER_BY_DATE, default true).
	OrderByDate bool

	// ItemLimit caps items taken per feed when merging multifeeds; 0 is
	// unlimited (FEED_PARSER_ITEM_LIMIT, default 0).
	ItemLimit int

	// InputEncoding optionally forces an input character encoding tried before
	// XML/HTTP autodetection (FEED_PARSER_INPUT_ENCODING, default "").
	InputEncoding string

	// OutputEncoding sets the sanitiser's output character encoding
	// (FEED_PARSER_OUTPUT_ENCODING, default "UTF-8").
	OutputEncoding string

	// Limits overrides XML/HTML/HTTP safety bounds. Zero fields fall back to
	// [feedparser.DefaultLimits].
	Limits feedparser.Limits

	// HostResolver overrides DNS resolution used by the SSRF-safe transport.
	HostResolver feedparser.HostResolver

	// HTTPClient overrides the default Laravel HTTP client adapter.
	HTTPClient feedparser.HTTPClient

	// Cache overrides the default Laravel cache adapter when CacheEnabled is true.
	Cache feedparser.Cache

	// Clock overrides time.Now for cache expiration checks (useful in tests).
	Clock func() time.Time

	// ParserOptions appends extra core [feedparser.Option] values (for example
	// custom sanitiser rules or date parser callbacks).
	ParserOptions []feedparser.Option
}

// DefaultConfig returns secure defaults matching the core [feedparser] package
// with Laravel cache integration enabled on the application's default store.
func DefaultConfig() Config {
	limits := feedparser.DefaultLimits()
	fetchOpts := feedparser.DefaultFetchOptions()
	return Config{
		Timeout:                    fetchOpts.Timeout,
		ConnectTimeout:             fetchOpts.ConnectTimeout,
		TLSHandshakeTimeout:        fetchOpts.TLSHandshakeTimeout,
		MaxRedirects:               limits.MaxRedirects,
		UserAgent:                  fetchOpts.UserAgent,
		AllowPrivateNetworks:       false,
		CacheEnabled:               true,
		CacheStore:                 "",
		CachePrefix:                DefaultCachePrefix,
		CacheDuration:              time.Hour,
		AutodiscoveryCacheDuration: 7 * 24 * time.Hour,
		ForceCacheFallback:         false,
		Autodiscovery:              feedparser.LocatorAll,
		MaxCheckedFeeds:            limits.MaxCheckedFeeds,
		ForceFeed:                  false,
		OrderByDate:                true,
		ItemLimit:                  0,
		InputEncoding:              "",
		OutputEncoding:             "UTF-8",
		Limits:                     limits,
	}
}

// Validate checks every field in c and fails closed on invalid or dangerous
// configuration values.
func (c Config) Validate() error {
	if c.Timeout <= 0 || c.Timeout > MaxConfigTimeout {
		return invalidConfig("timeout must be > 0 and <= %s", MaxConfigTimeout)
	}
	if c.ConnectTimeout <= 0 || c.ConnectTimeout > MaxConfigTimeout {
		return invalidConfig("connect_timeout must be > 0 and <= %s", MaxConfigTimeout)
	}
	if c.TLSHandshakeTimeout <= 0 || c.TLSHandshakeTimeout > MaxConfigTimeout {
		return invalidConfig("tls_handshake_timeout must be > 0 and <= %s", MaxConfigTimeout)
	}
	if c.MaxRedirects < 0 || c.MaxRedirects > 20 {
		return invalidConfig("max_redirects must be between 0 and 20")
	}
	if strings.ContainsAny(c.UserAgent, "\r\n") {
		return invalidConfig("user_agent must not contain CR or LF characters")
	}
	if strings.ContainsAny(c.CacheStore, "\r\n") {
		return invalidConfig("cache_store must not contain CR or LF characters")
	}
	if strings.ContainsAny(c.CachePrefix, "\r\n") {
		return invalidConfig("cache_prefix must not contain CR or LF characters")
	}
	if c.CacheDuration < 0 {
		return invalidConfig("cache_duration must be >= 0")
	}
	if c.AutodiscoveryCacheDuration < 0 {
		return invalidConfig("autodiscovery_cache_duration must be >= 0")
	}
	if c.Autodiscovery > feedparser.LocatorAll {
		return invalidConfig("autodiscovery level %d is out of range", c.Autodiscovery)
	}
	if c.MaxCheckedFeeds < 0 {
		return invalidConfig("max_checked_feeds must be >= 0")
	}
	if c.ItemLimit < 0 {
		return invalidConfig("item_limit must be >= 0")
	}
	if c.Limits.MaxResponseBytes < 0 || c.Limits.MaxDocumentBytes < 0 || c.Limits.MaxItems < 0 ||
		c.Limits.MaxNestingDepth < 0 || c.Limits.MaxAttributesPerElement < 0 || c.Limits.MaxTotalElements < 0 {
		return invalidConfig("limits values must not be negative")
	}
	return nil
}

// String formats non-sensitive configuration fields for diagnostics.
func (c Config) String() string {
	return fmt.Sprintf(
		"laravelfeedparser.Config{Timeout:%s, ConnectTimeout:%s, MaxRedirects:%d, AllowPrivateNetworks:%t, CacheEnabled:%t, CacheStore:%q, CacheDuration:%s, Autodiscovery:%d, ForceFeed:%t, OrderByDate:%t}",
		c.Timeout, c.ConnectTimeout, c.MaxRedirects, c.AllowPrivateNetworks,
		c.CacheEnabled, c.CacheStore, c.CacheDuration, c.Autodiscovery,
		c.ForceFeed, c.OrderByDate,
	)
}

// GoString formats non-sensitive configuration fields.
func (c Config) GoString() string { return c.String() }

// LogValue formats non-sensitive configuration fields for log/slog.
func (c Config) LogValue() slog.Value { return slog.StringValue(c.String()) }

// readFrom loads FEED_PARSER_* variables from env, recording parse errors on
// env so application startup fails closed on malformed environment values.
func (c *Config) readFrom(env *config.Env) {
	if env == nil {
		return
	}
	c.Timeout = env.Value("FEED_PARSER_TIMEOUT", c.Timeout, parseEnvTimeout)
	c.ConnectTimeout = env.Value("FEED_PARSER_CONNECT_TIMEOUT", c.ConnectTimeout, parseEnvTimeout)
	c.TLSHandshakeTimeout = env.Value("FEED_PARSER_TLS_HANDSHAKE_TIMEOUT", c.TLSHandshakeTimeout, parseEnvTimeout)
	c.MaxRedirects = env.Int("FEED_PARSER_MAX_REDIRECTS", c.MaxRedirects)
	if ua, ok := env.Lookup("FEED_PARSER_USER_AGENT"); ok {
		c.UserAgent = ua
	}
	c.AllowPrivateNetworks = env.Value("FEED_PARSER_ALLOW_PRIVATE_NETWORKS", c.AllowPrivateNetworks, parseEnvBool)
	c.CacheEnabled = env.Value("FEED_PARSER_CACHE_ENABLED", c.CacheEnabled, parseEnvBool)
	c.CacheStore = env.String("FEED_PARSER_CACHE_STORE", c.CacheStore)
	if prefix, ok := env.Lookup("FEED_PARSER_CACHE_PREFIX"); ok {
		c.CachePrefix = prefix
	}
	c.CacheDuration = env.Value("FEED_PARSER_CACHE_DURATION", c.CacheDuration, parseEnvNonNegDuration)
	c.AutodiscoveryCacheDuration = env.Value("FEED_PARSER_AUTODISCOVERY_CACHE_DURATION", c.AutodiscoveryCacheDuration, parseEnvNonNegDuration)
	c.ForceCacheFallback = env.Value("FEED_PARSER_FORCE_CACHE_FALLBACK", c.ForceCacheFallback, parseEnvBool)
	c.Autodiscovery = env.Value("FEED_PARSER_AUTODISCOVERY", c.Autodiscovery, parseEnvLocatorLevel)
	c.MaxCheckedFeeds = env.Int("FEED_PARSER_MAX_CHECKED_FEEDS", c.MaxCheckedFeeds)
	c.ForceFeed = env.Value("FEED_PARSER_FORCE_FEED", c.ForceFeed, parseEnvBool)
	c.OrderByDate = env.Value("FEED_PARSER_ORDER_BY_DATE", c.OrderByDate, parseEnvBool)
	c.ItemLimit = env.Int("FEED_PARSER_ITEM_LIMIT", c.ItemLimit)
	c.InputEncoding = env.String("FEED_PARSER_INPUT_ENCODING", c.InputEncoding)
	if outEnc, ok := env.Lookup("FEED_PARSER_OUTPUT_ENCODING"); ok && strings.TrimSpace(outEnc) != "" {
		c.OutputEncoding = strings.TrimSpace(outEnc)
	}
	c.Limits.MaxResponseBytes = env.Value("FEED_PARSER_MAX_RESPONSE_BYTES", c.Limits.MaxResponseBytes, parsePositiveInt64)
	c.Limits.MaxDocumentBytes = env.Value("FEED_PARSER_MAX_DOCUMENT_BYTES", c.Limits.MaxDocumentBytes, parsePositiveInt)
	c.Limits.MaxItems = env.Value("FEED_PARSER_MAX_ITEMS", c.Limits.MaxItems, parsePositiveInt)
}

func invalidConfig(format string, args ...any) error {
	return &feedparser.Error{
		Kind:    feedparser.ErrInvalidConfig,
		Op:      "config",
		Message: fmt.Sprintf(format, args...),
	}
}

func parseEnvBool(raw string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true, nil
	case "0", "false", "no", "off":
		return false, nil
	default:
		return false, errors.New("isn't a boolean ('true'/'false'/'1'/'0'/'on'/'off'/'yes'/'no')")
	}
}

func parseEnvTimeout(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, errors.New("isn't a positive number of seconds or Go duration")
	}
	if isAllASCIIDigits(trimmed) {
		const maxSecs = int64(MaxConfigTimeout / time.Second)
		secs, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || secs <= 0 || secs > maxSecs {
			return 0, fmt.Errorf("isn't a positive timeout up to %s", MaxConfigTimeout)
		}
		return time.Duration(secs) * time.Second, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d <= 0 || d > MaxConfigTimeout {
		return 0, fmt.Errorf("isn't a positive timeout up to %s", MaxConfigTimeout)
	}
	return d, nil
}

func parseEnvNonNegDuration(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, errors.New("isn't a non-negative number of seconds or Go duration")
	}
	if isAllASCIIDigits(trimmed) {
		secs, err := strconv.ParseInt(trimmed, 10, 64)
		if err != nil || secs < 0 {
			return 0, errors.New("isn't a non-negative number of seconds")
		}
		return time.Duration(secs) * time.Second, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d < 0 {
		return 0, errors.New("isn't a non-negative Go duration")
	}
	return d, nil
}

func parseEnvLocatorLevel(raw string) (feedparser.LocatorLevel, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "none", "off":
		return feedparser.LocatorNone, nil
	case "autodiscovery", "links":
		return feedparser.LocatorAutodiscovery, nil
	case "all":
		return feedparser.LocatorAll, nil
	}
	n, err := strconv.ParseUint(strings.TrimSpace(raw), 10, 32)
	if err != nil || feedparser.LocatorLevel(n) > feedparser.LocatorAll {
		return 0, errors.New("isn't 'none', 'autodiscovery', 'all', or a valid bitmask")
	}
	return feedparser.LocatorLevel(n), nil
}

func parsePositiveInt64(raw string) (int64, error) {
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || v <= 0 {
		return 0, errors.New("isn't a positive integer")
	}
	return v, nil
}

func parsePositiveInt(raw string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || v <= 0 {
		return 0, errors.New("isn't a positive integer")
	}
	return v, nil
}

func isAllASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
