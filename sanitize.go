// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"bytes"
	"encoding/base64"
	"io"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// Sanitizer cleans untrusted feed HTML, XHTML, text, base64, and IRI
// constructs following SimplePie's ruleset with hardened allowlist and XSS
// protections.
//
// PHP equivalent: SimplePie\Sanitize.
type Sanitizer struct {
	// RemoveDiv unwraps the outer <div> wrapper from HTML/XHTML constructs (default: true).
	RemoveDiv bool
	// EnforceAllowlist restricts surviving HTML elements to a positive allowlist
	// of passive HTML elements, dropping foreign namespaces (SVG, MathML) and
	// dangerous elements such as <link>, <template>, and <plaintext> (default: true).
	EnforceAllowlist bool
	// AllowedHTMLTags optionally overrides the passive HTML element allowlist
	// when EnforceAllowlist is true. Empty uses [DefaultAllowedHTMLTags].
	AllowedHTMLTags []string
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
	// data:, or file: schemes, removes iframe[srcdoc], and validates srcset URLs
	// (default: true for XSS hardening).
	BlockUnsafeURLSchemes bool
	// RenameAttributes lists attribute names to rename to `data-sanitized-<name>`.
	RenameAttributes []string
	// AddAttributes maps tag names to attributes added to matching elements.
	AddAttributes map[string]map[string]string
	// StripComments removes HTML comments when true (default: true for XSS hardening).
	StripComments bool
	// OutputEncoding is the target character encoding (default: "UTF-8").
	OutputEncoding string
	// ReplaceURLAttributes maps element names to URL attributes resolved against the base URL.
	ReplaceURLAttributes map[string][]string
	// HTTPSDomains lists domain suffixes forced from http:// to https://.
	HTTPSDomains []string
	// Limits bounds HTML input size, pre-flight token count, DOM node count, and nesting depth.
	Limits Limits
}

