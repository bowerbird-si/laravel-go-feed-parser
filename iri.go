// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue
// SPDX-FileCopyrightText: 2008 Steve Minutillo

package feedparser

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// ParsedURL holds the RFC 3986 / 3987 components of a parsed IRI/URL.
//
// PHP equivalent: associative array returned by SimplePie\Misc::parse_url().
type ParsedURL struct {
	Scheme    string
	Authority string
	Path      string
	Query     string
	Fragment  string
}

var (
	reURLCreds   = regexp.MustCompile(`(?i)^(https?://)[^/:@]+:[^/:@]+@`)
	reScheme     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.\-]*$`)
	rePctEncoded = regexp.MustCompile(`%([0-9A-Fa-f]{2})`)
)

// IRI represents a parsed Internationalized Resource Identifier matching
// SimplePie\IRI parsing, normalisation, and relative resolution rules.
//
// PHP equivalent: SimplePie\IRI.
type IRI struct {
	Scheme      string
	HasScheme   bool
	Userinfo    string
	HasUserinfo bool
	Host        string
	HasHost     bool
	Port        int
	HasPort     bool
	Path        string
	Query       string
	HasQuery    bool
	Fragment    string
	HasFragment bool
	valid       bool
}

// ParseIRI parses a raw IRI string into an [IRI] struct.
func ParseIRI(raw string) IRI {
	iri := IRI{valid: true}
	if raw == "" {
		return iri
	}

	// RFC 3986 Appendix B regex split:
	// ^(([^:/?#]+):)?(//([^/?#]*))?([^?#]*)(\?([^#]*))?(#(.*))?
	rest := raw

	// Extract fragment
	if idx := strings.IndexByte(rest, '#'); idx >= 0 {
		iri.Fragment = rest[idx+1:]
		iri.HasFragment = true
		rest = rest[:idx]
	}

	// Extract query
	if idx := strings.IndexByte(rest, '?'); idx >= 0 {
		iri.Query = rest[idx+1:]
		iri.HasQuery = true
		rest = rest[:idx]
	}

	// Extract scheme (must appear before any '/', '?', '#')
	if idx := strings.IndexByte(rest, ':'); idx >= 0 {
		slashIdx := strings.IndexByte(rest, '/')
		if slashIdx < 0 || idx < slashIdx {
			cand := rest[:idx]
			if cand != "" && reScheme.MatchString(cand) {
				iri.Scheme = strings.ToLower(cand)
				iri.HasScheme = true
				rest = rest[idx+1:]
			} else if cand == "" {
				// Invalid empty scheme like ":foo"
				iri.valid = false
			}
		}
	}

	// Extract authority
	if strings.HasPrefix(rest, "//") {
		rest = rest[2:]
		authEnd := strings.IndexByte(rest, '/')
		var auth string
		if authEnd >= 0 {
			auth = rest[:authEnd]
			rest = rest[authEnd:]
		} else {
			auth = rest
			rest = ""
		}
		iri.setAuthority(auth)
	}

	iri.Path = normalizePercentEncoding(rest, true)
	if iri.HasScheme {
		iri.Path = removeDotSegments(iri.Path)
	}
	if iri.HasQuery {
		iri.Query = normalizePercentEncoding(iri.Query, false)
	}
	if iri.HasFragment {
		iri.Fragment = normalizePercentEncoding(iri.Fragment, false)
	}

	iri.schemeNormalization()
	return iri
}

func (i *IRI) setAuthority(auth string) {
	i.HasHost = true
	rest := auth
	if at := strings.LastIndexByte(rest, '@'); at >= 0 {
		i.Userinfo = normalizePercentEncoding(rest[:at], false)
		i.HasUserinfo = true
		rest = rest[at+1:]
	}

	// IPv6 literal host: [::1]:8080
	if strings.HasPrefix(rest, "[") {
		closeBracket := strings.IndexByte(rest, ']')
		if closeBracket < 0 {
			i.valid = false
			i.Host = strings.ToLower(rest)
			return
		}
		i.Host = strings.ToLower(rest[:closeBracket+1])
		tail := rest[closeBracket+1:]
		if strings.HasPrefix(tail, ":") {
			i.setPortStr(tail[1:])
		} else if tail != "" {
			i.valid = false
		}
		return
	}

	if colon := strings.LastIndexByte(rest, ':'); colon >= 0 {
		i.Host = strings.ToLower(normalizePercentEncoding(rest[:colon], false))
		i.setPortStr(rest[colon+1:])
	} else {
		i.Host = strings.ToLower(normalizePercentEncoding(rest, false))
	}
}

func (i *IRI) setPortStr(p string) {
	if p == "" {
		i.HasPort = false
		i.Port = 0
		return
	}
	for k := 0; k < len(p); k++ {
		if p[k] < '0' || p[k] > '9' {
			i.valid = false
			return
		}
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 0 {
		i.valid = false
		return
	}
	i.Port = n
	i.HasPort = true
}

func (i *IRI) hasAuthority() bool {
	return i.HasUserinfo || i.HasHost || i.HasPort
}

func (i *IRI) schemeNormalization() {
	if !i.HasScheme {
		return
	}
	switch i.Scheme {
	case "http":
		if i.HasPort && i.Port == 80 {
			i.HasPort = false
			i.Port = 0
		}
		if i.Path == "" && i.hasAuthority() {
			i.Path = "/"
		}
	case "https":
		if i.HasPort && i.Port == 443 {
			i.HasPort = false
			i.Port = 0
		}
		if i.Path == "" && i.hasAuthority() {
			i.Path = "/"
		}
	case "acap":
		if i.HasPort && i.Port == 674 {
			i.HasPort = false
			i.Port = 0
		}
	case "dict":
		if i.HasPort && i.Port == 2628 {
			i.HasPort = false
			i.Port = 0
		}
	case "file":
		if i.Host == "localhost" {
			i.Host = ""
		}
	}
}

// IsValid reports whether the parsed IRI is syntactically valid.
func (i IRI) IsValid() bool {
	return i.valid
}

// Authority returns the reconstructed authority component (`userinfo@host:port`).
func (i IRI) Authority() string {
	if !i.hasAuthority() {
		return ""
	}
	var b strings.Builder
	if i.HasUserinfo {
		b.WriteString(i.Userinfo)
		b.WriteByte('@')
	}
	b.WriteString(i.Host)
	if i.HasPort {
		b.WriteByte(':')
		b.WriteString(strconv.Itoa(i.Port))
	}
	return b.String()
}

// GetIRI returns the normalised IRI string.
func (i IRI) GetIRI() string {
	if !i.valid {
		return ""
	}
	var b strings.Builder
	if i.HasScheme {
		b.WriteString(i.Scheme)
		b.WriteByte(':')
	}
	if i.hasAuthority() {
		b.WriteString("//")
		b.WriteString(i.Authority())
	}
	b.WriteString(i.Path)
	if i.HasQuery {
		b.WriteByte('?')
		b.WriteString(i.Query)
	}
	if i.HasFragment {
		b.WriteByte('#')
		b.WriteString(i.Fragment)
	}
	return b.String()
}

// GetURI returns the ASCII-safe URI form, percent-encoding non-ASCII UTF-8 bytes
// and characters outside URI syntax while preserving valid ASCII delimiters.
func (i IRI) GetURI() string {
	if !i.valid {
		return ""
	}
	return iriToURI(i.GetIRI())
}

func iriToURI(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for idx := 0; idx < len(s); idx++ {
		c := s[idx]
		if c >= 0x80 || c <= 0x20 || c == '"' || c == '<' || c == '>' || c == '\\' || c == '^' || c == '`' || c == '{' || c == '|' || c == '}' {
			const hex = "0123456789ABCDEF"
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// AbsolutizeIRI resolves relative against base following RFC 3986 / SimplePie\IRI::absolutize().
func AbsolutizeIRI(base, relative IRI) (IRI, bool) {
	if !relative.IsValid() {
		return IRI{}, false
	}
	if relative.HasScheme {
		target := relative
		target.Path = removeDotSegments(target.Path)
		target.schemeNormalization()
		return target, true
	}
	if !base.HasScheme || !base.IsValid() {
		return IRI{}, false
	}

	if relative.GetIRI() == "" {
		target := base
		target.HasFragment = false
		target.Fragment = ""
		target.schemeNormalization()
		return target, true
	}

	var target IRI
	target.valid = true
	if relative.hasAuthority() {
		target = relative
		target.Scheme = base.Scheme
		target.HasScheme = base.HasScheme
		target.Path = removeDotSegments(target.Path)
	} else {
		target.Scheme = base.Scheme
		target.HasScheme = base.HasScheme
		target.Userinfo = base.Userinfo
		target.HasUserinfo = base.HasUserinfo
		target.Host = base.Host
		target.HasHost = base.HasHost
		target.Port = base.Port
		target.HasPort = base.HasPort

		if relative.Path != "" {
			if strings.HasPrefix(relative.Path, "/") {
				target.Path = relative.Path
			} else if base.hasAuthority() && base.Path == "" {
				target.Path = "/" + relative.Path
			} else if lastSlash := strings.LastIndexByte(base.Path, '/'); lastSlash >= 0 {
				target.Path = base.Path[:lastSlash+1] + relative.Path
			} else {
				target.Path = relative.Path
			}
			target.Path = removeDotSegments(target.Path)
			target.Query = relative.Query
			target.HasQuery = relative.HasQuery
		} else {
			target.Path = base.Path
			if relative.HasQuery {
				target.Query = relative.Query
				target.HasQuery = true
			} else {
				target.Query = base.Query
				target.HasQuery = base.HasQuery
			}
		}
		target.Fragment = relative.Fragment
		target.HasFragment = relative.HasFragment
	}
	target.schemeNormalization()
	return target, true
}

