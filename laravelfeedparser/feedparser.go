package laravelfeedparser

import (
	"context"
	"errors"
	"fmt"
	"slices"

	laravel "go.laravel.com"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

// Package installs feed parsing into a Laravel for Go application. Its zero
// value installs [DefaultConfig]. Register builds fresh immutable state per
// application, so one Package value can be shared across parallel tests.
type Package struct {
	configure []func(cfg *Config)
}

// New returns a [*Package]. Each configure callback runs after FEED_PARSER_*
// environment variables have been loaded:
//
//	laravel.Options{
//		Packages: []laravel.Package{
//			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
//				cfg.CacheDuration = 30 * time.Minute
//			}),
//		},
//	}
func New(configure ...func(cfg *Config)) *Package {
	return &Package{configure: slices.Clone(configure)}
}

// Register validates configuration and installs the feed parser service into
// app. Returns an error on malformed FEED_PARSER_* environment variables or
// invalid configuration, stopping startup fail-closed.
func (p *Package) Register(app *laravel.Registrar) error {
	if p == nil {
		return errors.New("laravelfeedparser: package is nil; construct it with New")
	}

	cfg := DefaultConfig()
	cfg.readFrom(app.Env())
	if err := app.Env().Err(); err != nil {
		return fmt.Errorf("laravelfeedparser: %w", err)
	}
	for _, change := range p.configure {
		if change != nil {
			change(&cfg)
		}
	}

	svc, err := newService(cfg)
	if err != nil {
		return fmt.Errorf("laravelfeedparser: %w", err)
	}

	app.Services(svc)
	return nil
}

// service holds immutable per-application feed parser state.
type service struct {
	config Config
	parser *feedparser.Parser
}

func newService(cfg Config) (*service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	limits := cfg.Limits
	if limits.MaxRedirects == 0 && cfg.MaxRedirects > 0 {
		limits.MaxRedirects = cfg.MaxRedirects
	}
	if limits.MaxCheckedFeeds == 0 && cfg.MaxCheckedFeeds > 0 {
		limits.MaxCheckedFeeds = cfg.MaxCheckedFeeds
	}

	fetchOpts := feedparser.FetchOptions{
		Timeout:              cfg.Timeout,
		ConnectTimeout:       cfg.ConnectTimeout,
		TLSHandshakeTimeout:  cfg.TLSHandshakeTimeout,
		MaxRedirects:         cfg.MaxRedirects,
		MaxResponseBytes:     limits.MaxResponseBytes,
		UserAgent:            cfg.UserAgent,
		AllowPrivateNetworks: cfg.AllowPrivateNetworks,
		Resolver:             cfg.HostResolver,
	}

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = newLaravelHTTPClient(fetchOpts)
	}

	opts := []feedparser.Option{
		feedparser.WithLimits(limits),
		feedparser.WithTimeout(cfg.Timeout),
		feedparser.WithConnectTimeout(cfg.ConnectTimeout),
		feedparser.WithUserAgent(cfg.UserAgent),
		feedparser.WithAllowPrivateNetworks(cfg.AllowPrivateNetworks),
		feedparser.WithHTTPClient(httpClient),
		feedparser.WithCacheDuration(cfg.CacheDuration),
		feedparser.WithAutodiscoveryCacheDuration(cfg.AutodiscoveryCacheDuration),
		feedparser.WithForceCacheFallback(cfg.ForceCacheFallback),
		feedparser.WithAutodiscovery(cfg.Autodiscovery),
		feedparser.WithMaxCheckedFeeds(cfg.MaxCheckedFeeds),
		feedparser.WithForceFeed(cfg.ForceFeed),
		feedparser.WithOrderByDate(cfg.OrderByDate),
		feedparser.WithItemLimit(cfg.ItemLimit),
		feedparser.WithInputEncoding(cfg.InputEncoding),
		feedparser.WithOutputEncoding(cfg.OutputEncoding),
	}
	if cfg.HostResolver != nil {
		opts = append(opts, feedparser.WithHostResolver(cfg.HostResolver))
	}
	if cfg.CacheEnabled {
		c := cfg.Cache
		if c == nil {
			c = newLaravelCache(cfg.CacheStore, cfg.CachePrefix)
		}
		opts = append(opts, feedparser.WithCache(c))
	}
	if cfg.Clock != nil {
		opts = append(opts, feedparser.WithClock(cfg.Clock))
	}
	opts = append(opts, cfg.ParserOptions...)

	parser, err := feedparser.New(opts...)
	if err != nil {
		return nil, err
	}

	return &service{
		config: cfg,
		parser: parser,
	}, nil
}

func serviceFrom(ctx context.Context) *service {
	return laravel.ServicesOf[*service](ctx)
}

// From returns the application's registered [*feedparser.Parser].
// Panics if ctx carries no application that registered [Package].
func From(ctx context.Context) *feedparser.Parser {
	return serviceFrom(ctx).parser
}

// ConfigFrom returns a copy of the application's validated [Config].
func ConfigFrom(ctx context.Context) Config {
	return serviceFrom(ctx).config
}

// Parse parses raw RSS or Atom XML bytes using the application's parser.
func Parse(ctx context.Context, data []byte, baseURL ...string) (*feedparser.Feed, error) {
	base := ""
	if len(baseURL) > 0 {
		base = baseURL[0]
	}
	return From(ctx).ParseBytes(data, base)
}

// Fetch retrieves feedURL through the application's SSRF-safe Laravel HTTP
// client (with Laravel caching and HTML autodiscovery according to config) and
// parses it into a [*feedparser.Feed].
func Fetch(ctx context.Context, feedURL string) (*feedparser.Feed, error) {
	return From(ctx).Fetch(ctx, feedURL)
}

// FetchAll fetches multiple feed URLs and merges their items using the
// application's parser.
func FetchAll(ctx context.Context, feedURLs []string) (*feedparser.Feed, []error) {
	return From(ctx).FetchAll(ctx, feedURLs)
}

// Discover performs HTML feed autodiscovery on pageURL through the
// application's SSRF-safe Laravel HTTP client.
func Discover(ctx context.Context, pageURL string) ([]feedparser.DiscoveredFeed, error) {
	return From(ctx).Discover(ctx, pageURL)
}
