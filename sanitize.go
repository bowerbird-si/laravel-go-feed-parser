// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).

package feedparser

import (
	"bytes"
	"encoding/base64"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Sanitizer cleans untrusted feed HTML, XHTML, text, base64, and IRI
// constructs following SimplePie's ruleset with hardened XSS protections.
//
// PHP equivalent: SimplePie\Sanitize.
type Sanitizer struct {
	// RemoveDiv unwraps the outer <div> wrapper from HTML/XHTML constructs (default: true).
	RemoveDiv bool
	// StripHTMLTags lists tag names to strip (default: SimplePie's 19 tags).
	StripHTMLTags []string
	// EncodeInsteadOfStrip HTML-encodes stripped tags instead of removing them (default: false).
	EncodeInsteadOfStrip bool
	// StripAttributes lists attribute names to remove (default: SimplePie's 13 attributes).
	StripAttributes []string
	// StripAllEventHandlers removes any attribute matching `on[a-zA-Z]*` in addition
	// to StripAttributes (default: true for XSS hardening).
	StripAllEventHandlers bool
	// BlockUnsafeURLSchemes removes URL attributes using javascript:, vbscript:,
	// data:, or file: schemes (default: true for XSS hardening).
	BlockUnsafeURLSchemes bool
	// RenameAttributes lists attribute names to rename to `data-sanitized-<name>`.
	RenameAttributes []string
	// AddAttributes maps tag names to attributes added to matching elements.
	AddAttributes map[string]map[string]string
	// StripComments removes HTML comments when true (default: false).
	StripComments bool
	// OutputEncoding is the target character encoding (default: "UTF-8").
	OutputEncoding string
	// ReplaceURLAttributes maps element names to URL attributes resolved against the base URL.
	ReplaceURLAttributes map[string][]string
	// HTTPSDomains lists domain suffixes forced from http:// to https://.
	HTTPSDomains []string
	// Limits bounds HTML input size, DOM node count, and nesting depth.
	Limits Limits
}

// DefaultStripHTMLTags returns a copy of SimplePie's default stripped HTML tags.
func DefaultStripHTMLTags() []string {
	return []string{
		"base", "blink", "body", "doctype", "embed", "font", "form",
		"frame", "frameset", "html", "iframe", "input", "marquee",
		"meta", "noscript", "object", "param", "script", "style",
	}
}

// DefaultStripAttributes returns a copy of SimplePie's default stripped attributes.
func DefaultStripAttributes() []string {
	return []string{
		"bgsound", "expr", "id", "style", "onclick", "onerror",
		"onfinish", "onmouseover", "onmouseout", "onfocus", "onblur",
		"lowsrc", "dynsrc",
	}
}

// DefaultAddAttributes returns a copy of SimplePie's default added attributes.
func DefaultAddAttributes() map[string]map[string]string {
	return map[string]map[string]string{
		"audio":  {"preload": "none"},
		"iframe": {"sandbox": "allow-scripts allow-same-origin"},
		"video":  {"preload": "none"},
	}
}

// DefaultReplaceURLAttributes returns a copy of SimplePie's default URL-bearing
// HTML element/attribute mappings.
func DefaultReplaceURLAttributes() map[string][]string {
	return map[string][]string{
		"a":          {"href"},
		"area":       {"href"},
		"audio":      {"src"},
		"blockquote": {"cite"},
		"del":        {"cite"},
		"form":       {"action"},
		"img":        {"longdesc", "src"},
		"input":      {"src"},
		"ins":        {"cite"},
		"q":          {"cite"},
		"source":     {"src"},
		"video":      {"poster", "src"},
	}
}

// NewSanitizer returns a [*Sanitizer] configured with SimplePie's default rules
// plus event-handler and unsafe-URL-scheme hardening.
func NewSanitizer() *Sanitizer {
	return &Sanitizer{
		RemoveDiv:             true,
		StripHTMLTags:         DefaultStripHTMLTags(),
		EncodeInsteadOfStrip:  false,
		StripAttributes:       DefaultStripAttributes(),
		StripAllEventHandlers: true,
		BlockUnsafeURLSchemes: true,
		RenameAttributes:      nil,
		AddAttributes:         DefaultAddAttributes(),
		StripComments:         false,
		OutputEncoding:        "UTF-8",
		ReplaceURLAttributes:  DefaultReplaceURLAttributes(),
		Limits:                DefaultLimits(),
	}
}

// Clone returns an independent deep copy of s.
func (s *Sanitizer) Clone() *Sanitizer {
	if s == nil {
		return NewSanitizer()
	}
	cp := *s
	cp.StripHTMLTags = slices.Clone(s.StripHTMLTags)
	cp.StripAttributes = slices.Clone(s.StripAttributes)
	cp.RenameAttributes = slices.Clone(s.RenameAttributes)
	cp.HTTPSDomains = slices.Clone(s.HTTPSDomains)
	if s.AddAttributes != nil {
		cp.AddAttributes = make(map[string]map[string]string, len(s.AddAttributes))
		for k, v := range s.AddAttributes {
			cp.AddAttributes[k] = maps.Clone(v)
		}
	}
	if s.ReplaceURLAttributes != nil {
		cp.ReplaceURLAttributes = make(map[string][]string, len(s.ReplaceURLAttributes))
		for k, v := range s.ReplaceURLAttributes {
			cp.ReplaceURLAttributes[k] = slices.Clone(v)
		}
	}
	return &cp
}

var (
	reMaybeHTML    = regexp.MustCompile(`(&(#(x[0-9a-fA-F]+|[0-9]+)|[a-zA-Z0-9]+)|</[A-Za-z][^\x09\x0A\x0B\x0C\x0D\x20/>]*[^>]*>)`)
	reStripHTMLDoc = regexp.MustCompile(`(?is)</?(?:html|body)[^>]*?>`)
	reOpeningDiv   = regexp.MustCompile(`^<div(?:\s+[^>]*)?>`)
)

// HTTPSURL rewrites http:// URLs to https:// when the host matches any
// configured domain suffix in [Sanitizer.HTTPSDomains].
//
// PHP equivalent: SimplePie\Sanitize::https_url().
func (s *Sanitizer) HTTPSURL(rawURL string) string {
	if s == nil || len(s.HTTPSDomains) == 0 {
		return rawURL
	}
	if len(rawURL) < 7 || !strings.EqualFold(rawURL[:7], "http://") {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Hostname() == "" {
		return rawURL
	}
	host := strings.ToLower(strings.Trim(u.Hostname(), ". "))
	for _, d := range s.HTTPSDomains {
		dom := strings.ToLower(strings.Trim(d, ". \t\n\r\x00\x0B"))
		if dom == "" {
			continue
		}
		if host == dom || strings.HasSuffix(host, "."+dom) {
			return "https://" + rawURL[7:]
		}
	}
	return rawURL
}

// Sanitize cleans data according to constructType and resolves relative URLs
// against base.
//
// PHP equivalent: SimplePie\Sanitize::sanitize().
func (s *Sanitizer) Sanitize(data string, constructType ConstructType, base string) string {
	if s == nil {
		s = NewSanitizer()
	}
	limits := s.Limits.withDefaults()

	data = strings.TrimSpace(data)
	if data == "" && constructType&ConstructIRI == 0 {
		return ""
	}

	if constructType&ConstructMaybeHTML != 0 {
		if reMaybeHTML.MatchString(data) {
			constructType |= ConstructHTML
		} else {
			constructType |= ConstructText
		}
	}

	if constructType&ConstructBase64 != 0 {
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(data, "\n", ""), "\r", ""))
		if err != nil {
			// Fallback to lenient decoding matching PHP base64_decode.
			if d2, err2 := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(data), "=")); err2 == nil {
				data = string(d2)
			}
		} else {
			data = string(decoded)
		}
	}

	if constructType&(ConstructHTML|ConstructXHTML) != 0 {
		if len(data) > limits.MaxHTMLInputBytes {
			data = data[:limits.MaxHTMLInputBytes]
		}
		data = s.sanitizeHTML(data, constructType, base, limits)
	}

	if constructType&ConstructIRI != 0 {
		if abs, ok := AbsolutizeURL(data, base); ok {
			data = abs
		}
		if s.BlockUnsafeURLSchemes && isUnsafeURLScheme(data) {
			data = ""
		}
	}

	if constructType&(ConstructText|ConstructIRI) != 0 {
		data = escapeCompat(data)
	}

	if s.OutputEncoding != "" && !strings.EqualFold(s.OutputEncoding, "UTF-8") {
		if converted, err := ChangeEncoding([]byte(data), "UTF-8", s.OutputEncoding); err == nil {
			data = string(converted)
		}
	}

	return data
}

