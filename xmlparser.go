// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"regexp"
	"strings"
)

var (
	reSimpleDoctype = regexp.MustCompile(`(?is)^\s*<!DOCTYPE\s+[^>\[\]]*>\s*`)
	reAnyDoctype    = regexp.MustCompile(`(?is)<!DOCTYPE\b`)
	reEntityDecl    = regexp.MustCompile(`(?is)<!ENTITY\b`)
)

// parseXML parses UTF-8 XML bytes into SimplePie's hierarchical Element tree
// without external entity resolution or DTD expansion, enforcing all Limits.
//
// PHP equivalent: SimplePie\Parser::parse().
func parseXML(utf8Data []byte, limits Limits) (*Element, error) {
	limits = limits.withDefaults()
	if len(utf8Data) > limits.MaxDocumentBytes {
		return nil, &Error{
			Kind:    ErrLimitExceeded,
			Op:      "parse",
			Message: fmt.Sprintf("XML document size %d exceeds maximum %d bytes", len(utf8Data), limits.MaxDocumentBytes),
		}
	}

	// Strip BOMs if still present after decoding.
	data := stripBOM(utf8Data)

	// Tolerate leading whitespace before XML declaration or root element.
	data = bytes.TrimLeft(data, "\x09\x0A\x0D\x20")
	if len(data) == 0 {
		return nil, &Error{Kind: ErrEmptyBody, Op: "parse", Message: "empty XML document"}
	}

	// Parse and rewrite XML declaration to UTF-8 (matching SimplePie\Parser::parse).
	if bytes.HasPrefix(data, []byte("<?xml")) && len(data) > 5 && isXMLWhitespace(data[5]) {
		end := bytes.Index(data, []byte("?>"))
		if end < 0 {
			return nil, &Error{Kind: ErrInvalidXML, Op: "parse", Message: "unterminated XML declaration"}
		}
		decl, ok := ParseXMLDeclaration(string(data[5:end]))
		if !ok {
			return nil, &Error{Kind: ErrInvalidXML, Op: "parse", Message: "invalid XML declaration"}
		}
		rest := data[end+2:]
		rest, err := sanitizeDoctypeProlog(rest)
		if err != nil {
			return nil, err
		}
		standalone := "no"
		if decl.Standalone {
			standalone = "yes"
		}
		var rebuilt bytes.Buffer
		rebuilt.Grow(len(rest) + 64)
		rebuilt.WriteString(`<?xml version="`)
		rebuilt.WriteString(decl.Version)
		rebuilt.WriteString(`" encoding="UTF-8" standalone="`)
		rebuilt.WriteString(standalone)
		rebuilt.WriteString("\"?>\n")
		rebuilt.Write(rest)
		data = rebuilt.Bytes()
	} else {
		var err error
		data, err = sanitizeDoctypeProlog(data)
		if err != nil {
			return nil, err
		}
	}

	// Pre-flight start-tag byte length cap BEFORE encoding/xml allocates large attribute slices.
	if err := preScanXMLStartTagBounds(data, limits.MaxStartTagBytes); err != nil {
		return nil, err
	}

	// Guard against entity declarations anywhere outside CDATA/comments in prolog.
	// sanitizeDoctypeProlog already rejects <!ENTITY in DOCTYPE; check once more in case of malformed prolog.

	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = true
	dec.Entity = html4Entities
	dec.CharsetReader = func(charset string, input io.Reader) (io.Reader, error) {
		return input, nil
	}

	root := &Element{
		Child: make(map[string]map[string][]*Element),
	}

	type frame struct {
		elem            *Element
		ns              string
		local           string
		xmlBase         string
		xmlBaseExplicit bool
		xmlLang         string
		dataBuf         *strings.Builder
	}

	stack := []frame{{elem: root}}
	// The namespaces of the document, and the names as they are written of the open elements.
	namespaces := newXMLNamespaces()
	var openNames []xml.Name
	xhtmlDepth := -1
	totalElements := 0
	itemCount := 0
	decodedBytes := 0
	maxDecodedBytes := limits.MaxDocumentBytes * 2
	if maxDecodedBytes < limits.MaxDocumentBytes {
		maxDecodedBytes = limits.MaxDocumentBytes
	}
	var xhtmlBuf strings.Builder

	// The decoder only splits the document into tokens: the port keeps the namespace declarations
	// itself, and matches every closing tag with its opening tag. encoding/xml leaves a prefix that
	// is not declared in place of the namespace and accepts declarations XML forbids, where PHP's
	// parser refuses the feed.
	for {
		tok, err := dec.RawToken()
		if err == io.EOF {
			break
		}
		if err != nil {
			line := 0
			if syn, ok := err.(*xml.SyntaxError); ok {
				line = syn.Line
			}
			return nil, &Error{
				Kind:    ErrInvalidXML,
				Op:      "parse",
				Line:    line,
				Message: err.Error(),
				Err:     err,
			}
		}

		switch t := tok.(type) {
		case xml.Directive:
			// Reject any <!ENTITY or DOCTYPE directive that slipped past prolog check.
			if reEntityDecl.Match(t) {
				return nil, &Error{
					Kind:    ErrInvalidXML,
					Op:      "parse",
					Message: "XML entity declarations are forbidden",
				}
			}
		case xml.StartElement:
			totalElements++
			if totalElements > limits.MaxTotalElements {
				return nil, &Error{
					Kind:    ErrLimitExceeded,
					Op:      "parse",
					Message: fmt.Sprintf("XML element count exceeds limit of %d", limits.MaxTotalElements),
				}
			}
			if len(stack) > limits.MaxNestingDepth {
				return nil, &Error{
					Kind:    ErrLimitExceeded,
					Op:      "parse",
					Message: fmt.Sprintf("XML nesting depth exceeds limit of %d", limits.MaxNestingDepth),
				}
			}
			if len(t.Attr) > limits.MaxAttributesPerElement {
				return nil, &Error{
					Kind:    ErrLimitExceeded,
					Op:      "parse",
					Message: fmt.Sprintf("XML attribute count %d exceeds limit of %d", len(t.Attr), limits.MaxAttributesPerElement),
				}
			}

			if err := validateXMLName(t.Name); err != nil {
				return nil, err
			}
			for _, a := range t.Attr {
				if err := validateXMLName(a.Name); err != nil {
					return nil, err
				}
			}

			local := t.Name.Local

			// The declarations of the element are in scope over its whole start tag: for its name
			// and for every attribute, whatever their order.
			if err := namespaces.startElement(t); err != nil {
				return nil, err
			}
			elementNS, err := namespaces.namespaceOf(t.Name.Space)
			if err != nil {
				return nil, err
			}
			ns := normalizeNamespace(namespaces.name(elementNS))

			// Skip xmlns declarations, while rejecting duplicate xmlns declarations and duplicate
			// expanded attribute names.
			attribs := make(map[string]map[string]string)
			seenXmlns := make(map[string]struct{})
			for _, a := range t.Attr {
				if isNamespaceDeclaration(a.Name) {
					xmlnsKey := a.Name.Space + ":" + a.Name.Local
					if _, dup := seenXmlns[xmlnsKey]; dup {
						return nil, &Error{
							Kind:    ErrInvalidXML,
							Op:      "parse",
							Message: fmt.Sprintf("duplicate namespace declaration %q on element <%s>", a.Name.Local, local),
						}
					}
					seenXmlns[xmlnsKey] = struct{}{}
					continue
				}
				// An attribute with a prefix is in that namespace; one without is in none.
				ans := ""
				if a.Name.Space != "" {
					attrNS, err := namespaces.namespaceOf(a.Name.Space)
					if err != nil {
						return nil, err
					}
					ans = normalizeAttrNamespace(namespaces.name(attrNS))
				}
				// The name of the namespace counts towards the budget for every attribute in it,
				// before the name is used as a map key.
				decodedBytes += len(ans) + len(a.Name.Local) + len(a.Value)
				if decodedBytes > maxDecodedBytes {
					return nil, &Error{
						Kind:    ErrLimitExceeded,
						Op:      "parse",
						Message: fmt.Sprintf("decoded XML content exceeds budget of %d bytes", maxDecodedBytes),
					}
				}
				if attribs[ans] == nil {
					attribs[ans] = make(map[string]string)
				}
				if _, dup := attribs[ans][a.Name.Local]; dup {
					return nil, &Error{
						Kind:    ErrInvalidXML,
						Op:      "parse",
						Message: fmt.Sprintf("duplicate attribute %q on element <%s>", a.Name.Local, local),
					}
				}
				attribs[ans][a.Name.Local] = a.Value
			}

			parent := &stack[len(stack)-1]
			xmlBase := parent.xmlBase
			xmlBaseExplicit := parent.xmlBaseExplicit
			if baseAttr, ok := attribs[NamespaceXML]["base"]; ok {
				if resolved, ok := AbsolutizeURL(baseAttr, parent.xmlBase); ok {
					xmlBase = resolved
					xmlBaseExplicit = true
				}
			}
			xmlLang := parent.xmlLang
			if langAttr, ok := attribs[NamespaceXML]["lang"]; ok {
				xmlLang = langAttr
			}

			if xhtmlDepth >= 0 {
				xhtmlDepth++
				if ns == NamespaceXHTML {
					startLen := xhtmlBuf.Len()
					xhtmlBuf.WriteByte('<')
					xhtmlBuf.WriteString(local)
					// Iterate t.Attr in document order using each accepted attribute's own value directly.
					for _, a := range t.Attr {
						if a.Name.Space == "" && a.Name.Local != "xmlns" {
							escaped := escapeCompat(a.Value)
							if xhtmlBuf.Len()+len(a.Name.Local)+len(escaped)+4 > limits.MaxHTMLInputBytes {
								return nil, &Error{
									Kind:    ErrLimitExceeded,
									Op:      "parse",
									Message: fmt.Sprintf("XHTML construct size exceeds limit of %d bytes", limits.MaxHTMLInputBytes),
								}
							}
							xhtmlBuf.WriteByte(' ')
							xhtmlBuf.WriteString(a.Name.Local)
							xhtmlBuf.WriteString(`="`)
							xhtmlBuf.WriteString(escaped)
							xhtmlBuf.WriteByte('"')
						}
					}
					xhtmlBuf.WriteByte('>')
					decodedBytes += xhtmlBuf.Len() - startLen
					if xhtmlBuf.Len() > limits.MaxHTMLInputBytes || decodedBytes > maxDecodedBytes {
						return nil, &Error{
							Kind:    ErrLimitExceeded,
							Op:      "parse",
							Message: fmt.Sprintf("XHTML construct size exceeds limit of %d bytes", limits.MaxHTMLInputBytes),
						}
					}
				}
				stack = append(stack, frame{
					elem:            parent.elem,
					ns:              ns,
					local:           local,
					xmlBase:         xmlBase,
					xmlBaseExplicit: xmlBaseExplicit,
					xmlLang:         xmlLang,
				})
				openNames = append(openNames, t.Name)
				namespaces.elementOpened()
				continue
			}

			// The names of the element count towards the budget before its namespace is used as a
			// map key, once for the element.
			decodedBytes += len(ns) + len(local)
			if decodedBytes > maxDecodedBytes {
				return nil, &Error{
					Kind:    ErrLimitExceeded,
					Op:      "parse",
					Message: fmt.Sprintf("decoded XML content exceeds budget of %d bytes", maxDecodedBytes),
				}
			}

			// Enforce MaxItems when entering feed entries/items.
			if isItemElement(ns, local) {
				itemCount++
				if itemCount > limits.MaxItems {
					return nil, &Error{
						Kind:    ErrLimitExceeded,
						Op:      "parse",
						Message: fmt.Sprintf("feed item count exceeds limit of %d", limits.MaxItems),
					}
				}
			}

			child := &Element{
				Attribs:         attribs,
				XMLBase:         xmlBase,
				XMLBaseExplicit: xmlBaseExplicit,
				XMLLang:         xmlLang,
			}
			if parent.elem.Child == nil {
				parent.elem.Child = make(map[string]map[string][]*Element)
			}
			if parent.elem.Child[ns] == nil {
				parent.elem.Child[ns] = make(map[string][]*Element)
			}
			parent.elem.Child[ns][local] = append(parent.elem.Child[ns][local], child)

			stack = append(stack, frame{
				elem:            child,
				ns:              ns,
				local:           local,
				xmlBase:         xmlBase,
				xmlBaseExplicit: xmlBaseExplicit,
				xmlLang:         xmlLang,
			})
			openNames = append(openNames, t.Name)
			namespaces.elementOpened()

			if startsXHTMLConstruct(ns, local, attribs) {
				xhtmlDepth = 0
				xhtmlBuf.Reset()
			}

		case xml.CharData:
			if len(stack) <= 1 {
				continue
			}
			text := string(t)
			if xhtmlDepth >= 0 {
				escaped := html.EscapeString(text)
				if xhtmlBuf.Len()+len(escaped) > limits.MaxHTMLInputBytes || decodedBytes+len(escaped) > maxDecodedBytes {
					return nil, &Error{
						Kind:    ErrLimitExceeded,
						Op:      "parse",
						Message: fmt.Sprintf("XHTML construct size exceeds limit of %d bytes", limits.MaxHTMLInputBytes),
					}
				}
				xhtmlBuf.WriteString(escaped)
				decodedBytes += len(escaped)
			} else {
				top := &stack[len(stack)-1]
				if top.dataBuf == nil && top.elem.Data == "" && isXMLOnlyWhitespace(text) {
					continue
				}
				if decodedBytes+len(text) > maxDecodedBytes {
					return nil, &Error{
						Kind:    ErrLimitExceeded,
						Op:      "parse",
						Message: fmt.Sprintf("decoded XML content exceeds budget of %d bytes", maxDecodedBytes),
					}
				}
				if top.dataBuf == nil {
					top.dataBuf = &strings.Builder{}
				}
				top.dataBuf.WriteString(text)
				decodedBytes += len(text)
			}

		case xml.EndElement:
			if err := validateXMLName(t.Name); err != nil {
				return nil, err
			}
			// A closing tag repeats the name of its opening tag as it is written.
			if len(openNames) == 0 {
				return nil, invalidXML(fmt.Sprintf(xmlUnexpectedEnd, writtenName(t.Name)))
			}
			open := len(openNames) - 1
			if openNames[open].Space != t.Name.Space || openNames[open].Local != t.Name.Local {
				return nil, invalidXML(fmt.Sprintf(xmlClosedBy, writtenName(openNames[open]), writtenName(t.Name)))
			}
			openNames = openNames[:open]
			namespaces.elementClosed()
			if len(stack) <= 1 {
				continue
			}
			top := &stack[len(stack)-1]
			if xhtmlDepth >= 0 {
				xhtmlDepth--
				if top.ns == NamespaceXHTML && !isHTMLVoidTag(top.local) {
					closeTagLen := len(top.local) + 3
					if xhtmlBuf.Len()+closeTagLen > limits.MaxHTMLInputBytes || decodedBytes+closeTagLen > maxDecodedBytes {
						return nil, &Error{
							Kind:    ErrLimitExceeded,
							Op:      "parse",
							Message: fmt.Sprintf("XHTML construct size exceeds limit of %d bytes", limits.MaxHTMLInputBytes),
						}
					}
					xhtmlBuf.WriteString("</")
					xhtmlBuf.WriteString(top.local)
					xhtmlBuf.WriteByte('>')
					decodedBytes += closeTagLen
				}
				if xhtmlDepth == -1 {
					if top.dataBuf != nil {
						top.dataBuf.WriteString(xhtmlBuf.String())
						top.elem.Data = top.dataBuf.String()
					} else {
						top.elem.Data = xhtmlBuf.String()
					}
					xhtmlBuf.Reset()
				}
			} else if top.dataBuf != nil {
				if top.elem.Data == "" {
					top.elem.Data = top.dataBuf.String()
				} else {
					top.elem.Data += top.dataBuf.String()
				}
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(openNames) > 0 {
		return nil, invalidXML(xmlUnclosed)
	}

	return root, nil
}

// preScanXMLStartTagBounds verifies that no XML start tag exceeds maxTagBytes
// before encoding/xml parses and allocates attribute slices.
func preScanXMLStartTagBounds(data []byte, maxTagBytes int) error {
	if maxTagBytes <= 0 {
		return nil
	}
	n := len(data)
	for i := 0; i < n; i++ {
		if data[i] != '<' {
			continue
		}
		// Skip CDATA sections, comments, processing instructions, declarations, and end tags.
		if bytes.HasPrefix(data[i:], []byte("<![CDATA[")) {
			end := bytes.Index(data[i+9:], []byte("]]>"))
			if end < 0 {
				return nil
			}
			i += 9 + end + 2
			continue
		}
		if bytes.HasPrefix(data[i:], []byte("<!--")) {
			end := bytes.Index(data[i+4:], []byte("-->"))
			if end < 0 {
				return nil
			}
			i += 4 + end + 2
			continue
		}
		if i+1 < n && data[i+1] == '?' {
			end := bytes.Index(data[i+2:], []byte("?>"))
			if end < 0 {
				return nil
			}
			i += 2 + end + 1
			continue
		}
		if i+1 < n && (data[i+1] == '!' || data[i+1] == '/') {
			end := bytes.IndexByte(data[i+2:], '>')
			if end < 0 {
				return nil
			}
			i += 2 + end
			continue
		}
		// Scan to matching '>' outside attribute quotes.
		var quote byte
		limit := i + maxTagBytes
		if limit > n {
			limit = n
		}
		closed := false
		for j := i + 1; j < limit; j++ {
			b := data[j]
			if quote != 0 {
				if b == quote {
					quote = 0
				}
				continue
			}
			if b == '"' || b == '\'' {
				quote = b
				continue
			}
			if b == '>' {
				i = j
				closed = true
				break
			}
		}
		if !closed && limit < n {
			return &Error{
				Kind:    ErrLimitExceeded,
				Op:      "parse",
				Message: fmt.Sprintf("XML start tag exceeds limit of %d bytes", maxTagBytes),
			}
		}
	}
	return nil
}

func stripBOM(data []byte) []byte {
	switch {
	case bytes.HasPrefix(data, []byte{0x00, 0x00, 0xFE, 0xFF}):
		return data[4:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0x00, 0x00}):
		return data[4:]
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return data[2:]
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return data[2:]
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return data[3:]
	default:
		return data
	}
}

// sanitizeDoctypeProlog strips simple DOCTYPE headers (without internal subsets)
// and rejects DOCTYPE internal subsets that declare entities (XXE/Billion Laughs).
func sanitizeDoctypeProlog(data []byte) ([]byte, error) {
	trimmed := bytes.TrimLeft(data, "\x09\x0A\x0D\x20")
	if !reAnyDoctype.Match(trimmed) {
		return data, nil
	}
	// Strip benign DOCTYPE without internal subset (e.g., RSS 0.91 Netscape).
	if loc := reSimpleDoctype.FindIndex(trimmed); loc != nil && loc[0] == 0 {
		return trimmed[loc[1]:], nil
	}
	// If DOCTYPE appears at the start with an internal subset `[...]`, reject <!ENTITY.
	if bytes.HasPrefix(bytes.ToUpper(trimmed), []byte("<!DOCTYPE")) {
		if reEntityDecl.Match(trimmed) {
			return nil, &Error{
				Kind:    ErrInvalidXML,
				Op:      "parse",
				Message: "DOCTYPE internal entity declarations are forbidden",
			}
		}
		// Strip the DOCTYPE [...] > block safely so Go's xml.Decoder never processes DTDs.
		if end := findDoctypeEnd(trimmed); end > 0 {
			return trimmed[end:], nil
		}
		return nil, &Error{
			Kind:    ErrInvalidXML,
			Op:      "parse",
			Message: "unterminated DOCTYPE declaration",
		}
	}
	return data, nil
}

func findDoctypeEnd(b []byte) int {
	inBracket := false
	var quote byte
	for i := 0; i < len(b); i++ {
		c := b[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		if c == '"' || c == '\'' {
			quote = c
			continue
		}
		if c == '[' {
			inBracket = true
			continue
		}
		if c == ']' && inBracket {
			inBracket = false
			continue
		}
		if c == '>' && !inBracket {
			return i + 1
		}
	}
	return -1
}

func isXMLWhitespace(b byte) bool {
	return b == 0x09 || b == 0x0A || b == 0x0D || b == 0x20
}

func isXMLOnlyWhitespace(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isXMLWhitespace(s[i]) {
			return false
		}
	}
	return true
}

func normalizeNamespace(ns string) string {
	if strings.EqualFold(ns, NamespaceITunes) {
		return NamespaceITunes
	}
	switch ns {
	case NamespaceMediaRSSWrong,
		NamespaceMediaRSSWrong2,
		NamespaceMediaRSSWrong3,
		NamespaceMediaRSSWrong4,
		NamespaceMediaRSSWrong5:
		return NamespaceMediaRSS
	}
	return ns
}

func normalizeAttrNamespace(ns string) string {
	if ns == "xml" || ns == NamespaceXML {
		return NamespaceXML
	}
	return normalizeNamespace(ns)
}

func isItemElement(ns, local string) bool {
	if local == "entry" && (ns == NamespaceAtom10 || ns == NamespaceAtom03) {
		return true
	}
	if local == "item" && (ns == NamespaceRSS20 || ns == NamespaceRSS10 || ns == NamespaceRSS090) {
		return true
	}
	return false
}

func startsXHTMLConstruct(ns, local string, attribs map[string]map[string]string) bool {
	unns := attribs[""]
	switch ns {
	case NamespaceAtom03:
		switch local {
		case "title", "tagline", "copyright", "info", "summary", "content":
			return unns["mode"] == "xml"
		}
	case NamespaceAtom10:
		switch local {
		case "rights", "subtitle", "summary", "info", "title", "content":
			return unns["type"] == "xhtml"
		}
	case NamespaceRSS20, NamespaceRSS090, NamespaceRSS10:
		return local == "title"
	}
	return false
}

func isHTMLVoidTag(tag string) bool {
	switch tag {
	case "area", "base", "basefont", "br", "col", "frame", "hr", "img", "input", "isindex", "link", "meta", "param":
		return true
	}
	return false
}

// escapeCompat matches PHP's htmlspecialchars(..., ENT_COMPAT, 'UTF-8'):
// escapes &, ", <, > (but leaves single quotes ' untouched).
func escapeCompat(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '&':
			b.WriteString("&amp;")
		case '"':
			b.WriteString("&quot;")
		case '<':
			b.WriteString("&lt;")
		case '>':
			b.WriteString("&gt;")
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// html4Entities is SimplePie's exact static table of 252 HTML4 named entities
// from Parser::declare_html_entities(). Used directly with encoding/xml.Decoder.Entity
// so entities resolve in a single non-recursive pass with no DTD expansion.
var html4Entities = map[string]string{
	"nbsp": "\u00A0", "iexcl": "\u00A1", "cent": "\u00A2", "pound": "\u00A3",
	"curren": "\u00A4", "yen": "\u00A5", "brvbar": "\u00A6", "sect": "\u00A7",
	"uml": "\u00A8", "copy": "\u00A9", "ordf": "\u00AA", "laquo": "\u00AB",
	"not": "\u00AC", "shy": "\u00AD", "reg": "\u00AE", "macr": "\u00AF",
	"deg": "\u00B0", "plusmn": "\u00B1", "sup2": "\u00B2", "sup3": "\u00B3",
	"acute": "\u00B4", "micro": "\u00B5", "para": "\u00B6", "middot": "\u00B7",
	"cedil": "\u00B8", "sup1": "\u00B9", "ordm": "\u00BA", "raquo": "\u00BB",
	"frac14": "\u00BC", "frac12": "\u00BD", "frac34": "\u00BE", "iquest": "\u00BF",
	"Agrave": "\u00C0", "Aacute": "\u00C1", "Acirc": "\u00C2", "Atilde": "\u00C3",
	"Auml": "\u00C4", "Aring": "\u00C5", "AElig": "\u00C6", "Ccedil": "\u00C7",
	"Egrave": "\u00C8", "Eacute": "\u00C9", "Ecirc": "\u00CA", "Euml": "\u00CB",
	"Igrave": "\u00CC", "Iacute": "\u00CD", "Icirc": "\u00CE", "Iuml": "\u00CF",
	"ETH": "\u00D0", "Ntilde": "\u00D1", "Ograve": "\u00D2", "Oacute": "\u00D3",
	"Ocirc": "\u00D4", "Otilde": "\u00D5", "Ouml": "\u00D6", "times": "\u00D7",
	"Oslash": "\u00D8", "Ugrave": "\u00D9", "Uacute": "\u00DA", "Ucirc": "\u00DB",
	"Uuml": "\u00DC", "Yacute": "\u00DD", "THORN": "\u00DE", "szlig": "\u00DF",
	"agrave": "\u00E0", "aacute": "\u00E1", "acirc": "\u00E2", "atilde": "\u00E3",
	"auml": "\u00E4", "aring": "\u00E5", "aelig": "\u00E6", "ccedil": "\u00E7",
	"egrave": "\u00E8", "eacute": "\u00E9", "ecirc": "\u00EA", "euml": "\u00EB",
	"igrave": "\u00EC", "iacute": "\u00ED", "icirc": "\u00EE", "iuml": "\u00EF",
	"eth": "\u00F0", "ntilde": "\u00F1", "ograve": "\u00F2", "oacute": "\u00F3",
	"ocirc": "\u00F4", "otilde": "\u00F5", "ouml": "\u00F6", "divide": "\u00F7",
	"oslash": "\u00F8", "ugrave": "\u00F9", "uacute": "\u00FA", "ucirc": "\u00FB",
	"uuml": "\u00FC", "yacute": "\u00FD", "thorn": "\u00FE", "yuml": "\u00FF",
	"OElig": "\u0152", "oelig": "\u0153", "Scaron": "\u0160", "scaron": "\u0161",
	"Yuml": "\u0178", "fnof": "\u0192", "circ": "\u02C6", "tilde": "\u02DC",
	"Alpha": "\u0391", "Beta": "\u0392", "Gamma": "\u0393", "Delta": "\u0394",
	"Epsilon": "\u0395", "Zeta": "\u0396", "Eta": "\u0397", "Theta": "\u0398",
	"Iota": "\u0399", "Kappa": "\u039A", "Lambda": "\u039B", "Mu": "\u039C",
	"Nu": "\u039D", "Xi": "\u039E", "Omicron": "\u039F", "Pi": "\u03A0",
	"Rho": "\u03A1", "Sigma": "\u03A3", "Tau": "\u03A4", "Upsilon": "\u03A5",
	"Phi": "\u03A6", "Chi": "\u03A7", "Psi": "\u03A8", "Omega": "\u03A9",
	"alpha": "\u03B1", "beta": "\u03B2", "gamma": "\u03B3", "delta": "\u03B4",
	"epsilon": "\u03B5", "zeta": "\u03B6", "eta": "\u03B7", "theta": "\u03B8",
	"iota": "\u03B9", "kappa": "\u03BA", "lambda": "\u03BB", "mu": "\u03BC",
	"nu": "\u03BD", "xi": "\u03BE", "omicron": "\u03BF", "pi": "\u03C0",
	"rho": "\u03C1", "sigmaf": "\u03C2", "sigma": "\u03C3", "tau": "\u03C4",
	"upsilon": "\u03C5", "phi": "\u03C6", "chi": "\u03C7", "psi": "\u03C8",
	"omega": "\u03C9", "thetasym": "\u03D1", "upsih": "\u03D2", "piv": "\u03D6",
	"ensp": "\u2002", "emsp": "\u2003", "thinsp": "\u2009", "zwnj": "\u200C",
	"zwj": "\u200D", "lrm": "\u200E", "rlm": "\u200F", "ndash": "\u2013",
	"mdash": "\u2014", "lsquo": "\u2018", "rsquo": "\u2019", "sbquo": "\u201A",
	"ldquo": "\u201C", "rdquo": "\u201D", "bdquo": "\u201E", "dagger": "\u2020",
	"Dagger": "\u2021", "bull": "\u2022", "hellip": "\u2026", "permil": "\u2030",
	"prime": "\u2032", "Prime": "\u2033", "lsaquo": "\u2039", "rsaquo": "\u203A",
	"oline": "\u203E", "frasl": "\u2044", "euro": "\u20AC", "image": "\u2111",
	"weierp": "\u2118", "real": "\u211C", "trade": "\u2122", "alefsym": "\u2135",
	"larr": "\u2190", "uarr": "\u2191", "rarr": "\u2192", "darr": "\u2193",
	"harr": "\u2194", "crarr": "\u21B5", "lArr": "\u21D0", "uArr": "\u21D1",
	"rArr": "\u21D2", "dArr": "\u21D3", "hArr": "\u21D4", "forall": "\u2200",
	"part": "\u2202", "exist": "\u2203", "empty": "\u2205", "nabla": "\u2207",
	"isin": "\u2208", "notin": "\u2209", "ni": "\u220B", "prod": "\u220F",
	"sum": "\u2211", "minus": "\u2212", "lowast": "\u2217", "radic": "\u221A",
	"prop": "\u221D", "infin": "\u221E", "ang": "\u2220", "and": "\u2227",
	"or": "\u2228", "cap": "\u2229", "cup": "\u222A", "int": "\u222B",
	"there4": "\u2234", "sim": "\u223C", "cong": "\u2245", "asymp": "\u2248",
	"ne": "\u2260", "equiv": "\u2261", "le": "\u2264", "ge": "\u2265",
	"sub": "\u2282", "sup": "\u2283", "nsub": "\u2284", "sube": "\u2286",
	"supe": "\u2287", "oplus": "\u2295", "otimes": "\u2297", "perp": "\u22A5",
	"sdot": "\u22C5", "lceil": "\u2308", "rceil": "\u2309", "lfloor": "\u230A",
	"rfloor": "\u230B", "lang": "\u2329", "rang": "\u232A", "loz": "\u25CA",
	"spades": "\u2660", "clubs": "\u2663", "hearts": "\u2665", "diams": "\u2666",
}
