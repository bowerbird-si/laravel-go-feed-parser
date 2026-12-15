// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// Feed represents a parsed RSS or Atom feed with SimplePie-compatible accessors.
//
// PHP equivalent: SimplePie\SimplePie (post-init feed view).
type Feed struct {
	root           *Element
	feedType       FeedType
	typeComputed   bool
	rawData        []byte
	feedURL        string
	permanentURL   string
	statusCode     int
	headers        http.Header
	discovered     []DiscoveredFeed
	sanitizer      *Sanitizer
	dateParser     *DateParser
	orderByDate    bool
	itemLimit      int
	maxItems       int
	maxEnclosures  int
	linksCached    bool
	linksMap       map[string][]string
	itemsCached    bool
	items          []*Item
	orderedCached  bool
	orderedItems   []*Item
	multifeedFeeds []*Feed
}

// Type returns the detected [FeedType] bitmask (RSS 0.90/0.91/0.92/0.93/0.94/1.0/2.0,
// Atom 0.3/1.0, or TypeNone).
//
// PHP equivalent: SimplePie\SimplePie::get_type().
func (f *Feed) Type() FeedType {
	if f == nil {
		return TypeNone
	}
	if f.typeComputed {
		return f.feedType
	}
	f.typeComputed = true
	if f.root == nil {
		f.feedType = TypeNone
		return f.feedType
	}

	ft := TypeAll
	switch {
	case len(f.root.Children(NamespaceAtom10, "feed")) > 0:
		ft &= TypeAtom10
	case len(f.root.Children(NamespaceAtom03, "feed")) > 0:
		ft &= TypeAtom03
	case len(f.root.Children(NamespaceRDF, "RDF")) > 0:
		rdf := f.root.Children(NamespaceRDF, "RDF")[0]
		matched := false
		if len(rdf.Children(NamespaceRSS10, "channel")) > 0 ||
			len(rdf.Children(NamespaceRSS10, "image")) > 0 ||
			len(rdf.Children(NamespaceRSS10, "item")) > 0 ||
			len(rdf.Children(NamespaceRSS10, "textinput")) > 0 {
			ft &= TypeRSS10
			matched = true
		}
		if len(rdf.Children(NamespaceRSS090, "channel")) > 0 ||
			len(rdf.Children(NamespaceRSS090, "image")) > 0 ||
			len(rdf.Children(NamespaceRSS090, "item")) > 0 ||
			len(rdf.Children(NamespaceRSS090, "textinput")) > 0 {
			ft &= TypeRSS090
			matched = true
		}
		if !matched {
			ft = TypeNone
		}
	case len(f.root.Children(NamespaceRSS20, "rss")) > 0:
		ft &= TypeRSSAll
		rss := f.root.Children(NamespaceRSS20, "rss")[0]
		if ver, ok := rss.Attr("", "version"); ok {
			switch strings.TrimSpace(ver) {
			case "0.91":
				ft &= TypeRSS091
				if skipHours := rss.Children(NamespaceRSS20, "skiphours"); len(skipHours) > 0 {
					if hours := skipHours[0].Children(NamespaceRSS20, "hour"); len(hours) > 0 {
						switch strings.TrimSpace(hours[0].Data) {
						case "0":
							ft &= TypeRSS091Netscape
						case "24":
							ft &= TypeRSS091Userland
						}
					}
				}
			case "0.92":
				ft &= TypeRSS092
			case "0.93":
				ft &= TypeRSS093
			case "0.94":
				ft &= TypeRSS094
			case "2.0":
				ft &= TypeRSS20
			}
		}
	default:
		ft = TypeNone
	}
	f.feedType = ft
	return f.feedType
}

// RawData returns a copy of the raw XML feed bytes (or nil if served from cache).
//
// PHP equivalent: SimplePie\SimplePie::get_raw_data().
func (f *Feed) RawData() []byte {
	if f == nil || len(f.rawData) == 0 {
		return nil
	}
	cp := make([]byte, len(f.rawData))
	copy(cp, f.rawData)
	return cp
}

// Encoding returns the output character encoding configured on the feed's sanitiser.
//
// PHP equivalent: SimplePie\SimplePie::get_encoding().
func (f *Feed) Encoding() string {
	if f == nil || f.sanitizer == nil || f.sanitizer.OutputEncoding == "" {
		return "UTF-8"
	}
	return f.sanitizer.OutputEncoding
}

// StatusCode returns the last HTTP status code observed while fetching this feed.
//
// PHP equivalent: SimplePie\SimplePie::status_code().
func (f *Feed) StatusCode() int {
	if f == nil {
		return 0
	}
	return f.statusCode
}

