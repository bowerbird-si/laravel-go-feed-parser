// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"errors"
	"fmt"
)

// Sentinel errors returned by [Feed], [Parser], [Fetcher], and [Sanitizer].
// Use [errors.Is] to match error categories and [errors.As] to inspect [*Error].
var (
	// ErrInvalidXML reports malformed XML or forbidden DTD/entity constructs.
	ErrInvalidXML = errors.New("feedparser: invalid XML")
	// ErrNotAFeed reports well-formed XML that is not a recognised RSS or Atom feed.
	ErrNotAFeed = errors.New("feedparser: not a valid RSS or Atom feed")
	// ErrEmptyBody reports an empty feed payload or HTTP response body.
	ErrEmptyBody = errors.New("feedparser: empty body")
	// ErrEncoding reports an unsupported or undecodable character encoding.
	ErrEncoding = errors.New("feedparser: unsupported or invalid encoding")
	// ErrLimitExceeded reports that an input exceeded a configured size, depth,
	// element, attribute, item, or redirect limit.
	ErrLimitExceeded = errors.New("feedparser: limit exceeded")
	// ErrBlockedURL reports a URL rejected by scheme or private/link-local IP policy.
	ErrBlockedURL = errors.New("feedparser: blocked URL")
	// ErrRedirectLimit reports too many HTTP redirects while fetching a feed.
	ErrRedirectLimit = errors.New("feedparser: redirect limit exceeded")
	// ErrHTTPStatus reports an unexpected HTTP status code from a remote server.
	ErrHTTPStatus = errors.New("feedparser: unexpected HTTP status")
	// ErrFetchFailed reports a network, DNS, or HTTP transport failure.
	ErrFetchFailed = errors.New("feedparser: fetch failed")
	// ErrAutodiscoveryFailed reports that no feed could be discovered from an HTML page.
	ErrAutodiscoveryFailed = errors.New("feedparser: autodiscovery found no feed")
	// ErrInvalidConfig reports invalid parser, fetcher, or cache configuration.
	ErrInvalidConfig = errors.New("feedparser: invalid configuration")
)

// Error is a structured error returned by operations in this package.
// Its [Error.Kind] matches one of the package sentinel errors via [errors.Is].
//
// PHP equivalent: SimplePie\Exception and SimplePie\SimplePie::error().
type Error struct {
	// Kind is the sentinel error categorising this failure.
	Kind error
	// Op is the short operation name (for example "parse", "fetch", "discover").
	Op string
	// URL is the sanitised URL associated with the failure, if any.
	URL string
	// Line is the 1-based XML line number for syntax errors, when known.
	Line int
	// Column is the 1-based XML column number for syntax errors, when known.
	Column int
	// StatusCode is the HTTP status code for HTTP errors, when known.
	StatusCode int
	// Message describes the failure in plain text.
	Message string
	// Err is the underlying cause, if any.
	Err error
}

// Error formats the structured error for logging and diagnostics.
func (e *Error) Error() string {
	if e == nil {
		return "<nil>"
	}
	msg := e.Message
	if msg == "" && e.Err != nil {
		msg = e.Err.Error()
	}
	if msg == "" && e.Kind != nil {
		msg = e.Kind.Error()
	}
	if e.Op != "" {
		if e.URL != "" {
			return fmt.Sprintf("feedparser: %s %s: %s", e.Op, RemoveURLCredentials(e.URL), msg)
		}
		return fmt.Sprintf("feedparser: %s: %s", e.Op, msg)
	}
	if e.URL != "" {
		return fmt.Sprintf("feedparser: %s: %s", RemoveURLCredentials(e.URL), msg)
	}
	return fmt.Sprintf("feedparser: %s", msg)
}

// Unwrap returns the underlying cause so [errors.Is] and [errors.As] work.
func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Is reports whether target matches e.Kind.
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}
	return e.Kind == target
}