func (s *Sanitizer) sanitizeHTML(raw string, constructType ConstructType, base string, limits Limits) string {
	cleaned := reStripHTMLDoc.ReplaceAllString(raw, "")
	isXHTML := constructType&ConstructXHTML != 0 && constructType&ConstructHTML == 0
	wrapped := cleaned
	if !isXHTML {
		wrapped = "<div>" + cleaned + "</div>"
	}

	// Parse inside a <body> context using HTML5 parser.
	bodyCtx := &html.Node{
		Type:     html.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	nodes, err := html.ParseFragment(strings.NewReader(wrapped), bodyCtx)
	if err != nil {
		return escapeCompat(raw)
	}

	container := &html.Node{Type: html.DocumentNode}
	for _, n := range nodes {
		container.AppendChild(n)
	}

	stripTagSet := make(map[string]struct{}, len(s.StripHTMLTags))
	for _, t := range s.StripHTMLTags {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" {
			stripTagSet[t] = struct{}{}
		}
	}
	stripAttrSet := make(map[string]struct{}, len(s.StripAttributes))
	for _, a := range s.StripAttributes {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" {
			stripAttrSet[a] = struct{}{}
		}
	}
	renameAttrSet := make(map[string]struct{}, len(s.RenameAttributes))
	for _, a := range s.RenameAttributes {
		a = strings.ToLower(strings.TrimSpace(a))
		if a != "" {
			renameAttrSet[a] = struct{}{}
		}
	}

	nodeCount := 0
	s.walkAndSanitize(container, 0, &nodeCount, limits, constructType, base, stripTagSet, stripAttrSet, renameAttrSet)

	// Render the first child (matching SimplePie: $div = $body->firstChild; saveHTML($div)).
	hadEmptyP := strings.Contains(strings.ToLower(cleaned), "<p></p>")
	var buf bytes.Buffer
	if container.FirstChild != nil {
		if !isXHTML && container.FirstChild.Type == html.ElementNode && container.FirstChild.Data == "div" && container.FirstChild.NextSibling == nil {
			renderHTMLNode(&buf, container.FirstChild, hadEmptyP)
		} else {
			for c := container.FirstChild; c != nil; c = c.NextSibling {
				renderHTMLNode(&buf, c, hadEmptyP)
			}
		}
	}

	out := strings.TrimSpace(buf.String())
	if s.RemoveDiv {
		out = reOpeningDiv.ReplaceAllString(out, "")
		out = strings.TrimSuffix(out, "</div>")
	} else {
		out = reOpeningDiv.ReplaceAllString(out, "<div>")
	}
	out = strings.ReplaceAll(out, "</source>", "")
	return strings.TrimSpace(out)
}