// Headers returns a clone of the HTTP response headers observed while fetching.
func (f *Feed) Headers() http.Header {
	if f == nil || f.headers == nil {
		return nil
	}
	return f.headers.Clone()
}

// DiscoveredFeeds returns all feed candidates discovered during autodiscovery.
//
// PHP equivalent: SimplePie\SimplePie::get_all_discovered_feeds().
func (f *Feed) DiscoveredFeeds() []DiscoveredFeed {
	if f == nil || len(f.discovered) == 0 {
		return nil
	}
	cp := make([]DiscoveredFeed, len(f.discovered))
	copy(cp, f.discovered)
	return cp
}

// SubscribeURL returns the feed subscription URL. When permanent is true, it
// returns the original URL or the first HTTP 301 redirect target.
//
// PHP equivalent: SimplePie\SimplePie::subscribe_url().
func (f *Feed) SubscribeURL(permanent bool) string {
	if f == nil {
		return ""
	}
	u := f.feedURL
	if permanent {
		u = f.permanentURL
	}
	if u == "" {
		return ""
	}
	u = RemoveURLCredentials(u)
	sanitized := f.sanitize(u, ConstructIRI, "")
	return strings.ReplaceAll(sanitized, "&amp;", "&")
}

// FeedTags returns raw elements directly under the feed root tag.
//
// PHP equivalent: SimplePie\SimplePie::get_feed_tags().
func (f *Feed) FeedTags(namespace, tag string) []*Element {
	if f == nil || f.root == nil {
		return nil
	}
	ft := f.Type()
	if ft&TypeAtom10 != 0 {
		if feeds := f.root.Children(NamespaceAtom10, "feed"); len(feeds) > 0 {
			if res := feeds[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeAtom03 != 0 {
		if feeds := f.root.Children(NamespaceAtom03, "feed"); len(feeds) > 0 {
			if res := feeds[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSSRDF != 0 {
		if rdfs := f.root.Children(NamespaceRDF, "RDF"); len(rdfs) > 0 {
			if res := rdfs[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSSSyndication != 0 {
		if rsss := f.root.Children(NamespaceRSS20, "rss"); len(rsss) > 0 {
			if res := rsss[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	return nil
}

// ChannelTags returns raw elements from the feed header / `<channel>` section.
//
// PHP equivalent: SimplePie\SimplePie::get_channel_tags().
func (f *Feed) ChannelTags(namespace, tag string) []*Element {
	if f == nil {
		return nil
	}
	ft := f.Type()
	if ft&TypeAtomAll != 0 {
		if res := f.FeedTags(namespace, tag); len(res) > 0 {
			return res
		}
	}
	if ft&TypeRSS10 != 0 {
		if ch := f.FeedTags(NamespaceRSS10, "channel"); len(ch) > 0 {
			if res := ch[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSS090 != 0 {
		if ch := f.FeedTags(NamespaceRSS090, "channel"); len(ch) > 0 {
			if res := ch[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSSSyndication != 0 {
		if ch := f.FeedTags(NamespaceRSS20, "channel"); len(ch) > 0 {
			if res := ch[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	return nil
}

// ImageTags returns raw elements from the feed's `<image>` section.
//
// PHP equivalent: SimplePie\SimplePie::get_image_tags().
func (f *Feed) ImageTags(namespace, tag string) []*Element {
	if f == nil {
		return nil
	}
	ft := f.Type()
	if ft&TypeRSS10 != 0 {
		if imgs := f.FeedTags(NamespaceRSS10, "image"); len(imgs) > 0 {
			if res := imgs[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSS090 != 0 {
		if imgs := f.FeedTags(NamespaceRSS090, "image"); len(imgs) > 0 {
			if res := imgs[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	if ft&TypeRSSSyndication != 0 {
		if imgs := f.ChannelTags(NamespaceRSS20, "image"); len(imgs) > 0 {
			if res := imgs[0].Children(namespace, tag); len(res) > 0 {
				return res
			}
		}
	}
	return nil
}

// Base returns the base URL for resolving relative links inside elem.
//
// PHP equivalent: SimplePie\SimplePie::get_base().
func (f *Feed) Base(elem *Element) string {
	if elem != nil && elem.XMLBaseExplicit && elem.XMLBase != "" {
		return elem.XMLBase
	}
	if link := f.Link(0, "alternate"); link != "" {
		return link
	}
	if link := f.Link(0, "self"); link != "" {
		return link
	}
	return f.SubscribeURL(false)
}

// getOwnBase avoids calling Links() while constructing Links().
func (f *Feed) getOwnBase(elem *Element) string {
	if elem != nil && elem.XMLBaseExplicit && elem.XMLBase != "" {
		return elem.XMLBase
	}
	return f.SubscribeURL(false)
}

func (f *Feed) sanitize(data string, ct ConstructType, base string) string {
	if f == nil || f.sanitizer == nil {
		return NewSanitizer().Sanitize(data, ct, base)
	}
	return f.sanitizer.Sanitize(data, ct, base)
}

// Title returns the feed title (`<atom:title>`, `<title>`, or `<dc:title>`).
//
// PHP equivalent: SimplePie\SimplePie::get_title().
func (f *Feed) Title() string {
	if tags := f.ChannelTags(NamespaceAtom10, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceAtom03, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS10, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructMaybeHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS090, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructMaybeHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS20, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructMaybeHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceDC11, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC10, "title"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	return ""
}

// Description returns the feed description/subtitle (`<atom:subtitle>`,
// `<atom:tagline>`, `<description>`, `<dc:description>`, `<itunes:summary>`,
// or `<itunes:subtitle>`).
//
// PHP equivalent: SimplePie\SimplePie::get_description().
func (f *Feed) Description() string {
	if tags := f.ChannelTags(NamespaceAtom10, "subtitle"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceAtom03, "tagline"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS10, "description"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructMaybeHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS090, "description"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructMaybeHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS20, "description"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceDC11, "description"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC10, "description"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceITunes, "summary"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructHTML, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceITunes, "subtitle"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructHTML, f.Base(tags[0]))
	}
	return ""
}

// Copyright returns the feed copyright notice (`<atom:rights>`,
// `<atom:copyright>`, `<copyright>`, or `<dc:rights>`).
//
// PHP equivalent: SimplePie\SimplePie::get_copyright().
func (f *Feed) Copyright() string {
	if tags := f.ChannelTags(NamespaceAtom10, "rights"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceAtom03, "copyright"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceRSS20, "copyright"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC11, "rights"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC10, "rights"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	return ""
}

// Language returns the feed language (`<language>`, `<dc:language>`,
// `xml:lang`, or HTTP `Content-Language`).
//
// PHP equivalent: SimplePie\SimplePie::get_language().
func (f *Feed) Language() string {
	if tags := f.ChannelTags(NamespaceRSS20, "language"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC11, "language"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := f.ChannelTags(NamespaceDC10, "language"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructText, "")
	}
	if f.root != nil {
		if feeds := f.root.Children(NamespaceAtom10, "feed"); len(feeds) > 0 && feeds[0].XMLLang != "" {
			return f.sanitize(feeds[0].XMLLang, ConstructText, "")
		}
		if feeds := f.root.Children(NamespaceAtom03, "feed"); len(feeds) > 0 && feeds[0].XMLLang != "" {
			return f.sanitize(feeds[0].XMLLang, ConstructText, "")
		}
		if rdfs := f.root.Children(NamespaceRDF, "RDF"); len(rdfs) > 0 && rdfs[0].XMLLang != "" {
			return f.sanitize(rdfs[0].XMLLang, ConstructText, "")
		}
	}
	if f.headers != nil {
		if lang := f.headers.Get("Content-Language"); lang != "" {
			return f.sanitize(lang, ConstructText, "")
		}
	}
	return ""
}

var reGeoRSSPoint = regexp.MustCompile(`^(-?[0-9]+(?:\.[0-9]+)) (-?[0-9]+(?:\.[0-9]+))$`)

// Latitude returns the feed's latitude from `<geo:lat>` or `<georss:point>`.
//
// PHP equivalent: SimplePie\SimplePie::get_latitude().
func (f *Feed) Latitude() *float64 {
	return extractLatitude(f.ChannelTags)
}

// Longitude returns the feed's longitude from `<geo:long>`, `<geo:lon>`, or `<georss:point>`.
//
// PHP equivalent: SimplePie\SimplePie::get_longitude().
func (f *Feed) Longitude() *float64 {
	return extractLongitude(f.ChannelTags)
}

func extractLatitude(getTags func(ns, tag string) []*Element) *float64 {
	if tags := getTags(NamespaceW3CBasicGeo, "lat"); len(tags) > 0 {
		if v, err := strconv.ParseFloat(strings.TrimSpace(tags[0].Data), 64); err == nil {
			return &v
		}
	}
	if tags := getTags(NamespaceGeoRSS, "point"); len(tags) > 0 {
		if m := reGeoRSSPoint.FindStringSubmatch(strings.TrimSpace(tags[0].Data)); len(m) == 3 {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				return &v
			}
		}
	}
	return nil
}

func extractLongitude(getTags func(ns, tag string) []*Element) *float64 {
	if tags := getTags(NamespaceW3CBasicGeo, "long"); len(tags) > 0 {
		if v, err := strconv.ParseFloat(strings.TrimSpace(tags[0].Data), 64); err == nil {
			return &v
		}
	}
	if tags := getTags(NamespaceW3CBasicGeo, "lon"); len(tags) > 0 {
		if v, err := strconv.ParseFloat(strings.TrimSpace(tags[0].Data), 64); err == nil {
			return &v
		}
	}
	if tags := getTags(NamespaceGeoRSS, "point"); len(tags) > 0 {
		if m := reGeoRSSPoint.FindStringSubmatch(strings.TrimSpace(tags[0].Data)); len(m) == 3 {
			if v, err := strconv.ParseFloat(m[2], 64); err == nil {
				return &v
			}
		}
	}
	return nil
}

// ImageTitle returns the feed logo title (`<image><title>` or `<image><dc:title>`).
//
// PHP equivalent: SimplePie\SimplePie::get_image_title().
func (f *Feed) ImageTitle() string {
	for _, ns := range []string{NamespaceRSS10, NamespaceRSS090, NamespaceRSS20, NamespaceDC11, NamespaceDC10} {
		if tags := f.ImageTags(ns, "title"); len(tags) > 0 {
			return f.sanitize(tags[0].Data, ConstructText, "")
		}
	}
	return ""
}

// ImageURL returns the feed logo URL (`<itunes:image>`, `<atom:logo>`,
// `<atom:icon>`, or `<image><url>`).
//
// PHP equivalent: SimplePie\SimplePie::get_image_url().
func (f *Feed) ImageURL() string {
	if tags := f.ChannelTags(NamespaceITunes, "image"); len(tags) > 0 {
		if href, ok := tags[0].Attr("", "href"); ok {
			return f.sanitize(href, ConstructIRI, "")
		}
	}
	if tags := f.ChannelTags(NamespaceAtom10, "logo"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructIRI, f.Base(tags[0]))
	}
	if tags := f.ChannelTags(NamespaceAtom10, "icon"); len(tags) > 0 {
		return f.sanitize(tags[0].Data, ConstructIRI, f.Base(tags[0]))
	}
	for _, ns := range []string{NamespaceRSS10, NamespaceRSS090, NamespaceRSS20} {
		if tags := f.ImageTags(ns, "url"); len(tags) > 0 {
			return f.sanitize(tags[0].Data, ConstructIRI, f.Base(tags[0]))
		}
	}
	return ""
}

// ImageLink returns the feed logo link (`<image><link>`).
//
// PHP equivalent: SimplePie\SimplePie::get_image_link().
func (f *Feed) ImageLink() string {
	for _, ns := range []string{NamespaceRSS10, NamespaceRSS090, NamespaceRSS20} {
		if tags := f.ImageTags(ns, "link"); len(tags) > 0 {
			return f.sanitize(tags[0].Data, ConstructIRI, f.Base(tags[0]))
		}
	}
	return ""
}

// ImageWidth returns the feed logo width (defaulting to 88 for RSS syndication
// feeds that specify `<image><url>` without `<width>`).
//
// PHP equivalent: SimplePie\SimplePie::get_image_width().
func (f *Feed) ImageWidth() *int {
	if tags := f.ImageTags(NamespaceRSS20, "width"); len(tags) > 0 {
		v, _ := strconv.Atoi(strings.TrimSpace(tags[0].Data))
		return &v
	}
	if f.Type()&TypeRSSSyndication != 0 && len(f.ImageTags(NamespaceRSS20, "url")) > 0 {
		v := 88
		return &v
	}
	return nil
}

// ImageHeight returns the feed logo height (defaulting to 31 for RSS syndication
// feeds that specify `<image><url>` without `<height>`).
//
// PHP equivalent: SimplePie\SimplePie::get_image_height().
func (f *Feed) ImageHeight() *int {
	if tags := f.ImageTags(NamespaceRSS20, "height"); len(tags) > 0 {
		v, _ := strconv.Atoi(strings.TrimSpace(tags[0].Data))
		return &v
	}
	if f.Type()&TypeRSSSyndication != 0 && len(f.ImageTags(NamespaceRSS20, "url")) > 0 {
		v := 31
		return &v
	}
	return nil
}

// Permalink returns the first alternate link for the feed.
//
// PHP equivalent: SimplePie\SimplePie::get_permalink().
func (f *Feed) Permalink() string {
	return f.Link(0, "alternate")
}

// Link returns the index-th link for the feed matching rel (default "alternate"
// if rel is empty).
//
// PHP equivalent: SimplePie\SimplePie::get_link().
func (f *Feed) Link(index int, rel string) string {
	links := f.Links(rel)
	if index < 0 || index >= len(links) {
		return ""
	}
	return links[index]
}

// Links returns all feed links matching rel (default "alternate" if empty),
// checking HTTP RFC 8288 `Link` headers first and resolving IANA link relation
// short names identically to SimplePie.
//
// PHP equivalent: SimplePie\SimplePie::get_links().
func (f *Feed) Links(rel string) []string {
	if rel == "" {
		rel = "alternate"
	}
	if !f.linksCached {
		f.linksCached = true
		f.linksMap = collectLinks(f.ChannelTags, f.getOwnBase, f.sanitize, false)
	}

	if f.headers != nil {
		if linkVals := f.headers.Values("Link"); len(linkVals) > 0 {
			joined := strings.Join(linkVals, ",")
			re := regexp.MustCompile(`(?i)<([^>]+)>\s*;\s*rel\s*=\s*"?` + regexp.QuoteMeta(rel) + `"?\s*(?:,|$)`)
			if matches := re.FindAllStringSubmatch(joined, -1); len(matches) > 0 {
				base := RemoveURLCredentials(f.feedURL)
				out := make([]string, 0, len(matches))
				for _, m := range matches {
					rawTarget := strings.TrimSpace(m[1])
					sanitized := f.sanitize(rawTarget, ConstructIRI, base)
					if sanitized != "" {
						out = append(out, sanitized)
					}
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}

	if res := f.linksMap[rel]; len(res) > 0 {
		cp := make([]string, len(res))
		copy(cp, res)
		return cp
	}
	return nil
}

// Author returns the index-th feed author, or nil if out of range.
//
// PHP equivalent: SimplePie\SimplePie::get_author().
func (f *Feed) Author(index int) *Author {
	authors := f.Authors()
	if index < 0 || index >= len(authors) {
		return nil
	}
	a := authors[index]
	return &a
}

// Authors returns all feed-level authors (`<atom:author>`, `<dc:creator>`,
// `<itunes:author>`).
//
// PHP equivalent: SimplePie\SimplePie::get_authors().
func (f *Feed) Authors() []Author {
	return collectAuthors(f.ChannelTags, f.Base, f.sanitize, false)
}

// Contributor returns the index-th feed contributor, or nil if out of range.
//
// PHP equivalent: SimplePie\SimplePie::get_contributor().
func (f *Feed) Contributor(index int) *Author {
	contributors := f.Contributors()
	if index < 0 || index >= len(contributors) {
		return nil
	}
	c := contributors[index]
	return &c
}

// Contributors returns all feed-level contributors (`<atom:contributor>`).
//
// PHP equivalent: SimplePie\SimplePie::get_contributors().
func (f *Feed) Contributors() []Author {
	return collectContributors(f.ChannelTags, f.Base, f.sanitize)
}

// Category returns the index-th feed category, or nil if out of range.
//
// PHP equivalent: SimplePie\SimplePie::get_category().
func (f *Feed) Category(index int) *Category {
	cats := f.Categories()
	if index < 0 || index >= len(cats) {
		return nil
	}
	c := cats[index]
	return &c
}

// Categories returns all feed-level categories (`<atom:category>`, `<category>`,
// `<dc:subject>`).
//
// PHP equivalent: SimplePie\SimplePie::get_categories().
func (f *Feed) Categories() []Category {
	return collectCategories(f.ChannelTags, f.sanitize, false)
}

// ItemQuantity returns the number of items in the feed, capped at max when
// max > 0.
//
// PHP equivalent: SimplePie\SimplePie::get_item_quantity().
func (f *Feed) ItemQuantity(max int) int {
	qty := len(f.Items())
	if max <= 0 || qty < max {
		return qty
	}
	return max
}

// Item returns the index-th item in the feed, or nil if out of range.
//
// PHP equivalent: SimplePie\SimplePie::get_item().
func (f *Feed) Item(index int) *Item {
	items := f.Items()
	if index < 0 || index >= len(items) {
		return nil
	}
	return items[index]
}

// Items returns all items in the feed, ordered newest-first when OrderByDate is
// enabled (the default).
//
// PHP equivalent: SimplePie\SimplePie::get_items().
func (f *Feed) Items() []*Item {
	return f.ItemsSlice(0, 0)
}

// ItemsSlice returns a slice of items starting at start with up to count items
// (count == 0 returns all remaining items).
//
// PHP equivalent: SimplePie\SimplePie::get_items($start, $end).
func (f *Feed) ItemsSlice(start, count int) []*Item {
	if f == nil {
		return nil
	}
	if !f.itemsCached {
		f.itemsCached = true
		if len(f.multifeedFeeds) > 0 {
			f.items = MergeItems(f.multifeedFeeds, 0, 0, f.itemLimit)
			f.orderedItems = f.items
			f.orderedCached = true
		} else {
			var raw []*Element
			raw = append(raw, f.FeedTags(NamespaceAtom10, "entry")...)
			raw = append(raw, f.FeedTags(NamespaceAtom03, "entry")...)
			raw = append(raw, f.FeedTags(NamespaceRSS10, "item")...)
			raw = append(raw, f.FeedTags(NamespaceRSS090, "item")...)
			raw = append(raw, f.ChannelTags(NamespaceRSS20, "item")...)

			limit := len(raw)
			if f.maxItems > 0 && limit > f.maxItems {
				limit = f.maxItems
			}
			f.items = make([]*Item, 0, limit)
			for i := 0; i < limit; i++ {
				f.items = append(f.items, &Item{
					feed:      f,
					elem:      raw[i],
					sanitizer: f.sanitizer,
				})
			}
		}
	}

	if len(f.items) == 0 {
		return nil
	}

	var list []*Item
	if f.orderByDate {
		if !f.orderedCached {
			f.orderedCached = true
			f.orderedItems = make([]*Item, len(f.items))
			copy(f.orderedItems, f.items)
			sortItems(f.orderedItems)
		}
		list = f.orderedItems
	} else {
		list = f.items
	}

	if start < 0 {
		start = 0
	}
	if start >= len(list) {
		return nil
	}
	if count <= 0 || start+count > len(list) {
		out := make([]*Item, len(list)-start)
		copy(out, list[start:])
		return out
	}
	out := make([]*Item, count)
	copy(out, list[start:start+count])
	return out
}

// MergeItems combines items from multiple feeds, applies per-feed limit when
// limit > 0, sorts newest-first (with undated items placed first, matching
// SimplePie::sort_items), and slices by start and count.
//
// PHP equivalent: SimplePie\SimplePie::merge_items().
func MergeItems(feeds []*Feed, start, count, limit int) []*Item {
	if len(feeds) == 0 {
		return nil
	}
	var merged []*Item
	for _, feed := range feeds {
		if feed == nil {
			continue
		}
		merged = append(merged, feed.ItemsSlice(0, limit)...)
	}
	if len(merged) == 0 {
		return nil
	}
	sortItems(merged)
	if start < 0 {
		start = 0
	}
	if start >= len(merged) {
		return nil
	}
	if count <= 0 || start+count > len(merged) {
		return merged[start:]
	}
	return merged[start : start+count]
}

// sortItems sorts items matching SimplePie::sort_items:
// - undated items sort before dated items;
// - dated items sort descending (newest first);
// - equal timestamps preserve original relative order.
func sortItems(items []*Item) {
	sort.SliceStable(items, func(i, j int) bool {
		a := items[i].Date()
		b := items[j].Date()
		if a != nil && b != nil {
			if a.Unix() != b.Unix() {
				return a.Unix() > b.Unix()
			}
			return false
		}
		if a == nil && b != nil {
			return true
		}
		return false
	})
}

func atom03ConstructType(attribs map[string]map[string]string) ConstructType {
	mode := ConstructNone
	unns := attribs[""]
	if strings.EqualFold(strings.TrimSpace(unns["mode"]), "base64") {
		mode = ConstructBase64
	}
	if t, ok := unns["type"]; ok {
		switch strings.ToLower(ParseMIME(t)) {
		case "text", "text/plain":
			return ConstructText | mode
		case "html", "text/html":
			return ConstructHTML | mode
		case "xhtml", "application/xhtml+xml":
			return ConstructXHTML | mode
		default:
			return ConstructText | mode
		}
	}
	return ConstructText | mode
}

func atom10ConstructType(attribs map[string]map[string]string) ConstructType {
	unns := attribs[""]
	if t, ok := unns["type"]; ok {
		switch strings.ToLower(ParseMIME(t)) {
		case "text", "text/plain":
			return ConstructText
		case "html", "text/html":
			return ConstructHTML
		case "xhtml", "application/xhtml+xml":
			return ConstructXHTML
		default:
			return ConstructText
		}
	}
	return ConstructText
}

func atom10ContentConstructType(attribs map[string]map[string]string) ConstructType {
	unns := attribs[""]
	if t, ok := unns["type"]; ok {
		lower := strings.ToLower(ParseMIME(t))
		switch lower {
		case "text", "text/plain":
			return ConstructText
		case "html", "text/html":
			return ConstructHTML
		case "xhtml", "application/xhtml+xml":
			return ConstructXHTML
		}
		if strings.HasSuffix(lower, "+xml") || strings.HasSuffix(lower, "/xml") || strings.HasPrefix(lower, "text/") {
			return ConstructText
		}
		return ConstructBase64 | ConstructText
	}
	return ConstructText
}

func collectLinks(
	getTags func(ns, tag string) []*Element,
	getBase func(elem *Element) string,
	sanitizeFn func(data string, ct ConstructType, base string) string,
	includeGUID bool,
) map[string][]string {
	links := make(map[string][]string)
	addLink := func(rel, href, base string) {
		if sanitized := sanitizeFn(href, ConstructIRI, base); sanitized != "" {
			links[rel] = append(links[rel], sanitized)
		}
	}

	for _, l := range getTags(NamespaceAtom10, "link") {
		if href, ok := l.Attr("", "href"); ok {
			rel, hasRel := l.Attr("", "rel")
			if !hasRel || rel == "" {
				rel = "alternate"
			}
			addLink(rel, href, getBase(l))
		}
	}
	for _, l := range getTags(NamespaceAtom03, "link") {
		if href, ok := l.Attr("", "href"); ok {
			rel, hasRel := l.Attr("", "rel")
			if !hasRel || rel == "" {
				rel = "alternate"
			}
			addLink(rel, href, getBase(l))
		}
	}
	if l := getTags(NamespaceRSS10, "link"); len(l) > 0 {
		addLink("alternate", l[0].Data, getBase(l[0]))
	}
	if l := getTags(NamespaceRSS090, "link"); len(l) > 0 {
		addLink("alternate", l[0].Data, getBase(l[0]))
	}
	if l := getTags(NamespaceRSS20, "link"); len(l) > 0 {
		addLink("alternate", l[0].Data, getBase(l[0]))
	}
	if includeGUID {
		if g := getTags(NamespaceRSS20, "guid"); len(g) > 0 {
			isPerma, hasAttr := g[0].Attr("", "isPermaLink")
			if !hasAttr || strings.EqualFold(strings.TrimSpace(isPerma), "true") {
				addLink("alternate", g[0].Data, getBase(g[0]))
			}
		}
	}

	// Alias short IANA link relations with their full registry URIs (matching SimplePie).
	keys := make([]string, 0, len(links))
	for k := range links {
		keys = append(keys, k)
	}
	for _, k := range keys {
		if IsISegmentNZNC(k) {
			full := IANALinkRelationsRegistry + k
			merged := uniqueStrings(append(append([]string(nil), links[k]...), links[full]...))
			links[k] = merged
			links[full] = merged
		} else if strings.HasPrefix(k, IANALinkRelationsRegistry) {
			short := strings.TrimPrefix(k, IANALinkRelationsRegistry)
			merged := uniqueStrings(append(append([]string(nil), links[short]...), links[k]...))
			links[short] = merged
			links[k] = merged
		} else {
			links[k] = uniqueStrings(links[k])
		}
	}
	return links
}

func collectAuthors(
	getTags func(ns, tag string) []*Element,
	getBase func(elem *Element) string,
	sanitizeFn func(data string, ct ConstructType, base string) string,
	includeRSSAuthor bool,
) []Author {
	var authors []Author
	for _, a := range getTags(NamespaceAtom10, "author") {
		var name, uri, email string
		if n := a.Children(NamespaceAtom10, "name"); len(n) > 0 {
			name = sanitizeFn(n[0].Data, ConstructText, "")
		}
		if u := a.Children(NamespaceAtom10, "uri"); len(u) > 0 {
			uri = sanitizeFn(u[0].Data, ConstructIRI, getBase(u[0]))
		}
		if e := a.Children(NamespaceAtom10, "email"); len(e) > 0 {
			email = sanitizeFn(e[0].Data, ConstructText, "")
		}
		if name != "" || email != "" || uri != "" {
			authors = append(authors, Author{Name: name, Link: uri, Email: email})
		}
	}
	if a := getTags(NamespaceAtom03, "author"); len(a) > 0 {
		var name, uri, email string
		if n := a[0].Children(NamespaceAtom03, "name"); len(n) > 0 {
			name = sanitizeFn(n[0].Data, ConstructText, "")
		}
		if u := a[0].Children(NamespaceAtom03, "url"); len(u) > 0 {
			uri = sanitizeFn(u[0].Data, ConstructIRI, getBase(u[0]))
		}
		if e := a[0].Children(NamespaceAtom03, "email"); len(e) > 0 {
			email = sanitizeFn(e[0].Data, ConstructText, "")
		}
		if name != "" || email != "" || uri != "" {
			authors = append(authors, Author{Name: name, Link: uri, Email: email})
		}
	}
	if includeRSSAuthor {
		if a := getTags(NamespaceRSS20, "author"); len(a) > 0 {
			authors = append(authors, Author{Email: sanitizeFn(a[0].Data, ConstructText, "")})
		}
	}
	for _, a := range getTags(NamespaceDC11, "creator") {
		authors = append(authors, Author{Name: sanitizeFn(a.Data, ConstructText, "")})
	}
	for _, a := range getTags(NamespaceDC10, "creator") {
		authors = append(authors, Author{Name: sanitizeFn(a.Data, ConstructText, "")})
	}
	for _, a := range getTags(NamespaceITunes, "author") {
		authors = append(authors, Author{Name: sanitizeFn(a.Data, ConstructText, "")})
	}
	return uniqueAuthors(authors)
}

func collectContributors(
	getTags func(ns, tag string) []*Element,
	getBase func(elem *Element) string,
	sanitizeFn func(data string, ct ConstructType, base string) string,
) []Author {
	var list []Author
	for _, c := range getTags(NamespaceAtom10, "contributor") {
		var name, uri, email string
		if n := c.Children(NamespaceAtom10, "name"); len(n) > 0 {
			name = sanitizeFn(n[0].Data, ConstructText, "")
		}
		if u := c.Children(NamespaceAtom10, "uri"); len(u) > 0 {
			uri = sanitizeFn(u[0].Data, ConstructIRI, getBase(u[0]))
		}
		if e := c.Children(NamespaceAtom10, "email"); len(e) > 0 {
			email = sanitizeFn(e[0].Data, ConstructText, "")
		}
		if name != "" || email != "" || uri != "" {
			list = append(list, Author{Name: name, Link: uri, Email: email})
		}
	}
	for _, c := range getTags(NamespaceAtom03, "contributor") {
		var name, uri, email string
		if n := c.Children(NamespaceAtom03, "name"); len(n) > 0 {
			name = sanitizeFn(n[0].Data, ConstructText, "")
		}
		if u := c.Children(NamespaceAtom03, "url"); len(u) > 0 {
			uri = sanitizeFn(u[0].Data, ConstructIRI, getBase(u[0]))
		}
		if e := c.Children(NamespaceAtom03, "email"); len(e) > 0 {
			email = sanitizeFn(e[0].Data, ConstructText, "")
		}
		if name != "" || email != "" || uri != "" {
			list = append(list, Author{Name: name, Link: uri, Email: email})
		}
	}
	return uniqueAuthors(list)
}

func collectCategories(
	getTags func(ns, tag string) []*Element,
	sanitizeFn func(data string, ct ConstructType, base string) string,
	withType bool,
) []Category {
	var cats []Category
	catType := ""
	subjType := ""
	if withType {
		catType = "category"
		subjType = "subject"
	}
	for _, c := range getTags(NamespaceAtom10, "category") {
		var term, scheme, label string
		if v, ok := c.Attr("", "term"); ok {
			term = sanitizeFn(v, ConstructText, "")
		}
		if v, ok := c.Attr("", "scheme"); ok {
			scheme = sanitizeFn(v, ConstructText, "")
		}
		if v, ok := c.Attr("", "label"); ok {
			label = sanitizeFn(v, ConstructText, "")
		}
		cats = append(cats, Category{Term: term, Scheme: scheme, Label: label, Type: catType})
	}
	for _, c := range getTags(NamespaceRSS20, "category") {
		term := sanitizeFn(c.Data, ConstructText, "")
		var scheme string
		if v, ok := c.Attr("", "domain"); ok {
			scheme = sanitizeFn(v, ConstructText, "")
		}
		cats = append(cats, Category{Term: term, Scheme: scheme, Type: catType})
	}
	for _, c := range getTags(NamespaceDC11, "subject") {
		cats = append(cats, Category{Term: sanitizeFn(c.Data, ConstructText, ""), Type: subjType})
	}
	for _, c := range getTags(NamespaceDC10, "subject") {
		cats = append(cats, Category{Term: sanitizeFn(c.Data, ConstructText, ""), Type: subjType})
	}
	return uniqueCategories(cats)
}

func uniqueAuthors(in []Author) []Author {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[Author]struct{}, len(in))
	out := make([]Author, 0, len(in))
	for _, a := range in {
		if _, dup := seen[a]; dup {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	return out
}

func uniqueCategories(in []Category) []Category {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[Category]struct{}, len(in))
	out := make([]Category, 0, len(in))
	for _, c := range in {
		if _, dup := seen[c]; dup {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}
