package laravelfeedparser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"go.laravel.com/httpclient"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

// laravelHTTPClient adapts Laravel for Go's [httpclient] to [feedparser.HTTPClient]
// while enforcing SSRF protection (via [feedparser.NewSafeTransport]), redirect
// re-validation and hop limits, cross-origin credential scrubbing, timeouts, and
// bounded compressed/uncompressed response reading.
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
	recorded301 := false

	checkRedirect := func(nextReq *http.Request, via []*http.Request) error {
		if len(via) > c.opts.MaxRedirects {
			return &feedparser.Error{
				Kind:    feedparser.ErrRedirectLimit,
				Op:      "fetch",
				URL:     req.URL,
				Message: fmt.Sprintf("stopped after %d redirects", c.opts.MaxRedirects),
			}
		}
		if _, err := feedparser.ValidateFetchURL(nextReq.URL.String(), c.opts.AllowPrivateNetworks); err != nil {
			return err
		}
		prev := via[len(via)-1]
		if !recorded301 && nextReq.Response != nil && nextReq.Response.StatusCode == http.StatusMovedPermanently {
			permanentURL = nextReq.URL.String()
			recorded301 = true
		}
		if !sameOrigin(prev.URL, nextReq.URL) {
			nextReq.Header.Del("Authorization")
			nextReq.Header.Del("Proxy-Authorization")
			nextReq.Header.Del("Cookie")
		}
		return nil
	}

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