func (s *Sanitizer) walkAndSanitize(
	parent *html.Node,
	depth int,
	nodeCount *int,
	limits Limits,
	constructType ConstructType,
	base string,
	stripTags map[string]struct{},
	stripAttrs map[string]struct{},
	renameAttrs map[string]struct{},
) {
	if depth > limits.MaxHTMLDepth {
		// Prune excessively deep subtrees to protect against stack/memory exhaustion.
		for c := parent.FirstChild; c != nil; {
			next := c.NextSibling
			parent.RemoveChild(c)
			c = next
		}
		return
	}

	for child := parent.FirstChild; child != nil; {
		next := child.NextSibling
		*nodeCount++
		if *nodeCount > limits.MaxHTMLNodes {
			parent.RemoveChild(child)
			child = next
			continue
		}

		switch child.Type {
		case html.CommentNode:
			if s.StripComments {
				parent.RemoveChild(child)
			}
			child = next
			continue

		case html.DoctypeNode:
			if _, strip := stripTags["doctype"]; strip {
				parent.RemoveChild(child)
			}
			child = next
			continue

		case html.ElementNode:
			tag := strings.ToLower(child.Data)
			if _, shouldStrip := stripTags[tag]; shouldStrip {
				if !s.EncodeInsteadOfStrip && (tag == "script" || tag == "style") {
					parent.RemoveChild(child)
					child = next
					continue
				}
				// First sanitize children before unwrapping so nested dangerous elements are removed.
				s.walkAndSanitize(child, depth+1, nodeCount, limits, constructType, base, stripTags, stripAttrs, renameAttrs)

				if s.EncodeInsteadOfStrip && tag != "script" && tag != "style" {
					openText := formatEncodedOpenTag(tag, child.Attr, constructType)
					parent.InsertBefore(&html.Node{Type: html.TextNode, Data: openText}, child)
				}
				// Move all children before child.
				for gc := child.FirstChild; gc != nil; {
					gcNext := gc.NextSibling
					child.RemoveChild(gc)
					parent.InsertBefore(gc, child)
					gc = gcNext
				}
				if s.EncodeInsteadOfStrip && tag != "script" && tag != "style" {
					parent.InsertBefore(&html.Node{Type: html.TextNode, Data: "</" + tag + ">"}, child)
				}
				parent.RemoveChild(child)
				child = next
				continue
			}

			// Rename, strip, add, and rewrite attributes on surviving elements.
			s.sanitizeElementAttrs(child, tag, base, stripTags, stripAttrs, renameAttrs)
			s.walkAndSanitize(child, depth+1, nodeCount, limits, constructType, base, stripTags, stripAttrs, renameAttrs)
		}

		child = next
	}
}

