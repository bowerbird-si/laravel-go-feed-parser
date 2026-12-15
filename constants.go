// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import "strings"

// FeedType is a bitmask identifying the syndication format of a parsed feed.
//
// PHP equivalent: SimplePie\SimplePie::TYPE_* constants.
type FeedType int

const (
	// TypeNone indicates an unknown or unrecognised feed format.
	TypeNone FeedType = 0
	// TypeRSS090 indicates RSS 0.90 (RDF-based).
	TypeRSS090 FeedType = 1
	// TypeRSS091Netscape indicates RSS 0.91 (Netscape).
	TypeRSS091Netscape FeedType = 2
	// TypeRSS091Userland indicates RSS 0.91 (Userland).
	TypeRSS091Userland FeedType = 4
	// TypeRSS091 matches both Netscape and Userland RSS 0.91.
	TypeRSS091 FeedType = 6
	// TypeRSS092 indicates RSS 0.92.
	TypeRSS092 FeedType = 8
	// TypeRSS093 indicates RSS 0.93.
	TypeRSS093 FeedType = 16
	// TypeRSS094 indicates RSS 0.94.
	TypeRSS094 FeedType = 32
	// TypeRSS10 indicates RSS 1.0 (RDF-based).
	TypeRSS10 FeedType = 64
	// TypeRSS20 indicates RSS 2.0.
	TypeRSS20 FeedType = 128
	// TypeRSSRDF matches RDF-based RSS formats (RSS 0.90 and RSS 1.0).
	TypeRSSRDF FeedType = 65
	// TypeRSSSyndication matches non-RDF RSS syndication formats (0.91-0.94, 2.0).
	TypeRSSSyndication FeedType = 190
	// TypeRSSAll matches any RSS version.
	TypeRSSAll FeedType = 255
	// TypeAtom03 indicates Atom 0.3.
	TypeAtom03 FeedType = 256
	// TypeAtom10 indicates Atom 1.0.
	TypeAtom10 FeedType = 512
	// TypeAtomAll matches any Atom version.
	TypeAtomAll FeedType = 768
	// TypeAll matches any known RSS or Atom feed format.
	TypeAll FeedType = 1023
)

// String returns a human-readable label for the feed type.
func (t FeedType) String() string {
	switch t {
	case TypeNone:
		return "none"
	case TypeRSS090:
		return "rss-0.90"
	case TypeRSS091Netscape:
		return "rss-0.91-netscape"
	case TypeRSS091Userland:
		return "rss-0.91-userland"
	case TypeRSS091:
		return "rss-0.91"
	case TypeRSS092:
		return "rss-0.92"
	case TypeRSS093:
		return "rss-0.93"
	case TypeRSS094:
		return "rss-0.94"
	case TypeRSS10:
		return "rss-1.0"
	case TypeRSS20:
		return "rss-2.0"
	case TypeAtom03:
		return "atom-0.3"
	case TypeAtom10:
		return "atom-1.0"
	default:
		var parts []string
		if t&TypeRSSAll != 0 {
			parts = append(parts, "rss")
		}
		if t&TypeAtomAll != 0 {
			parts = append(parts, "atom")
		}
		if len(parts) == 0 {
			return "none"
		}
		return strings.Join(parts, "|")
	}
}

// ConstructType is a bitmask describing how a feed field's text should be
// decoded and sanitised.
//
// PHP equivalent: SimplePie\SimplePie::CONSTRUCT_* constants.
type ConstructType int

const (
	// ConstructNone applies no special construct handling.
	ConstructNone ConstructType = 0
	// ConstructText treats data as plain text and HTML-escapes special characters.
	ConstructText ConstructType = 1
	// ConstructHTML parses and sanitises data as HTML.
	ConstructHTML ConstructType = 2
	// ConstructXHTML parses and sanitises data as XHTML.
	ConstructXHTML ConstructType = 4
	// ConstructBase64 base64-decodes data prior to sanitising.
	ConstructBase64 ConstructType = 8
	// ConstructIRI resolves data as a relative or absolute IRI and HTML-escapes it.
	ConstructIRI ConstructType = 16
	// ConstructMaybeHTML inspects data for HTML entities/tags and selects HTML or Text.
	ConstructMaybeHTML ConstructType = 32
	// ConstructAll combines all construct flags.
	ConstructAll ConstructType = 63
)

// LocatorLevel is a bitmask controlling which HTML feed autodiscovery
// strategies are enabled.
//
// PHP equivalent: SimplePie\SimplePie::LOCATOR_* constants.
type LocatorLevel int

const (
	// LocatorNone disables feed autodiscovery.
	LocatorNone LocatorLevel = 0
	// LocatorAutodiscovery inspects <link>, <a>, and <area> elements with rel="feed" or rel="alternate".
	LocatorAutodiscovery LocatorLevel = 1
	// LocatorLocalExtension checks same-host <a> links ending in .rss, .rdf, .atom, or .xml.
	LocatorLocalExtension LocatorLevel = 2
	// LocatorLocalBody checks same-host <a> links whose URL contains feed/rss/rdf/atom/xml.
	LocatorLocalBody LocatorLevel = 4
	// LocatorRemoteExtension checks external <a> links ending in .rss, .rdf, .atom, or .xml.
	LocatorRemoteExtension LocatorLevel = 8
	// LocatorRemoteBody checks external <a> links whose URL contains feed/rss/rdf/atom/xml.
	LocatorRemoteBody LocatorLevel = 16
	// LocatorAll enables all autodiscovery strategies.
	LocatorAll LocatorLevel = 31
)