// DefaultAllowedHTMLTags returns a copy of the default positive allowlist of
// passive HTML elements permitted in sanitised feed content.
func DefaultAllowedHTMLTags() []string {
	return []string{
		"a", "abbr", "acronym", "address", "area", "article", "aside", "audio",
		"b", "bdi", "bdo", "big", "blockquote", "br", "caption", "cite", "code",
		"col", "colgroup", "data", "dd", "del", "details", "dfn", "div", "dl",
		"dt", "em", "figcaption", "figure", "footer", "h1", "h2", "h3", "h4",
		"h5", "h6", "header", "hgroup", "hr", "i", "img", "ins", "kbd", "li",
		"main", "map", "mark", "nav", "ol", "p", "picture", "pre", "q", "rp",
		"rt", "ruby", "s", "samp", "section", "small", "source", "span", "strike",
		"strong", "sub", "summary", "sup", "table", "tbody", "td", "tfoot", "th",
		"thead", "time", "tr", "track", "tt", "u", "ul", "var", "video", "wbr",
	}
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

// NewSanitizer returns a [*Sanitizer] configured with SimplePie's rules plus
// positive passive-HTML element allowlisting, comment stripping, event-handler
// stripping, and unsafe-URL-scheme blocking.
func NewSanitizer() *Sanitizer {
	return &Sanitizer{
		RemoveDiv:             true,
		EnforceAllowlist:      true,
		StripHTMLTags:         DefaultStripHTMLTags(),
		EncodeInsteadOfStrip:  false,
		StripAttributes:       DefaultStripAttributes(),
		StripAllEventHandlers: true,
		BlockUnsafeURLSchemes: true,
		RenameAttributes:      nil,
		AddAttributes:         DefaultAddAttributes(),
		StripComments:         true,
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
	cp.AllowedHTMLTags = slices.Clone(s.AllowedHTMLTags)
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
// against base. Unknown or base64-only constructs are HTML-escaped as text so
// active markup cannot bypass sanitisation.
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
		// Bound base64 input before decoding to avoid unbounded allocation.
		maxB64 := (limits.MaxHTMLInputBytes * 4 / 3) + 64
		if len(data) > maxB64 {
			data = data[:maxB64]
		}
		decoded, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(data, "\n", ""), "\r", ""))
		if err != nil {
			// Fallback to lenient decoding matching PHP base64_decode.
			if d2, err2 := base64.RawStdEncoding.DecodeString(strings.TrimRight(strings.TrimSpace(data), "=")); err2 == nil {
				data = string(d2)
			}
		} else {
			data = string(decoded)
		}
		// Never return raw unescaped decoded markup for base64-only constructs.
		if constructType&(ConstructHTML|ConstructXHTML|ConstructText|ConstructIRI) == 0 {
			constructType |= ConstructText
		}
	}

	// Any construct without an explicit HTML/XHTML/Text/IRI flag falls back to
	// escaped text so publisher-controlled MIME types cannot return raw HTML.
	if constructType&(ConstructHTML|ConstructXHTML|ConstructText|ConstructIRI) == 0 {
		constructType |= ConstructText
	}

	if constructType&(ConstructHTML|ConstructXHTML) != 0 {
		if len(data) > limits.MaxHTMLInputBytes {
			data = data[:limits.MaxHTMLInputBytes]
		}
		data = s.sanitizeHTML(data, constructType, base, limits)
	}

	if constructType&ConstructIRI != 0 {
		if s.BlockUnsafeURLSchemes && isUnsafeURLScheme(data) {
			data = ""
		} else {
			if abs, ok := AbsolutizeURL(data, base); ok {
				data = abs
			}
			if s.BlockUnsafeURLSchemes && isUnsafeURLScheme(data) {
				data = ""
			}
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

// preflightHTMLBudget runs a streaming html.Tokenizer pass over raw BEFORE
// html.Parse / html.ParseFragment allocates a full DOM tree, rejecting inputs
// that exceed limits.MaxHTMLNodes tokens, limits.MaxHTMLDepth nesting, or
// limits.MaxAttributesPerElement attributes on a single element.
// Self-closing non-void HTML tags count as open tags (matching HTML5 parsing),
// optional HTML5 implicit-close tags (such as repeated <li> or <p>) pop their
// matching sibling cleanly, and unmatched end tags never decrement depth below
// the open stack.
func preflightHTMLBudget(raw []byte, limits Limits) bool {
	z := html.NewTokenizer(bytes.NewReader(raw))
	tokens := 0
	var openStack []string
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return z.Err() == io.EOF
		}
		tokens++
		if tokens > limits.MaxHTMLNodes {
			return false
		}
		switch tt {
		case html.StartTagToken, html.SelfClosingTagToken:
			tn, hasAttr := z.TagName()
			tag := strings.ToLower(string(tn))
			if !isHTML5VoidElement(tag) {
				// Auto-close common HTML5 optional-end-tag siblings so flat lists
				// like <ul><li>a<li>b...</ul> don't trip depth bounds.
				if isOptionalSiblingCloseTag(tag) && len(openStack) > 0 && openStack[len(openStack)-1] == tag {
					openStack = openStack[:len(openStack)-1]
				}
				openStack = append(openStack, tag)
				if len(openStack) > limits.MaxHTMLDepth {
					return false
				}
			}
			if hasAttr {
				attrs := 0
				for {
					_, _, more := z.TagAttr()
					attrs++
					if attrs > limits.MaxAttributesPerElement {
						return false
					}
					if !more {
						break
					}
				}
			}
		case html.EndTagToken:
			tn, _ := z.TagName()
			tag := strings.ToLower(string(tn))
			// Only pop when a matching open tag exists on the stack, so stray
			// unmatched end tags cannot artificially hide deep nesting.
			for i := len(openStack) - 1; i >= 0; i-- {
				if openStack[i] == tag {
					openStack = openStack[:i]
					break
				}
			}
		}
	}
}