func (s *Sanitizer) sanitizeElementAttrs(
	n *html.Node,
	tag string,
	base string,
	stripTags map[string]struct{},
	stripAttrs map[string]struct{},
	renameAttrs map[string]struct{},
) {
	urlAttrsForTag := s.urlAttrsForTag(tag)
	_, tagIsStripped := stripTags[tag]

	filtered := make([]html.Attribute, 0, len(n.Attr))
	for _, a := range n.Attr {
		key := strings.ToLower(a.Key)

		// Rename attributes first (matching SimplePie order: rename_attributes -> strip_attributes -> add_attributes -> replace_urls).
		if _, shouldRename := renameAttrs[key]; shouldRename {
			a.Key = "data-sanitized-" + a.Key
			key = strings.ToLower(a.Key)
		}

		if _, shouldStrip := stripAttrs[key]; shouldStrip {
			continue
		}
		if s.StripAllEventHandlers && isEventHandlerAttr(key) {
			continue
		}
		// Block iframe srcdoc & formaction XSS vectors when hardened.
		if s.BlockUnsafeURLSchemes && (key == "srcdoc" || (key == "formaction" && isUnsafeURLScheme(a.Val))) {
			continue
		}

		// Resolve relative URLs and apply HTTPS domain upgrades.
		if !tagIsStripped && isURLAttr(key, urlAttrsForTag) {
			if abs, ok := AbsolutizeURL(a.Val, base); ok {
				a.Val = s.HTTPSURL(abs)
			}
		}

		// Block unsafe URI schemes on any URL-bearing attribute.
		if s.BlockUnsafeURLSchemes && isAnyURLBearingAttr(key) && isUnsafeURLScheme(a.Val) {
			continue
		}

		filtered = append(filtered, a)
	}

	// Add attributes configured for this tag.
	if addMap, ok := s.AddAttributes[tag]; ok {
		keys := make([]string, 0, len(addMap))
		for k := range addMap {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		for _, k := range keys {
			v := addMap[k]
			replaced := false
			for i := range filtered {
				if strings.EqualFold(filtered[i].Key, k) {
					filtered[i].Val = v
					replaced = true
					break
				}
			}
			if !replaced {
				filtered = append(filtered, html.Attribute{Key: k, Val: v})
			}
		}
	}

	n.Attr = filtered
}

func (s *Sanitizer) urlAttrsForTag(tag string) []string {
	if s.ReplaceURLAttributes == nil {
		return nil
	}
	return s.ReplaceURLAttributes[tag]
}

func isURLAttr(attr string, list []string) bool {
	for _, a := range list {
		if strings.EqualFold(a, attr) {
			return true
		}
	}
	return false
}

func isEventHandlerAttr(key string) bool {
	return len(key) >= 3 && key[0] == 'o' && key[1] == 'n' && ((key[2] >= 'a' && key[2] <= 'z') || (key[2] >= 'A' && key[2] <= 'Z'))
}

func isAnyURLBearingAttr(key string) bool {
	switch key {
	case "href", "src", "action", "formaction", "cite", "longdesc", "poster", "data", "xlink:href", "background":
		return true
	}
	return false
}

// isUnsafeURLScheme checks for javascript:, vbscript:, data:, or file: schemes
// after stripping ASCII control characters and whitespace (which browsers ignore
// inside scheme prefixes).
func isUnsafeURLScheme(val string) bool {
	var cleaned strings.Builder
	cleaned.Grow(len(val))
	for i := 0; i < len(val); i++ {
		c := val[i]
		if c <= 0x20 || c == 0x7f {
			continue
		}
		cleaned.WriteByte(c)
	}
	s := strings.ToLower(cleaned.String())
	return strings.HasPrefix(s, "javascript:") ||
		strings.HasPrefix(s, "vbscript:") ||
		strings.HasPrefix(s, "data:") ||
		strings.HasPrefix(s, "file:")
}

func formatEncodedOpenTag(tag string, attrs []html.Attribute, constructType ConstructType) string {
	var b strings.Builder
	b.WriteByte('<')
	b.WriteString(tag)
	if len(attrs) > 0 {
		for _, a := range attrs {
			if a.Val == "" {
				if constructType&ConstructXHTML != 0 {
					b.WriteByte(' ')
					b.WriteString(a.Key)
					b.WriteString(`="`)
					b.WriteString(a.Key)
					b.WriteByte('"')
				} else {
					b.WriteByte(' ')
					b.WriteString(a.Key)
				}
				continue
			}
			b.WriteByte(' ')
			b.WriteString(a.Key)
			b.WriteString(`="`)
			b.WriteString(a.Val)
			b.WriteByte('"')
		}
	}
	b.WriteByte('>')
	return b.String()
}

// renderHTMLNode serialises a sanitised HTML DOM node matching PHP DOMDocument::saveHTML:
// HTML void elements are rendered without trailing slash (`<img ...>`, `<source ...>`),
// text nodes escape `&`, `<`, `>` (keeping `"` and `'` literal), and attribute values
// escape `&`, `"`, `<`, `>`.
func renderHTMLNode(buf *bytes.Buffer, n *html.Node, preserveEmptyP bool) {
	if n == nil {
		return
	}
	switch n.Type {
	case html.TextNode:
		writeEscapedHTMLText(buf, n.Data)
	case html.CommentNode:
		buf.WriteString("<!--")
		buf.WriteString(n.Data)
		buf.WriteString("-->")
	case html.ElementNode:
		tag := strings.ToLower(n.Data)
		// Drop empty <p></p> synthesized by HTML5 parser from stray </p> closing tags.
		if tag == "p" && !preserveEmptyP && len(n.Attr) == 0 && n.FirstChild == nil {
			return
		}
		buf.WriteByte('<')
		buf.WriteString(tag)
		for _, a := range n.Attr {
			buf.WriteByte(' ')
			if a.Namespace != "" {
				buf.WriteString(a.Namespace)
				buf.WriteByte(':')
			}
			buf.WriteString(a.Key)
			buf.WriteString(`="`)
			writeEscapedHTMLAttr(buf, a.Val)
			buf.WriteByte('"')
		}
		buf.WriteByte('>')
		if isHTML5VoidElement(tag) {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderHTMLNode(buf, c, preserveEmptyP)
		}
		buf.WriteString("</")
		buf.WriteString(tag)
		buf.WriteByte('>')
	case html.DocumentNode:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			renderHTMLNode(buf, c, preserveEmptyP)
		}
	}
}

func isHTML5VoidElement(tag string) bool {
	switch tag {
	case "area", "base", "br", "col", "embed", "hr", "img", "input", "keygen", "link", "meta", "param", "source", "track", "wbr":
		return true
	}
	return false
}

func writeEscapedHTMLText(buf *bytes.Buffer, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			buf.WriteString("&amp;")
		case '<':
			buf.WriteString("&lt;")
		case '>':
			buf.WriteString("&gt;")
		default:
			buf.WriteByte(s[i])
		}
	}
}

func writeEscapedHTMLAttr(buf *bytes.Buffer, s string) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			buf.WriteString("&amp;")
		case '"':
			buf.WriteString("&quot;")
		case '<':
			buf.WriteString("&lt;")
		case '>':
			buf.WriteString("&gt;")
		default:
			buf.WriteByte(s[i])
		}
	}
}
