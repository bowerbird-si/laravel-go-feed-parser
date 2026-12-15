// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"bytes"
	"context"
	"net/http"
	"regexp"
	"strings"

	"golang.org/x/net/html"
)

// CandidateLink holds a feed URL discovered statically from an HTML document.
type CandidateLink struct {
	URL   string
	Title string
	Type  string
	Rel   string
	Tag   string
}

// Locator performs HTML feed autodiscovery matching SimplePie\Locator.
//
// PHP equivalent: SimplePie\Locator.
type Locator struct {
	HTTPBase        string
	Base            string
	MaxCheckedFeeds int
	CheckedFeeds    int
	Limits          Limits

	doc           *html.Node
	baseSeen      bool
	bodyCollected bool
	local         []string
	elsewhere     []string
	client        HTTPClient
	resp          *HTTPResponse
}

// NewLocator creates a [*Locator] for an HTML response. A negative
// maxCheckedFeeds falls back to limits.MaxCheckedFeeds; 0 explicitly probes no
// candidate feeds.
func NewLocator(resp *HTTPResponse, client HTTPClient, maxCheckedFeeds int, limits Limits) *Locator {
	limits = limits.withDefaults()
	if maxCheckedFeeds < 0 {
		maxCheckedFeeds = limits.MaxCheckedFeeds
	}
	loc := &Locator{
		HTTPBase:        resp.FinalURL,
		Base:            resp.FinalURL,
		MaxCheckedFeeds: maxCheckedFeeds,
		Limits:          limits,
		client:          client,
		resp:            resp,
	}
	if len(resp.Body) > 0 {
		body := resp.Body
		if len(body) > limits.MaxHTMLInputBytes {
			body = body[:limits.MaxHTMLInputBytes]
		}
		if preflightHTMLBudget(body, limits) {
			if doc, err := html.Parse(bytes.NewReader(body)); err == nil {
				loc.doc = doc
			}
		}
	}
	return loc
}

// DiscoverLinksFromHTML extracts autodiscovery feed links (`<link>`, `<a>`,
// `<area>` with `rel="feed"` or `rel="alternate"` and a feed MIME type) from
// HTML without making network requests.
//
// PHP equivalent: the link-extraction phase of SimplePie\Locator::autodiscovery().
func DiscoverLinksFromHTML(htmlBody []byte, pageURL string, limits Limits) []CandidateLink {
	limits = limits.withDefaults()
	if len(htmlBody) == 0 {
		return nil
	}
	if len(htmlBody) > limits.MaxHTMLInputBytes {
		htmlBody = htmlBody[:limits.MaxHTMLInputBytes]
	}
	if !preflightHTMLBudget(htmlBody, limits) {
		return nil
	}
	doc, err := html.Parse(bytes.NewReader(htmlBody))
	if err != nil {
		return nil
	}
	return discoverLinksFromDoc(doc, pageURL, limits, limits.MaxDiscoveryCandidates)
}