// maxAbsolutizedURLLength bounds resolved URL output to prevent memory
// amplification when combining large base URLs with many relative links.
const maxAbsolutizedURLLength = 8192

// AbsolutizeURL resolves a relative URL against an absolute base URL, returning
// the normalised URI and true on success. Returns ("", false) if the resolved
// URL exceeds maxAbsolutizedURLLength.
//
// PHP equivalent: SimplePie\Misc::absolutize_url().
func AbsolutizeURL(relative, base string) (string, bool) {
	if len(relative) > maxAbsolutizedURLLength*2 || len(base) > maxAbsolutizedURLLength*2 {
		return "", false
	}
	baseIRI := ParseIRI(base)
	relIRI := ParseIRI(relative)
	resolved, ok := AbsolutizeIRI(baseIRI, relIRI)
	if !ok {
		return "", false
	}
	out := resolved.GetURI()
	if len(out) > maxAbsolutizedURLLength {
		return "", false
	}
	return out, true
}

// NormalizeURL parses and normalises a URL/IRI string.
//
// PHP equivalent: SimplePie\Misc::normalize_url().
func NormalizeURL(raw string) string {
	iri := ParseIRI(raw)
	if !iri.IsValid() {
		return raw
	}
	return iri.GetURI()
}

// ParseURL splits raw into scheme, authority, path, query, and fragment.
//
// PHP equivalent: SimplePie\Misc::parse_url().
func ParseURL(raw string) ParsedURL {
	iri := ParseIRI(raw)
	return ParsedURL{
		Scheme:    iri.Scheme,
		Authority: iri.Authority(),
		Path:      iri.Path,
		Query:     iri.Query,
		Fragment:  iri.Fragment,
	}
}