func isOptionalSiblingCloseTag(tag string) bool {
	switch tag {
	case "li", "p", "dt", "dd", "tr", "td", "th", "option":
		return true
	}
	return false
}

// prepareFragment compensates for tokens lost during HTML5 tree construction.
// Keep raw-text contents and attributes untouched. The result still goes
// through the normal fragment parser and all sanitizer rules.
func prepareFragment(input string, keepComments bool) string {
	z := html.NewTokenizer(strings.NewReader(input))
	var b strings.Builder
	start, offset := 0, 0
	var caption, pre bool
	for {
		kind := z.Next()
		if kind == html.ErrorToken {
			break
		}
		raw := z.Raw()
		end := offset + len(raw)
		switch kind {
		case html.CommentToken:
			if keepComments && bytes.HasPrefix(raw, []byte("<!--")) && bytes.IndexByte(raw, '&') >= 0 {
				b.WriteString(input[start:offset])
				b.WriteString(strings.ReplaceAll(input[offset:end], "&", "&amp;"))
				start = end
			}
			pre = false
		case html.StartTagToken, html.SelfClosingTagToken, html.EndTagToken:
			name, _ := z.TagName()
			open := kind != html.EndTagToken
			switch string(name) {
			case "pre", "listing":
				pre = open
			case "caption":
				caption = open
			case "td", "th", "tr", "tbody", "thead", "tfoot", "table", "colgroup", "col":
				if caption && open && string(name) == "th" {
					b.WriteString(input[start:offset])
					b.WriteString("</caption>")
					start = offset
				}
				caption = false
				if string(name) == "table" {
					pre = false
				}
			default:
				pre = false
			}
		default:
			if pre && kind == html.TextToken && (raw[0] == '\n' || raw[0] == '\r') {
				b.WriteString(input[start:offset])
				b.WriteByte('\n')
				start = offset
			}
			pre = false
		}
		offset = end
	}
	if b.Len() == 0 {
		return input
	}
	b.WriteString(input[start:])
	return b.String()
}

func (s *Sanitizer) sanitizeHTML(raw string, constructType ConstructType, base string, limits Limits) string {
	cleaned := reStripHTMLDoc.ReplaceAllString(raw, "")
	isXHTML := constructType&ConstructXHTML != 0 && constructType&ConstructHTML == 0
	wrapped := cleaned
	if !isXHTML {
		wrapped = "<div>" + cleaned + "</div>"
	}

	// Enforce token/depth/attribute budgets BEFORE html.ParseFragment allocates a DOM tree.
	if !preflightHTMLBudget([]byte(wrapped), limits) {
		return ""
	}

	// Parse inside a <body> context using HTML5 parser.
	bodyCtx := &html.Node{
		Type:     html.ElementNode,
		DataAtom: atom.Body,
		Data:     "body",
	}
	nodes, err := html.ParseFragment(strings.NewReader(prepareFragment(wrapped, !s.StripComments)), bodyCtx)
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
	allowedTagSet := s.buildAllowedTagSet(stripTagSet)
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
	s.walkAndSanitize(container, 0, &nodeCount, limits, constructType, base, stripTagSet, allowedTagSet, stripAttrSet, renameAttrSet)

	// Unwrap or preserve the synthetic outer <div> at the DOM level.
	renderRoot := container
	if container.FirstChild != nil &&
		container.FirstChild.Type == html.ElementNode &&
		strings.EqualFold(container.FirstChild.Data, "div") &&
		container.FirstChild.NextSibling == nil {
		if s.RemoveDiv {
			renderRoot = container.FirstChild
		} else {
			container.FirstChild.Attr = nil
		}
	}

	hadEmptyP := strings.Contains(strings.ToLower(cleaned), "<p></p>")
	var buf bytes.Buffer
	for c := renderRoot.FirstChild; c != nil; c = c.NextSibling {
		renderHTMLNode(&buf, c, hadEmptyP)
	}

	return strings.TrimSpace(buf.String())
}