func discoverLinksFromDoc(doc *html.Node, pageURL string, limits Limits, maxCandidates int) []CandidateLink {
	if doc == nil || maxCandidates <= 0 {
		return nil
	}
	if maxCandidates > limits.MaxDiscoveryCandidates {
		maxCandidates = limits.MaxDiscoveryCandidates
	}

	httpBase := pageURL
	base := pageURL
	basePos := 0
	var order int
	var links []CandidateLink
	seen := make(map[string]struct{})
	totalBytes := 0

	// First pass: find first <base href> and its document order position.
	var findBase func(n *html.Node, depth int, count *int)
	findBase = func(n *html.Node, depth int, count *int) {
		if n == nil || depth > limits.MaxHTMLDepth || *count > limits.MaxHTMLNodes {
			return
		}
		*count++
		order++
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "base") && basePos == 0 {
			if href, ok := htmlAttr(n, "href"); ok {
				if resolved, ok := AbsolutizeURL(strings.TrimSpace(href), httpBase); ok && len(resolved) <= limits.MaxURLLength {
					base = resolved
					basePos = order
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findBase(c, depth+1, count)
		}
	}
	nodeCount := 0
	findBase(doc, 0, &nodeCount)

	// Second pass: collect matching <link>, <a>, <area> in SimplePie tag order: link, then a, then area.
	for _, targetTag := range []string{"link", "a", "area"} {
		if len(links) >= maxCandidates || totalBytes >= limits.MaxDiscoveryBytes {
			break
		}
		pos := 0
		count := 0
		var walk func(n *html.Node, depth int)
		walk = func(n *html.Node, depth int) {
			if n == nil || depth > limits.MaxHTMLDepth || count > limits.MaxHTMLNodes ||
				len(links) >= maxCandidates || totalBytes >= limits.MaxDiscoveryBytes {
				return
			}
			count++
			pos++
			if n.Type == html.ElementNode && strings.EqualFold(n.Data, targetTag) {
				hrefRaw, hasHref := htmlAttr(n, "href")
				relRaw, hasRel := htmlAttr(n, "rel")
				if hasHref && hasRel {
					rels := uniqueStrings(SpaceSeparatedTokens(strings.ToLower(relRaw)))
					effectiveBase := httpBase
					if basePos > 0 && pos > basePos {
						effectiveBase = base
					}
					if resolved, ok := AbsolutizeURL(strings.TrimSpace(hrefRaw), effectiveBase); ok && len(resolved) <= limits.MaxURLLength {
						typeRaw, hasType := htmlAttr(n, "type")
						if isAutodiscoveryRel(rels, hasType, typeRaw) {
							if _, dup := seen[resolved]; !dup {
								if totalBytes+len(resolved) > limits.MaxDiscoveryBytes {
									return
								}
								seen[resolved] = struct{}{}
								totalBytes += len(resolved)
								title, _ := htmlAttr(n, "title")
								links = append(links, CandidateLink{
									URL:   resolved,
									Title: strings.TrimSpace(title),
									Type:  strings.ToLower(ParseMIME(typeRaw)),
									Rel:   strings.TrimSpace(relRaw),
									Tag:   targetTag,
								})
							}
						}
					}
				}
			}
			for c := n.FirstChild; c != nil; c = c.NextSibling {
				walk(c, depth+1)
			}
		}
		walk(doc, 0)
	}
	return links
}

func isAutodiscoveryRel(rels []string, hasType bool, typeVal string) bool {
	hasFeed := false
	hasAlternate := false
	hasStylesheet := false
	for _, r := range rels {
		switch r {
		case "feed":
			hasFeed = true
		case "alternate":
			hasAlternate = true
		case "stylesheet":
			hasStylesheet = true
		}
	}
	if hasFeed {
		return true
	}
	if hasAlternate && !hasStylesheet && hasType {
		mime := strings.ToLower(ParseMIME(typeVal))
		switch mime {
		case "application/rss+xml", "application/atom+xml", "application/rdf+xml", "text/xml", "application/xml", "text/html":
			return true
		}
	}
	return false
}

// IsFeed reports whether resp has a feed Content-Type (after MIME sniffing).
//
// PHP equivalent: SimplePie\Locator::is_feed().
func IsFeedResponse(resp *HTTPResponse, checkHTML bool) bool {
	if resp == nil {
		return false
	}
	if !IsRemoteURI(resp.FinalURL) {
		return false
	}
	sniffed := SniffContentType(resp.Headers, resp.Body)
	return isFeedMIME(sniffed, checkHTML)
}

// Find locates feeds from the response according to level, probing candidates
// through the configured SSRF-safe [HTTPClient] up to MaxCheckedFeeds.
// Returns the first working feed response and all discovered feed responses.
//
// PHP equivalent: SimplePie\Locator::find().
func (l *Locator) Find(ctx context.Context, level LocatorLevel) (*HTTPResponse, []*HTTPResponse) {
	if IsFeedResponse(l.resp, false) {
		return l.resp, []*HTTPResponse{l.resp}
	}
	if IsRemoteURI(l.resp.FinalURL) {
		if SniffContentType(l.resp.Headers, l.resp.Body) != "text/html" {
			return nil, nil
		}
	}
	if l.doc == nil || level == LocatorNone {
		return nil, nil
	}

	l.resolveBase()

	if level&LocatorAutodiscovery != 0 {
		if working := l.probeAutodiscovery(ctx); len(working) > 0 {
			return working[0], working
		}
	}

	if level&(LocatorLocalExtension|LocatorLocalBody|LocatorRemoteExtension|LocatorRemoteBody) != 0 {
		l.collectBodyLinks()
		if level&LocatorLocalExtension != 0 {
			if working := l.probeByExtension(ctx, &l.local); len(working) > 0 {
				return working[0], working
			}
		}
		if level&LocatorLocalBody != 0 {
			if working := l.probeByBodyKeyword(ctx, &l.local); len(working) > 0 {
				return working[0], working
			}
		}
		if level&LocatorRemoteExtension != 0 {
			if working := l.probeByExtension(ctx, &l.elsewhere); len(working) > 0 {
				return working[0], working
			}
		}
		if level&LocatorRemoteBody != 0 {
			if working := l.probeByBodyKeyword(ctx, &l.elsewhere); len(working) > 0 {
				return working[0], working
			}
		}
	}
	return nil, nil
}

// BaseURL resolves and returns the effective base URL of the HTML document
// (the first valid `<base href>` resolved against the HTTP URL, or the HTTP URL
// itself if no `<base href>` is present).
func (l *Locator) BaseURL() string {
	l.resolveBase()
	return l.Base
}

// LocalLinks returns deduplicated `<a>` href links pointing to the same host as
// the HTML page, resolved against `<base href>` / HTTP base.
func (l *Locator) LocalLinks() []string {
	l.resolveBase()
	if l.local == nil && l.elsewhere == nil {
		l.collectBodyLinks()
	}
	out := make([]string, len(l.local))
	copy(out, l.local)
	return out
}

// RemoteLinks returns deduplicated `<a>` href links pointing to external hosts,
// resolved against `<base href>` / HTTP base.
func (l *Locator) RemoteLinks() []string {
	l.resolveBase()
	if l.local == nil && l.elsewhere == nil {
		l.collectBodyLinks()
	}
	out := make([]string, len(l.elsewhere))
	copy(out, l.elsewhere)
	return out
}

// GetRelLink extracts the first `<link rel="..." href="...">` inside `<head>`
// matching rel, resolved against `<base href>` / HTTP base.
//
// PHP equivalent: SimplePie\Locator::get_rel_link().
func (l *Locator) GetRelLink(rel string) string {
	if l.doc == nil {
		return ""
	}
	l.resolveBase()
	rel = strings.ToLower(strings.TrimSpace(rel))
	if rel == "" {
		return ""
	}

	var head *html.Node
	var findHead func(n *html.Node, depth int)
	findHead = func(n *html.Node, depth int) {
		if n == nil || head != nil || depth > l.Limits.MaxHTMLDepth {
			return
		}
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "head") {
			head = n
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			findHead(c, depth+1)
		}
	}
	findHead(l.doc, 0)
	if head == nil {
		return ""
	}

	seenBase := false
	for c := head.FirstChild; c != nil; c = c.NextSibling {
		if c.Type != html.ElementNode {
			continue
		}
		if strings.EqualFold(c.Data, "base") {
			seenBase = true
			continue
		}
		if !strings.EqualFold(c.Data, "link") {
			continue
		}
		hrefRaw, hasHref := htmlAttr(c, "href")
		relRaw, hasRel := htmlAttr(c, "rel")
		if !hasHref || !hasRel {
			continue
		}
		href := strings.TrimSpace(hrefRaw)
		parsed := ParseURL(href)
		if parsed.Scheme != "" && !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
			continue
		}
		effectiveBase := l.HTTPBase
		if seenBase && l.baseSeen {
			effectiveBase = l.Base
		}
		resolved, ok := AbsolutizeURL(href, effectiveBase)
		if !ok {
			return ""
		}
		for _, tok := range SpaceSeparatedTokens(strings.ToLower(relRaw)) {
			if tok == rel {
				return resolved
			}
		}
	}
	return ""
}