// CompressParsedURL reassembles URL components into a normalised URI string.
//
// PHP equivalent: SimplePie\Misc::compress_parse_url().
func CompressParsedURL(scheme, authority, pathStr, query, fragment string) string {
	iri := IRI{valid: true}
	if scheme != "" {
		iri.Scheme = strings.ToLower(scheme)
		iri.HasScheme = true
	}
	if authority != "" {
		iri.setAuthority(authority)
	}
	iri.Path = normalizePercentEncoding(pathStr, true)
	if iri.HasScheme {
		iri.Path = removeDotSegments(iri.Path)
	}
	if query != "" {
		iri.Query = normalizePercentEncoding(query, false)
		iri.HasQuery = true
	}
	if fragment != "" {
		iri.Fragment = normalizePercentEncoding(fragment, false)
		iri.HasFragment = true
	}
	iri.schemeNormalization()
	return iri.GetURI()
}

// FixProtocol normalises feed URL schemes (such as feed:// or missing scheme)
// to http:// or https://.
//
// PHP equivalent: SimplePie\Misc::fix_protocol().
func FixProtocol(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	// Handle feed:http://... or feed:https://...
	if strings.HasPrefix(lower, "feed:http://") || strings.HasPrefix(lower, "feed:https://") {
		raw = raw[5:]
		return NormalizeURL(raw)
	}
	u := NormalizeURL(raw)
	parsed := ParseURL(u)
	// Only rewrite SimplePie's documented feed-protocol aliases to http://;
	// preserve other explicit schemes (such as file://, ftp://, gopher://)
	// so ValidateFetchURL rejects them instead of turning them into HTTP requests.
	switch strings.ToLower(parsed.Scheme) {
	case "feed", "itpc", "pcast", "rss":
		return NormalizeURL(CompressParsedURL("http", parsed.Authority, parsed.Path, parsed.Query, parsed.Fragment))
	case "":
		if parsed.Authority == "" {
			return NormalizeURL(CompressParsedURL("http", parsed.Path, "", parsed.Query, parsed.Fragment))
		}
	}
	return u
}

