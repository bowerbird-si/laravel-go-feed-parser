package laravelfeedparser

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"go.laravel.com/httpclient"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

// laravelHTTPClient adapts Laravel for Go's [httpclient] to [feedparser.HTTPClient]
// while enforcing SSRF protection (via [feedparser.NewSafeTransport]), shared
// redirect validation and cross-origin credential scrubbing (via
// [feedparser.NewSafeCheckRedirect]), timeouts, and bounded
// compressed/uncompressed response reading.
type laravelHTTPClient struct {
	opts      feedparser.FetchOptions
	transport http.RoundTripper
}

func newLaravelHTTPClient(opts feedparser.FetchOptions) *laravelHTTPClient {
	return &laravelHTTPClient{
		opts:      opts,
		transport: feedparser.NewSafeTransport(opts),
	}
}

// Get executes an HTTP GET request through the application's Laravel HTTP
// client in ctx, retaining full SSRF, redirect, timeout, and size protections.
// Fakes installed via go.laravel.com/httpclienttest automatically intercept
// requests sent through the configured transport.
func (c *laravelHTTPClient) Get(ctx context.Context, req feedparser.HTTPRequest) (*feedparser.HTTPResponse, error) {
	if _, err := feedparser.ValidateFetchURL(req.URL, c.opts.AllowPrivateNetworks); err != nil {
		return nil, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, c.opts.Timeout)
	defer cancel()

	permanentURL := req.URL
	// Real dials validate post-DNS IPs and pin them inside NewSafeTransport.DialContext
	// on every hop; checkDNS is false here so httpclienttest.Fake works without real DNS
	// while URL/scheme/localhost/IP-literal/zoned-IPv6/userinfo/credential-scrubbing checks
	// run on every redirect hop.
	checkRedirect := feedparser.NewSafeCheckRedirect(c.opts, req.URL, &permanentURL, false)

	// Note: do NOT call .ConnectTimeout(...) after .Transport(c.transport),
	// because httpclient.Client.ConnectTimeout resets transport to the default
	// pool. ConnectTimeout is already enforced by NewSafeTransport's dialer.
	client := httpclient.Transport(c.transport).
		Timeout(c.opts.Timeout).
		TotalTimeout(c.opts.Timeout).
		CheckRedirect(checkRedirect).
		UserAgent(c.opts.UserAgent).
		Header("Accept", feedparser.DefaultHTTPAcceptHeader).
		Header("Accept-Encoding", "gzip, deflate")

	for k, vals := range req.Headers {
		if len(vals) == 0 {
			continue
		}
		client = client.Header(k, strings.Join(vals, ", "))
	}

	resp, err := client.Stream(reqCtx, http.MethodGet, req.URL)
	if err != nil {
		var fpErr *feedparser.Error
		if errors.As(err, &fpErr) {
			return nil, fpErr
		}
		return nil, &feedparser.Error{
			Kind:    feedparser.ErrFetchFailed,
			Op:      "fetch",
			URL:     req.URL,
			Message: err.Error(),
			Err:     err,
		}
	}
	defer resp.Body.Close()

	body, err := feedparser.ReadBoundedHTTPBody(resp.Body, resp.Header.Get("Content-Encoding"), c.opts.MaxResponseBytes)
	if err != nil {
		return nil, err
	}

	finalURL := req.URL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	return &feedparser.HTTPResponse{
		StatusCode:   resp.StatusCode,
		Headers:      resp.Header.Clone(),
		Body:         body,
		FinalURL:     finalURL,
		PermanentURL: permanentURL,
	}, nil
}