func (s *Sanitizer) buildAllowedTagSet(stripTags map[string]struct{}) map[string]struct{} {
	if !s.EnforceAllowlist {
		return nil
	}
	baseList := s.AllowedHTMLTags
	if len(baseList) == 0 {
		baseList = DefaultAllowedHTMLTags()
	}
	allowed := make(map[string]struct{}, len(baseList)+len(s.AddAttributes))
	for _, t := range baseList {
		t = strings.ToLower(strings.TrimSpace(t))
		if t != "" && !isAlwaysDropSubtreeTag(t) {
			allowed[t] = struct{}{}
		}
	}
	// If a caller explicitly removed a non-foreign tag from StripHTMLTags and
	// configured AddAttributes for it (e.g. sandboxed <iframe>), admit it.
	for tag := range s.AddAttributes {
		t := strings.ToLower(strings.TrimSpace(tag))
		if t == "" || isAlwaysDropSubtreeTag(t) {
			continue
		}
		if _, stripped := stripTags[t]; !stripped {
			allowed[t] = struct{}{}
		}
	}
	return allowed
}

// isAlwaysDropSubtreeTag lists foreign-content roots and raw-text/active HTML
// elements whose entire subtrees are dropped when EnforceAllowlist is active.
func isAlwaysDropSubtreeTag(tag string) bool {
	switch tag {
	case "svg", "math", "script", "style", "template", "plaintext",
		"xmp", "noembed", "noframes", "title", "textarea", "noscript",
		"link", "base", "meta", "object", "embed", "applet", "param",
		"frame", "frameset":
		return true
	}
	return false
}