// RemoveURLCredentials strips HTTP basic-auth credentials (`user:pass@`) from a URL.
//
// PHP equivalent: SimplePie\Misc::url_remove_credentials().
func RemoveURLCredentials(raw string) string {
	cleaned := reURLCreds.ReplaceAllString(raw, "$1")
	// Also strip single-field user@ credentials if net/url can parse it.
	if u, err := url.Parse(cleaned); err == nil && u.User != nil {
		u.User = nil
		return u.String()
	}
	return cleaned
}

// IsRemoteURI reports whether uri begins with http:// or https:// (case-insensitive).
//
// PHP equivalent: SimplePie\Misc::is_remote_uri().
func IsRemoteURI(uri string) bool {
	lower := strings.ToLower(uri)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// ParseMIME returns the MIME type before any `;` parameter separator, trimmed.
//
// PHP equivalent: SimplePie\Misc::parse_mime().
func ParseMIME(mime string) string {
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		return strings.TrimSpace(mime[:idx])
	}
	return strings.TrimSpace(mime)
}

// SpaceSeparatedTokens splits s on ASCII HTML whitespace (`\x20\x09\x0A\x0B\x0C\x0D`).
//
// PHP equivalent: SimplePie\Misc::space_separated_tokens().
func SpaceSeparatedTokens(s string) []string {
	var tokens []string
	start := -1
	for i := 0; i < len(s); i++ {
		if isHTMLSpace(s[i]) {
			if start >= 0 {
				tokens = append(tokens, s[start:i])
				start = -1
			}
		} else if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		tokens = append(tokens, s[start:])
	}
	return tokens
}

func isHTMLSpace(b byte) bool {
	return b == 0x20 || b == 0x09 || b == 0x0A || b == 0x0B || b == 0x0C || b == 0x0D
}