// Standard XML namespaces recognised by SimplePie.
//
// PHP equivalent: SimplePie\SimplePie::NAMESPACE_* constants.
const (
	// NamespaceXML is the W3C XML namespace (xml:base, xml:lang).
	NamespaceXML = "http://www.w3.org/XML/1998/namespace"
	// NamespaceAtom10 is the Atom 1.0 syndication namespace.
	NamespaceAtom10 = "http://www.w3.org/2005/Atom"
	// NamespaceAtom03 is the Atom 0.3 syndication namespace.
	NamespaceAtom03 = "http://purl.org/atom/ns#"
	// NamespaceRDF is the RDF syntax namespace used by RSS 0.90 and RSS 1.0.
	NamespaceRDF = "http://www.w3.org/1999/02/22-rdf-syntax-ns#"
	// NamespaceRSS090 is the RSS 0.90 namespace.
	NamespaceRSS090 = "http://my.netscape.com/rdf/simple/0.9/"
	// NamespaceRSS10 is the RSS 1.0 namespace.
	NamespaceRSS10 = "http://purl.org/rss/1.0/"
	// NamespaceRSS10ModulesContent is the RSS 1.0 content module namespace (content:encoded).
	NamespaceRSS10ModulesContent = "http://purl.org/rss/1.0/modules/content/"
	// NamespaceRSS20 is the empty namespace used by RSS 2.0 elements.
	NamespaceRSS20 = ""
	// NamespaceDC10 is the Dublin Core 1.0 namespace.
	NamespaceDC10 = "http://purl.org/dc/elements/1.0/"
	// NamespaceDC11 is the Dublin Core 1.1 namespace.
	NamespaceDC11 = "http://purl.org/dc/elements/1.1/"
	// NamespaceW3CBasicGeo is the W3C Basic Geo (WGS84 lat/long) namespace.
	NamespaceW3CBasicGeo = "http://www.w3.org/2003/01/geo/wgs84_pos#"
	// NamespaceGeoRSS is the GeoRSS Simple namespace.
	NamespaceGeoRSS = "http://www.georss.org/georss"
	// NamespaceMediaRSS is the canonical Media RSS namespace.
	NamespaceMediaRSS = "http://search.yahoo.com/mrss/"
	// NamespaceMediaRSSWrong is a common Media RSS namespace typo (missing trailing slash).
	NamespaceMediaRSSWrong = "http://search.yahoo.com/mrss"
	// NamespaceMediaRSSWrong2 is the Media RSS 1.5 video namespace variant without trailing slash.
	NamespaceMediaRSSWrong2 = "http://video.search.yahoo.com/mrss"
	// NamespaceMediaRSSWrong3 is the Media RSS 1.5 video namespace variant with trailing slash.
	NamespaceMediaRSSWrong3 = "http://video.search.yahoo.com/mrss/"
	// NamespaceMediaRSSWrong4 is the RSS Advisory Board Media RSS URL without trailing slash.
	NamespaceMediaRSSWrong4 = "http://www.rssboard.org/media-rss"
	// NamespaceMediaRSSWrong5 is the RSS Advisory Board Media RSS URL with trailing slash.
	NamespaceMediaRSSWrong5 = "http://www.rssboard.org/media-rss/"
	// NamespaceITunes is the iTunes Podcast RSS namespace.
	NamespaceITunes = "http://www.itunes.com/dtds/podcast-1.0.dtd"
	// NamespaceXHTML is the XHTML 1.0 namespace.
	NamespaceXHTML = "http://www.w3.org/1999/xhtml"

	// IANALinkRelationsRegistry is the base URI for IANA registered Atom link relations.
	IANALinkRelationsRegistry = "http://www.iana.org/assignments/relation/"

	// DefaultHTTPAcceptHeader is the default Accept header sent when fetching or locating feeds.
	//
	// PHP equivalent: SimplePie\SimplePie::DEFAULT_HTTP_ACCEPT_HEADER.
	DefaultHTTPAcceptHeader = "application/atom+xml, application/rss+xml, application/rdf+xml;q=0.9, application/xml;q=0.8, text/xml;q=0.8, text/html;q=0.7, unknown/unknown;q=0.1, application/unknown;q=0.1, */*;q=0.1"

	// RestrictionRelationshipAllow indicates an allow restriction in Media RSS or iTunes.
	//
	// PHP equivalent: SimplePie\Restriction::RELATIONSHIP_ALLOW.
	RestrictionRelationshipAllow = "allow"
	// RestrictionRelationshipDeny indicates a deny restriction in Media RSS or iTunes.
	//
	// PHP equivalent: SimplePie\Restriction::RELATIONSHIP_DENY.
	RestrictionRelationshipDeny = "deny"
)