func (s *Sanitizer) walkAndSanitize(
	parent *html.Node,
	depth int,
	nodeCount *int,
	limits Limits,
	constructType ConstructType,
	base string,
	stripTags map[string]struct{},
	allowedTags map[string]struct{},
	stripAttrs map[string]struct{},
	renameAttrs map[string]struct{},
) {
	if depth > limits.MaxHTMLDepth {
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
			if _, strip := stripTags["doctype"]; strip || s.EnforceAllowlist {
				parent.RemoveChild(child)
			}
			child = next
			continue

		case html.ElementNode:
			tag := strings.ToLower(child.Data)

			// Always drop foreign-namespace elements (SVG, MathML) completely.
			if s.EnforceAllowlist && (child.Namespace != "" || tag == "svg" || tag == "math") {
				parent.RemoveChild(child)
				child = next
				continue
			}

			if _, shouldStrip := stripTags[tag]; shouldStrip {
				if !s.EncodeInsteadOfStrip && (tag == "script" || tag == "style" || (s.EnforceAllowlist && isAlwaysDropSubtreeTag(tag))) {
					parent.RemoveChild(child)
					child = next
					continue
				}
				// First sanitize children before unwrapping so nested dangerous elements are removed.
				s.walkAndSanitize(child, depth+1, nodeCount, limits, constructType, base, stripTags, allowedTags, stripAttrs, renameAttrs)

				if s.EncodeInsteadOfStrip && tag != "script" && tag != "style" {
					openText := formatEncodedOpenTag(tag, child.Attr, constructType)
					parent.InsertBefore(&html.Node{Type: html.TextNode, Data: openText}, child)
				}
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

			if s.EnforceAllowlist {
				if isAlwaysDropSubtreeTag(tag) {
					parent.RemoveChild(child)
					child = next
					continue
				}
				if _, ok := allowedTags[tag]; !ok {
					// Unknown non-active element: sanitize and unwrap its safe children.
					s.walkAndSanitize(child, depth+1, nodeCount, limits, constructType, base, stripTags, allowedTags, stripAttrs, renameAttrs)
					for gc := child.FirstChild; gc != nil; {
						gcNext := gc.NextSibling
						child.RemoveChild(gc)
						parent.InsertBefore(gc, child)
						gc = gcNext
					}
					parent.RemoveChild(child)
					child = next
					continue
				}
			}

			// Rename, strip, add, and rewrite attributes on surviving elements.
			s.sanitizeElementAttrs(child, tag, base, stripTags, stripAttrs, renameAttrs)
			s.walkAndSanitize(child, depth+1, nodeCount, limits, constructType, base, stripTags, allowedTags, stripAttrs, renameAttrs)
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
		// Drop namespaced attributes (e.g., xlink:href) under allowlist hardening.
		if s.EnforceAllowlist && a.Namespace != "" {
			continue
		}
		key := strings.ToLower(a.Key)
		if !isSafeHTMLAttrName(key) {
			continue
		}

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
		if s.BlockUnsafeURLSchemes {
			if key == "srcdoc" || key == "ping" || key == "formaction" || key == "action" {
				continue
			}
			if key == "srcset" || key == "imagesrcset" {
				if sanitizedSrcset, ok := sanitizeSrcset(a.Val, base, s); ok {
					a.Val = sanitizedSrcset
				} else {
					continue
				}
			}
		}

		// Resolve relative URLs and apply HTTPS domain upgrades.
		if !tagIsStripped && isURLAttr(key, urlAttrsForTag) {
			if s.BlockUnsafeURLSchemes && isUnsafeURLScheme(a.Val) {
				continue
			}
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

func isSafeHTMLAttrName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

const maxSrcsetCandidates = 32

func sanitizeSrcset(val, base string, s *Sanitizer) (string, bool) {
	if len(val) > maxAbsolutizedURLLength*2 {
		return "", false
	}
	var out strings.Builder
	count := 0
	rem := val
	for len(rem) > 0 {
		var part string
		if idx := strings.IndexByte(rem, ','); idx >= 0 {
			part = rem[:idx]
			rem = rem[idx+1:]
		} else {
			part = rem
			rem = ""
		}
		fields := strings.Fields(strings.TrimSpace(part))
		if len(fields) == 0 {
			continue
		}
		count++
		if count > maxSrcsetCandidates {
			return "", false
		}
		rawURL := fields[0]
		if isUnsafeURLScheme(rawURL) {
			return "", false
		}
		if abs, ok := AbsolutizeURL(rawURL, base); ok {
			if isUnsafeURLScheme(abs) {
				return "", false
			}
			fields[0] = s.HTTPSURL(abs)
		}
		entry := strings.Join(fields, " ")
		extra := len(entry)
		if out.Len() > 0 {
			extra += 2
		}
		if out.Len()+extra > maxAbsolutizedURLLength {
			return "", false
		}
		if out.Len() > 0 {
			out.WriteString(", ")
		}
		out.WriteString(entry)
	}
	if out.Len() == 0 {
		return "", false
	}
	return out.String(), true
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
	return len(key) >= 3 && key[0] == 'o' && key[1] == 'n'
}

func isAnyURLBearingAttr(key string) bool {
	switch key {
	case "href", "src", "action", "formaction", "cite", "longdesc", "poster", "data", "xlink:href", "background", "ping", "dynsrc", "lowsrc", "icon", "manifest", "archive", "codebase":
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

// isSafeCommentData reports whether comment data contains no sequences (`--`,
// `<`, `>`) or leading/trailing `-`/`!` characters that could prematurely close
// or mutate an HTML comment on reparse.
func isSafeCommentData(data string) bool {
	if strings.Contains(data, "--") || strings.ContainsAny(data, "<>") {
		return false
	}
	if strings.HasPrefix(data, ">") || strings.HasPrefix(data, "->") || strings.HasSuffix(data, "-") || strings.HasSuffix(data, "<!-") {
		return false
	}
	return true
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
		// Drop any comment whose content could form a comment terminator or HTML
		// markup on reparse (even when StripComments=false).
		if !isSafeCommentData(n.Data) {
			return
		}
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