func (l *Locator) resolveBase() {
	if l.baseSeen || l.doc == nil {
		return
	}
	count := 0
	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if n == nil || l.baseSeen || depth > l.Limits.MaxHTMLDepth || count > l.Limits.MaxHTMLNodes {
			return
		}
		count++
		if n.Type == html.ElementNode && strings.EqualFold(n.Data, "base") {
			if href, ok := htmlAttr(n, "href"); ok {
				if resolved, ok := AbsolutizeURL(strings.TrimSpace(href), l.HTTPBase); ok {
					l.Base = resolved
					l.baseSeen = true
					return
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
	}
	walk(l.doc, 0)
}

func (l *Locator) probeAutodiscovery(ctx context.Context) []*HTTPResponse {
	remaining := l.MaxCheckedFeeds - l.CheckedFeeds
	if remaining <= 0 {
		return nil
	}
	candidates := discoverLinksFromDoc(l.doc, l.HTTPBase, l.Limits, remaining)
	var working []*HTTPResponse
	for _, cand := range candidates {
		if l.CheckedFeeds >= l.MaxCheckedFeeds {
			break
		}
		l.CheckedFeeds++
		resp, err := l.client.Get(ctx, HTTPRequest{
			URL:     cand.URL,
			Headers: http.Header{"Accept": {DefaultHTTPAcceptHeader}},
		})
		if err != nil {
			continue
		}
		if (!IsRemoteURI(resp.FinalURL) || isAcceptedHTTPStatus(resp.StatusCode)) && IsFeedResponse(resp, false) {
			working = append(working, resp)
		}
	}
	return working
}

func (l *Locator) collectBodyLinks() {
	if l.doc == nil || l.bodyCollected {
		return
	}
	l.bodyCollected = true
	current := ParseURL(l.HTTPBase)
	localSeen := make(map[string]struct{})
	remoteSeen := make(map[string]struct{})
	seenBase := false
	count := 0
	totalLinks := 0
	totalBytes := 0
	maxLinks := l.Limits.MaxDiscoveryCandidates
	maxBytes := l.Limits.MaxDiscoveryBytes

	var walk func(n *html.Node, depth int)
	walk = func(n *html.Node, depth int) {
		if n == nil || depth > l.Limits.MaxHTMLDepth || count > l.Limits.MaxHTMLNodes ||
			totalLinks >= maxLinks || totalBytes >= maxBytes {
			return
		}
		count++
		if n.Type == html.ElementNode {
			if strings.EqualFold(n.Data, "base") {
				seenBase = true
			}
			if strings.EqualFold(n.Data, "a") {
				if hrefRaw, ok := htmlAttr(n, "href"); ok {
					href := strings.TrimSpace(hrefRaw)
					parsed := ParseURL(href)
					scheme := strings.ToLower(parsed.Scheme)
					if scheme == "" || scheme == "http" || scheme == "https" || scheme == "feed" {
						effectiveBase := l.HTTPBase
						if seenBase && l.baseSeen {
							effectiveBase = l.Base
						}
						if resolved, ok := AbsolutizeURL(href, effectiveBase); ok && len(resolved) <= l.Limits.MaxURLLength {
							if totalBytes+len(resolved) > maxBytes {
								return
							}
							if parsed.Authority == "" || strings.EqualFold(parsed.Authority, current.Authority) {
								if _, dup := localSeen[resolved]; !dup {
									localSeen[resolved] = struct{}{}
									l.local = append(l.local, resolved)
									totalLinks++
									totalBytes += len(resolved)
								}
							} else {
								if _, dup := remoteSeen[resolved]; !dup {
									remoteSeen[resolved] = struct{}{}
									l.elsewhere = append(l.elsewhere, resolved)
									totalLinks++
									totalBytes += len(resolved)
								}
							}
						}
					}
				}
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c, depth+1)
		}
	}
	walk(l.doc, 0)
}

func (l *Locator) probeByExtension(ctx context.Context, list *[]string) []*HTTPResponse {
	remaining := (*list)[:0]
	for i, candidate := range *list {
		if l.CheckedFeeds >= l.MaxCheckedFeeds {
			remaining = append(remaining, (*list)[i:]...)
			break
		}
		dot := strings.LastIndexByte(candidate, '.')
		if dot < 0 {
			remaining = append(remaining, candidate)
			continue
		}
		ext := strings.ToLower(candidate[dot:])
		if ext != ".rss" && ext != ".rdf" && ext != ".atom" && ext != ".xml" {
			remaining = append(remaining, candidate)
			continue
		}
		l.CheckedFeeds++
		resp, err := l.client.Get(ctx, HTTPRequest{
			URL:     candidate,
			Headers: http.Header{"Accept": {DefaultHTTPAcceptHeader}},
		})
		if err == nil && (!IsRemoteURI(resp.FinalURL) || isAcceptedHTTPStatus(resp.StatusCode)) && IsFeedResponse(resp, false) {
			return []*HTTPResponse{resp}
		}
	}
	*list = remaining
	return nil
}

var reFeedKeyword = regexp.MustCompile(`(?i)(feed|rss|rdf|atom|xml)`)

func (l *Locator) probeByBodyKeyword(ctx context.Context, list *[]string) []*HTTPResponse {
	remaining := (*list)[:0]
	for i, candidate := range *list {
		if l.CheckedFeeds >= l.MaxCheckedFeeds {
			remaining = append(remaining, (*list)[i:]...)
			break
		}
		if !reFeedKeyword.MatchString(candidate) {
			remaining = append(remaining, candidate)
			continue
		}
		l.CheckedFeeds++
		resp, err := l.client.Get(ctx, HTTPRequest{
			URL:     candidate,
			Headers: http.Header{"Accept": {DefaultHTTPAcceptHeader}},
		})
		if err == nil && (!IsRemoteURI(resp.FinalURL) || isAcceptedHTTPStatus(resp.StatusCode)) && IsFeedResponse(resp, false) {
			return []*HTTPResponse{resp}
		}
	}
	*list = remaining
	return nil
}

func htmlAttr(n *html.Node, name string) (string, bool) {
	for _, a := range n.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val, true
		}
	}
	return "", false
}

func uniqueStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
