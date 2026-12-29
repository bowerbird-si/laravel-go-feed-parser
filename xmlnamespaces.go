// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause); the namespace handling is the port's own.
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"encoding/xml"
	"fmt"
	"strings"
)

// MaxXMLNamespaceDeclarations is the most namespace declarations that may be in scope at one time
// while a feed is read: those of an element and of every element that contains it. A lookup of a
// namespace walks the declarations in scope, so this bounds the walk. It is a fixed bound and not
// a field of Limits.
const MaxXMLNamespaceDeclarations = 256

const (
	// xmlNamespace is the namespace of the `xml` prefix, which every document may use without declaring it.
	xmlNamespace = "http://www.w3.org/XML/1998/namespace"
	// xmlnsNamespace is the namespace of the `xmlns` prefix, which no declaration may use.
	xmlnsNamespace = "http://www.w3.org/2000/xmlns/"

	// noNamespace is the number of "no namespace", of an element without a prefix outside a default
	// namespace and of an attribute without a prefix.
	noNamespace = 0
	// xmlNamespaceID is the number of the namespace of the `xml` prefix.
	xmlNamespaceID = 1

	xmlUndeclaredPrefix = "an element or an attribute uses a namespace prefix that is not declared"
	xmlReservedPrefix   = "a namespace declaration binds a prefix or a namespace name that XML reserves"
	xmlEmptyNamespace   = "a namespace prefix is declared with an empty namespace name"
	xmlInvalidQName     = "an element or an attribute has an invalid qualified name"
	xmlClosedBy         = "element <%s> closed by </%s>"
	xmlUnexpectedEnd    = "unexpected end element </%s>"
	xmlUnclosed         = "unexpected end of input inside an element"
)

// xmlBinding is a prefix and the number of the namespace a declaration bound it to.
type xmlBinding struct {
	prefix    string
	namespace int
}

// xmlNamespaces holds the namespace declarations in scope while a document is read, and gives each
// namespace name of the document a number. A name is resolved once, where a declaration says it:
// an element or an attribute in that namespace holds the number and never reads the name again.
type xmlNamespaces struct {
	// bindings are in scope, the latest last. The first is the `xml` prefix.
	bindings []xmlBinding
	// open gives the declarations of each open element, to take them out of the scope when it closes.
	open []int
	// where the bindings of the element being read start.
	mark  int
	index map[string]int
	names []string
}

func newXMLNamespaces() *xmlNamespaces {
	return &xmlNamespaces{
		bindings: []xmlBinding{{prefix: "xml", namespace: xmlNamespaceID}},
		index:    map[string]int{"": noNamespace, xmlNamespace: xmlNamespaceID},
		names:    []string{"", xmlNamespace},
	}
}

// isNamespaceDeclaration says whether an attribute's name, as the decoder gives it, declares a
// namespace: `xmlns` the default one, `xmlns:p` the prefix `p`.
func isNamespaceDeclaration(name xml.Name) bool {
	return name.Space == "xmlns" || (name.Space == "" && name.Local == "xmlns")
}

func invalidXML(message string) error {
	return &Error{Kind: ErrInvalidXML, Op: "parse", Message: message}
}

// validateXMLName rejects malformed qualified names (leading, trailing, or multiple colons).
func validateXMLName(name xml.Name) error {
	if name.Local == "" || strings.ContainsRune(name.Local, ':') || strings.ContainsRune(name.Space, ':') {
		return invalidXML(xmlInvalidQName)
	}
	return nil
}

// writtenName gives an element's name as the document writes it, prefix included.
func writtenName(name xml.Name) string {
	if name.Space == "" {
		return name.Local
	}
	return name.Space + ":" + name.Local
}

// name is the namespace name that has the number.
func (ns *xmlNamespaces) name(id int) string {
	return ns.names[id]
}

// lookup gives the number of the namespace a prefix is bound to: that of its latest declaration in scope.
func (ns *xmlNamespaces) lookup(prefix string) (int, bool) {
	for i := len(ns.bindings) - 1; i >= 0; i-- {
		if ns.bindings[i].prefix == prefix {
			return ns.bindings[i].namespace, true
		}
	}
	return noNamespace, false
}

// namespaceOf gives the number of the namespace a name is in: a name with a prefix needs the prefix
// declared; a name without one is in the default namespace when one is declared.
func (ns *xmlNamespaces) namespaceOf(prefix string) (int, error) {
	if id, ok := ns.lookup(prefix); ok {
		return id, nil
	}
	if prefix == "" {
		return noNamespace, nil
	}
	return noNamespace, invalidXML(xmlUndeclaredPrefix)
}

// startElement reads the declarations of a start tag. They are in scope over its whole start tag:
// for the name of the element and for an attribute that comes before them.
func (ns *xmlNamespaces) startElement(t xml.StartElement) error {
	ns.mark = len(ns.bindings)
	for _, a := range t.Attr {
		if !isNamespaceDeclaration(a.Name) {
			continue
		}
		// `xmlns` declares the default namespace, `xmlns:p` the prefix `p`.
		prefix := ""
		if a.Name.Space == "xmlns" {
			prefix = a.Name.Local
		}
		if err := ns.declare(prefix, a.Value); err != nil {
			return err
		}
	}
	return nil
}

// elementOpened leaves the declarations of the element that was read in scope.
func (ns *xmlNamespaces) elementOpened() {
	ns.open = append(ns.open, len(ns.bindings)-ns.mark)
}

// elementClosed takes the declarations of an open element out of scope.
func (ns *xmlNamespaces) elementClosed() {
	declared := ns.open[len(ns.open)-1]
	ns.open = ns.open[:len(ns.open)-1]
	ns.bindings = ns.bindings[:len(ns.bindings)-declared]
}

// declare binds a prefix to the namespace name a declaration gives. The value is the one
// encoding/xml decoded. XML reserves some prefixes and namespace names, and a prefix may not be
// declared with an empty namespace name: PHP's parser refuses those too.
func (ns *xmlNamespaces) declare(prefix, namespace string) error {
	reserved := prefix == "xmlns" || namespace == xmlnsNamespace ||
		(prefix == "xml" && namespace != xmlNamespace) ||
		(prefix != "xml" && namespace == xmlNamespace)
	if reserved {
		return invalidXML(xmlReservedPrefix)
	}
	if prefix != "" && namespace == "" {
		return invalidXML(xmlEmptyNamespace)
	}
	if prefix == "xml" {
		// Bound from the start.
		return nil
	}
	// Besides the `xml` prefix, the bindings are the declarations in scope: those of the open
	// elements and those this element made so far.
	if len(ns.bindings)-1 >= MaxXMLNamespaceDeclarations {
		return &Error{
			Kind:    ErrLimitExceeded,
			Op:      "parse",
			Message: fmt.Sprintf("XML namespace declarations in scope exceed limit of %d", MaxXMLNamespaceDeclarations),
		}
	}
	id, ok := ns.index[namespace]
	if !ok {
		id = len(ns.names)
		ns.names = append(ns.names, namespace)
		ns.index[namespace] = id
	}
	ns.bindings = append(ns.bindings, xmlBinding{prefix: prefix, namespace: id})
	return nil
}