// IsISegmentNZNC reports whether s is a valid RFC 3987 `isegment-nz-nc` token
// (non-empty segment without a colon, used for short IANA Atom link relations).
//
// PHP equivalent: SimplePie\Misc::is_isegment_nz_nc().
func IsISegmentNZNC(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); {
		if s[i] == '%' {
			if i+2 >= len(s) || !isUpperHex(s[i+1]) || !isUpperHex(s[i+2]) {
				return false
			}
			i += 3
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 {
			return false
		}
		if !isISegmentNZNCRune(r) {
			return false
		}
		i += size
	}
	return true
}

func isUpperHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'A' && b <= 'F')
}

func isISegmentNZNCRune(r rune) bool {
	if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
		return true
	}
	switch r {
	case '-', '.', '_', '~', '!', '$', '&', '\'', '(', ')', '*', '+', ',', ';', '=', '@':
		return true
	}
	// RFC 3987 ucschar ranges
	return (r >= 0xA0 && r <= 0xD7FF) ||
		(r >= 0xF900 && r <= 0xFDCF) ||
		(r >= 0xFDF0 && r <= 0xFFEF) ||
		(r >= 0x10000 && r <= 0x1FFFD) ||
		(r >= 0x20000 && r <= 0x2FFFD) ||
		(r >= 0x30000 && r <= 0x3FFFD) ||
		(r >= 0x40000 && r <= 0x4FFFD) ||
		(r >= 0x50000 && r <= 0x5FFFD) ||
		(r >= 0x60000 && r <= 0x6FFFD) ||
		(r >= 0x70000 && r <= 0x7FFFD) ||
		(r >= 0x80000 && r <= 0x8FFFD) ||
		(r >= 0x90000 && r <= 0x9FFFD) ||
		(r >= 0xA0000 && r <= 0xAFFFD) ||
		(r >= 0xB0000 && r <= 0xBFFFD) ||
		(r >= 0xC0000 && r <= 0xCFFFD) ||
		(r >= 0xD0000 && r <= 0xDFFFD) ||
		(r >= 0xE1000 && r <= 0xEFFFD)
}

func normalizePercentEncoding(s string, _ bool) string {
	return rePctEncoded.ReplaceAllStringFunc(s, func(m string) string {
		v, err := strconv.ParseUint(m[1:], 16, 8)
		if err != nil {
			return strings.ToUpper(m)
		}
		if (v >= 0x41 && v <= 0x5A) || (v >= 0x61 && v <= 0x7A) || (v >= 0x30 && v <= 0x39) ||
			v == 0x2D || v == 0x2E || v == 0x5F || v == 0x7E {
			return string(byte(v))
		}
		return strings.ToUpper(m)
	})
}

// removeDotSegments implements RFC 3986 section 5.2.4 in O(n) linear time
// using an index cursor and output segment stack.
func removeDotSegments(in string) string {
	if in == "" {
		return ""
	}
	var segs []string
	i := 0
	n := len(in)
	for i < n {
		rem := in[i:]
		switch {
		case strings.HasPrefix(rem, "../"):
			i += 3
		case strings.HasPrefix(rem, "./"):
			i += 2
		case strings.HasPrefix(rem, "/./"):
			i += 2 // leaves leading '/' for next iteration
		case rem == "/.":
			segs = append(segs, "/")
			i = n
		case strings.HasPrefix(rem, "/../"):
			i += 3 // leaves leading '/' for next iteration
			if len(segs) > 0 {
				segs = segs[:len(segs)-1]
			}
		case rem == "/..":
			if len(segs) > 0 {
				segs = segs[:len(segs)-1]
			}
			segs = append(segs, "/")
			i = n
		case rem == "." || rem == "..":
			i = n
		default:
			start := i
			if in[i] == '/' {
				i++
			}
			nextSlash := strings.IndexByte(in[i:], '/')
			if nextSlash < 0 {
				segs = append(segs, in[start:])
				i = n
			} else {
				i += nextSlash
				segs = append(segs, in[start:i])
			}
		}
	}
	var out strings.Builder
	out.Grow(len(in))
	for _, s := range segs {
		out.WriteString(s)
	}
	return out.String()
}
