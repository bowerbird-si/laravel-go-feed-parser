// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// Item represents a single entry/item in a parsed [Feed].
//
// PHP equivalent: SimplePie\Item.
type Item struct {
	feed      *Feed
	elem      *Element
	sanitizer *Sanitizer

	titleCached      bool
	title            string
	linksCached      bool
	linksMap         map[string][]string
	dateCached       bool
	rawDate          string
	parsedDate       *time.Time
	updatedCached    bool
	rawUpdatedDate   string
	parsedUpdated    *time.Time
	enclosuresCached bool
	enclosures       []Enclosure
	thumbCached      bool
	thumb            *Thumbnail
}

// Feed returns the parent [*Feed] containing this item.
//
// PHP equivalent: SimplePie\Item::get_feed().
func (it *Item) Feed() *Feed {
	if it == nil {
		return nil
	}
	return it.feed
}

// ItemTags returns raw child elements of this item matching namespace and tag.
//
// PHP equivalent: SimplePie\Item::get_item_tags().
func (it *Item) ItemTags(namespace, tag string) []*Element {
	if it == nil || it.elem == nil {
		return nil
	}
	return it.elem.Children(namespace, tag)
}

func (it *Item) getOwnBase(elem *Element) string {
	if elem != nil && elem.XMLBaseExplicit && elem.XMLBase != "" {
		return elem.XMLBase
	}
	return it.feed.Base(nil)
}

// Base returns the base URL for resolving relative URLs inside elem.
//
// PHP equivalent: SimplePie\Item::get_base().
func (it *Item) Base(elem *Element) string {
	if elem != nil && elem.XMLBaseExplicit && elem.XMLBase != "" {
		return elem.XMLBase
	}
	if link := it.Permalink(); link != "" {
		return link
	}
	return it.feed.Base(elem)
}

func (it *Item) sanitize(data string, ct ConstructType, base string) string {
	if it.sanitizer != nil {
		return it.sanitizer.Sanitize(data, ct, base)
	}
	return it.feed.sanitize(data, ct, base)
}

func (it *Item) activeSanitizer() *Sanitizer {
	if it.sanitizer != nil {
		return it.sanitizer
	}
	if it.feed != nil && it.feed.sanitizer != nil {
		return it.feed.sanitizer
	}
	return NewSanitizer()
}

// ID returns the unique identifier for the item (`<atom:id>`, `<guid>`,
// `<dc:identifier>`, or `rdf:about`). When forceHash is true or no explicit ID
// is present, it computes an MD5 hash of `permalink + title + content` matching
// SimplePie's default fallback.
//
// PHP equivalent: SimplePie\Item::get_id().
func (it *Item) ID(forceHash bool) string {
	return it.IDWithHash(forceHash, md5Hex)
}

// IDWithHash behaves like [Item.ID] with a custom hash function. Passing a nil
// hashFn disables the hash fallback and returns "" when no explicit ID exists.
//
// PHP equivalent: SimplePie\Item::get_id($hash, $fn).
func (it *Item) IDWithHash(forceHash bool, hashFn func(string) string) string {
	if !forceHash {
		if tags := it.ItemTags(NamespaceAtom10, "id"); len(tags) > 0 {
			return it.sanitize(tags[0].Data, ConstructText, "")
		}
		if tags := it.ItemTags(NamespaceAtom03, "id"); len(tags) > 0 {
			return it.sanitize(tags[0].Data, ConstructText, "")
		}
		if tags := it.ItemTags(NamespaceRSS20, "guid"); len(tags) > 0 {
			return it.sanitize(tags[0].Data, ConstructText, "")
		}
		if tags := it.ItemTags(NamespaceDC11, "identifier"); len(tags) > 0 {
			return it.sanitize(tags[0].Data, ConstructText, "")
		}
		if tags := it.ItemTags(NamespaceDC10, "identifier"); len(tags) > 0 {
			return it.sanitize(tags[0].Data, ConstructText, "")
		}
		if about, ok := it.elem.Attr(NamespaceRDF, "about"); ok {
			return it.sanitize(about, ConstructText, "")
		}
	}
	if hashFn == nil {
		return ""
	}
	return hashFn(it.Permalink() + it.Title() + it.Content(false))
}

func md5Hex(s string) string {
	sum := md5.Sum([]byte(s))
	return hex.EncodeToString(sum[:])
}

// Title returns the item title (`<atom:title>`, `<title>`, or `<dc:title>`).
//
// PHP equivalent: SimplePie\Item::get_title().
func (it *Item) Title() string {
	if it.titleCached {
		return it.title
	}
	it.titleCached = true
	switch {
	case len(it.ItemTags(NamespaceAtom10, "title")) > 0:
		t := it.ItemTags(NamespaceAtom10, "title")[0]
		it.title = it.sanitize(t.Data, atom10ConstructType(t.Attribs), it.Base(t))
	case len(it.ItemTags(NamespaceAtom03, "title")) > 0:
		t := it.ItemTags(NamespaceAtom03, "title")[0]
		it.title = it.sanitize(t.Data, atom03ConstructType(t.Attribs), it.Base(t))
	case len(it.ItemTags(NamespaceRSS10, "title")) > 0:
		t := it.ItemTags(NamespaceRSS10, "title")[0]
		it.title = it.sanitize(t.Data, ConstructMaybeHTML, it.Base(t))
	case len(it.ItemTags(NamespaceRSS090, "title")) > 0:
		t := it.ItemTags(NamespaceRSS090, "title")[0]
		it.title = it.sanitize(t.Data, ConstructMaybeHTML, it.Base(t))
	case len(it.ItemTags(NamespaceRSS20, "title")) > 0:
		t := it.ItemTags(NamespaceRSS20, "title")[0]
		it.title = it.sanitize(t.Data, ConstructMaybeHTML, it.Base(t))
	case len(it.ItemTags(NamespaceDC11, "title")) > 0:
		t := it.ItemTags(NamespaceDC11, "title")[0]
		it.title = it.sanitize(t.Data, ConstructText, "")
	case len(it.ItemTags(NamespaceDC10, "title")) > 0:
		t := it.ItemTags(NamespaceDC10, "title")[0]
		it.title = it.sanitize(t.Data, ConstructText, "")
	}
	return it.title
}

// Description returns the item summary/description, falling back to full
// content unless descriptionOnly is true.
//
// PHP equivalent: SimplePie\Item::get_description().
func (it *Item) Description(descriptionOnly bool) string {
	if tags := it.ItemTags(NamespaceAtom10, "summary"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceAtom03, "summary"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceRSS10, "description"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructMaybeHTML, it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceRSS20, "description"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructHTML, it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceDC11, "description"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructText, ""); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceDC10, "description"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructText, ""); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceITunes, "summary"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructHTML, it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceITunes, "subtitle"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructText, ""); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceRSS090, "description"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructHTML, ""); s != "" {
			return s
		}
	}
	if !descriptionOnly {
		return it.Content(true)
	}
	return ""
}

// Content returns the full item content (`<atom:content>` or `<content:encoded>`),
// falling back to [Item.Description] unless contentOnly is true.
//
// PHP equivalent: SimplePie\Item::get_content().
func (it *Item) Content(contentOnly bool) string {
	if tags := it.ItemTags(NamespaceAtom10, "content"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, atom10ContentConstructType(tags[0].Attribs), it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceAtom03, "content"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), it.Base(tags[0])); s != "" {
			return s
		}
	}
	if tags := it.ItemTags(NamespaceRSS10ModulesContent, "encoded"); len(tags) > 0 {
		if s := it.sanitize(tags[0].Data, ConstructHTML, it.Base(tags[0])); s != "" {
			return s
		}
	}
	if !contentOnly {
		return it.Description(true)
	}
	return ""
}

// Thumbnail returns the item's `<media:thumbnail>` metadata, or nil if absent.
//
// PHP equivalent: SimplePie\Item::get_thumbnail().
func (it *Item) Thumbnail() *Thumbnail {
	if it.thumbCached {
		if it.thumb == nil {
			return nil
		}
		cp := *it.thumb
		return &cp
	}
	it.thumbCached = true
	if tags := it.ItemTags(NamespaceMediaRSS, "thumbnail"); len(tags) > 0 {
		u, ok := tags[0].Attr("", "url")
		if ok && u != "" {
			h, _ := tags[0].Attr("", "height")
			w, _ := tags[0].Attr("", "width")
			tm, _ := tags[0].Attr("", "time")
			it.thumb = &Thumbnail{
				URL:    it.sanitize(u, ConstructIRI, it.Base(tags[0])),
				Height: h,
				Width:  w,
				Time:   tm,
			}
		}
	}
	if it.thumb == nil {
		return nil
	}
	cp := *it.thumb
	return &cp
}

// Date returns the parsed UTC publication date (`<atom:published>`, `<pubDate>`,
// `<dc:date>`, `<atom:updated>`, `<atom:issued>`, `<atom:created>`, or
// `<atom:modified>`), or nil if absent or unparseable.
//
// PHP equivalent: SimplePie\Item::get_date() / SimplePie\Item::get_gmdate().
func (it *Item) Date() *time.Time {
	it.ensureDate()
	if it.parsedDate == nil {
		return nil
	}
	t := *it.parsedDate
	return &t
}

// RawDate returns the sanitised raw date string from the feed element.
//
// PHP equivalent: SimplePie\Item::get_date(”).
func (it *Item) RawDate() string {
	it.ensureDate()
	if it.rawDate == "" {
		return ""
	}
	return it.sanitize(it.rawDate, ConstructText, "")
}

func (it *Item) ensureDate() {
	if it.dateCached {
		return
	}
	it.dateCached = true
	var raw string
	switch {
	case len(it.ItemTags(NamespaceAtom10, "published")) > 0:
		raw = it.ItemTags(NamespaceAtom10, "published")[0].Data
	case len(it.ItemTags(NamespaceRSS20, "pubDate")) > 0:
		raw = it.ItemTags(NamespaceRSS20, "pubDate")[0].Data
	case len(it.ItemTags(NamespaceDC11, "date")) > 0:
		raw = it.ItemTags(NamespaceDC11, "date")[0].Data
	case len(it.ItemTags(NamespaceDC10, "date")) > 0:
		raw = it.ItemTags(NamespaceDC10, "date")[0].Data
	case len(it.ItemTags(NamespaceAtom10, "updated")) > 0:
		raw = it.ItemTags(NamespaceAtom10, "updated")[0].Data
	case len(it.ItemTags(NamespaceAtom03, "issued")) > 0:
		raw = it.ItemTags(NamespaceAtom03, "issued")[0].Data
	case len(it.ItemTags(NamespaceAtom03, "created")) > 0:
		raw = it.ItemTags(NamespaceAtom03, "created")[0].Data
	case len(it.ItemTags(NamespaceAtom03, "modified")) > 0:
		raw = it.ItemTags(NamespaceAtom03, "modified")[0].Data
	}
	if raw == "" {
		return
	}
	it.rawDate = raw
	dp := defaultDateParser
	if it.feed != nil && it.feed.dateParser != nil {
		dp = it.feed.dateParser
	}
	if t, ok := dp.Parse(raw); ok {
		it.parsedDate = &t
	}
}

// UpdatedDate returns the parsed UTC `<atom:updated>` timestamp, or nil if absent.
//
// PHP equivalent: SimplePie\Item::get_updated_date() / get_updated_gmdate().
func (it *Item) UpdatedDate() *time.Time {
	it.ensureUpdatedDate()
	if it.parsedUpdated == nil {
		return nil
	}
	t := *it.parsedUpdated
	return &t
}

// RawUpdatedDate returns the sanitised raw `<atom:updated>` string.
//
// PHP equivalent: SimplePie\Item::get_updated_date(”).
func (it *Item) RawUpdatedDate() string {
	it.ensureUpdatedDate()
	if it.rawUpdatedDate == "" {
		return ""
	}
	return it.sanitize(it.rawUpdatedDate, ConstructText, "")
}

func (it *Item) ensureUpdatedDate() {
	if it.updatedCached {
		return
	}
	it.updatedCached = true
	if tags := it.ItemTags(NamespaceAtom10, "updated"); len(tags) > 0 && tags[0].Data != "" {
		it.rawUpdatedDate = tags[0].Data
		dp := defaultDateParser
		if it.feed != nil && it.feed.dateParser != nil {
			dp = it.feed.dateParser
		}
		if t, ok := dp.Parse(it.rawUpdatedDate); ok {
			it.parsedUpdated = &t
		}
	}
}

// Permalink returns the item's first alternate link, falling back to the first
// enclosure's link if no alternate link exists.
//
// PHP equivalent: SimplePie\Item::get_permalink().
func (it *Item) Permalink() string {
	if link := it.Link(0, "alternate"); link != "" {
		return link
	}
	if enc := it.Enclosure(0); enc != nil {
		return enc.Link
	}
	return ""
}

// Link returns the index-th link matching rel (default "alternate" when empty).
//
// PHP equivalent: SimplePie\Item::get_link().
func (it *Item) Link(index int, rel string) string {
	links := it.Links(rel)
	if index < 0 || index >= len(links) {
		return ""
	}
	return links[index]
}

// Links returns all item links matching rel (default "alternate" when empty).
//
// PHP equivalent: SimplePie\Item::get_links().
func (it *Item) Links(rel string) []string {
	if rel == "" {
		rel = "alternate"
	}
	if !it.linksCached {
		it.linksCached = true
		it.linksMap = collectLinks(it.ItemTags, it.getOwnBase, it.sanitize, true)
	}
	if res := it.linksMap[rel]; len(res) > 0 {
		cp := make([]string, len(res))
		copy(cp, res)
		return cp
	}
	return nil
}

// Author returns the index-th author for the item, or nil if out of range.
//
// PHP equivalent: SimplePie\Item::get_author().
func (it *Item) Author(index int) *Author {
	authors := it.Authors()
	if index < 0 || index >= len(authors) {
		return nil
	}
	a := authors[index]
	return &a
}

// Authors returns all authors for the item, falling back to `<atom:source>`
// authors and then feed-level authors (matching SimplePie\Item::get_authors()).
func (it *Item) Authors() []Author {
	if authors := collectAuthors(it.ItemTags, it.Base, it.sanitize, true); len(authors) > 0 {
		return authors
	}
	if src := it.Source(); src != nil {
		if authors := src.Authors(); len(authors) > 0 {
			return authors
		}
	}
	if it.feed != nil {
		return it.feed.Authors()
	}
	return nil
}

// Contributor returns the index-th contributor for the item, or nil.
//
// PHP equivalent: SimplePie\Item::get_contributor().
func (it *Item) Contributor(index int) *Author {
	list := it.Contributors()
	if index < 0 || index >= len(list) {
		return nil
	}
	c := list[index]
	return &c
}

// Contributors returns all `<atom:contributor>` entries for the item.
//
// PHP equivalent: SimplePie\Item::get_contributors().
func (it *Item) Contributors() []Author {
	return collectContributors(it.ItemTags, it.Base, it.sanitize)
}

// Category returns the index-th category for the item, or nil.
//
// PHP equivalent: SimplePie\Item::get_category().
func (it *Item) Category(index int) *Category {
	cats := it.Categories()
	if index < 0 || index >= len(cats) {
		return nil
	}
	c := cats[index]
	return &c
}

// Categories returns all categories and `<dc:subject>` entries for the item.
//
// PHP equivalent: SimplePie\Item::get_categories().
func (it *Item) Categories() []Category {
	return collectCategories(it.ItemTags, it.sanitize, true)
}

// Copyright returns the item copyright notice (`<atom:rights>` or `<dc:rights>`).
//
// PHP equivalent: SimplePie\Item::get_copyright().
func (it *Item) Copyright() string {
	if tags := it.ItemTags(NamespaceAtom10, "rights"); len(tags) > 0 {
		return it.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), it.Base(tags[0]))
	}
	if tags := it.ItemTags(NamespaceDC11, "rights"); len(tags) > 0 {
		return it.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := it.ItemTags(NamespaceDC10, "rights"); len(tags) > 0 {
		return it.sanitize(tags[0].Data, ConstructText, "")
	}
	return ""
}

// Latitude returns the item's latitude from `<geo:lat>` or `<georss:point>`.
//
// PHP equivalent: SimplePie\Item::get_latitude().
func (it *Item) Latitude() *float64 {
	return extractLatitude(it.ItemTags)
}

// Longitude returns the item's longitude from `<geo:long>`, `<geo:lon>`, or `<georss:point>`.
//
// PHP equivalent: SimplePie\Item::get_longitude().
func (it *Item) Longitude() *float64 {
	return extractLongitude(it.ItemTags)
}

// Source returns the item's `<atom:source>`, or nil if absent.
//
// PHP equivalent: SimplePie\Item::get_source().
func (it *Item) Source() *Source {
	if tags := it.ItemTags(NamespaceAtom10, "source"); len(tags) > 0 {
		return &Source{item: it, elem: tags[0]}
	}
	return nil
}

// Enclosure returns the index-th enclosure for the item, or nil.
//
// PHP equivalent: SimplePie\Item::get_enclosure().
func (it *Item) Enclosure(index int) *Enclosure {
	encs := it.Enclosures()
	if index < 0 || index >= len(encs) {
		return nil
	}
	e := encs[index]
	return &e
}

// Enclosures returns all enclosures for the item from Media RSS (`media:group` /
// `media:content`), Atom `<link rel="enclosure">`, RSS `<enclosure>`, and
// inherited Media RSS / iTunes metadata.
//
// PHP equivalent: SimplePie\Item::get_enclosures().
func (it *Item) Enclosures() []Enclosure {
	if it.enclosuresCached {
		if len(it.enclosures) == 0 {
			return nil
		}
		cp := make([]Enclosure, len(it.enclosures))
		copy(cp, it.enclosures)
		return cp
	}
	it.enclosuresCached = true

	parent := it.feed

	// Inherited item/channel Media RSS & iTunes properties.
	captionsParent := it.extractCaptions(it.ItemTags(NamespaceMediaRSS, "text"))
	if len(captionsParent) == 0 && parent != nil {
		captionsParent = it.extractCaptions(parent.ChannelTags(NamespaceMediaRSS, "text"))
	}

	var categoriesParent []Category
	categoriesParent = append(categoriesParent, it.extractMediaCategories(it.ItemTags(NamespaceMediaRSS, "category"))...)
	if parent != nil {
		categoriesParent = append(categoriesParent, it.extractMediaCategories(parent.ChannelTags(NamespaceMediaRSS, "category"))...)
		categoriesParent = append(categoriesParent, it.extractITunesCategories(parent.ChannelTags(NamespaceITunes, "category"))...)
	}
	categoriesParent = uniqueCategories(categoriesParent)

	copyrightParent := it.extractMediaCopyright(it.ItemTags(NamespaceMediaRSS, "copyright"))
	if copyrightParent == nil && parent != nil {
		copyrightParent = it.extractMediaCopyright(parent.ChannelTags(NamespaceMediaRSS, "copyright"))
	}

	creditsParent := it.extractCredits(it.ItemTags(NamespaceMediaRSS, "credit"))
	if len(creditsParent) == 0 && parent != nil {
		creditsParent = it.extractCredits(parent.ChannelTags(NamespaceMediaRSS, "credit"))
	}

	descriptionParent := ""
	if tags := it.ItemTags(NamespaceMediaRSS, "description"); len(tags) > 0 {
		descriptionParent = it.sanitize(tags[0].Data, ConstructText, "")
	} else if parent != nil {
		if tags := parent.ChannelTags(NamespaceMediaRSS, "description"); len(tags) > 0 {
			descriptionParent = it.sanitize(tags[0].Data, ConstructText, "")
		}
	}

	var durationParent *int
	if tags := it.ItemTags(NamespaceITunes, "duration"); len(tags) > 0 {
		secs := parseITunesDuration(it.sanitize(tags[0].Data, ConstructText, ""))
		durationParent = &secs
	}

	hashesParent := it.extractHashes(it.ItemTags(NamespaceMediaRSS, "hash"))
	if len(hashesParent) == 0 && parent != nil {
		hashesParent = it.extractHashes(parent.ChannelTags(NamespaceMediaRSS, "hash"))
	}

	keywordsParent := it.extractKeywords(it.ItemTags(NamespaceMediaRSS, "keywords"))
	if len(keywordsParent) == 0 {
		keywordsParent = it.extractKeywords(it.ItemTags(NamespaceITunes, "keywords"))
	}
	if len(keywordsParent) == 0 && parent != nil {
		keywordsParent = it.extractKeywords(parent.ChannelTags(NamespaceMediaRSS, "keywords"))
	}
	if len(keywordsParent) == 0 && parent != nil {
		keywordsParent = it.extractKeywords(parent.ChannelTags(NamespaceITunes, "keywords"))
	}

	playerParent := it.extractPlayer(it.ItemTags(NamespaceMediaRSS, "player"))
	if playerParent == "" && parent != nil {
		playerParent = it.extractPlayer(parent.ChannelTags(NamespaceMediaRSS, "player"))
	}

	ratingsParent := it.extractMediaRatings(it.ItemTags(NamespaceMediaRSS, "rating"))
	if len(ratingsParent) == 0 {
		ratingsParent = it.extractITunesExplicit(it.ItemTags(NamespaceITunes, "explicit"))
	}
	if len(ratingsParent) == 0 && parent != nil {
		ratingsParent = it.extractMediaRatings(parent.ChannelTags(NamespaceMediaRSS, "rating"))
	}
	if len(ratingsParent) == 0 && parent != nil {
		ratingsParent = it.extractITunesExplicit(parent.ChannelTags(NamespaceITunes, "explicit"))
	}

	restrictionsParent := it.extractMediaRestrictions(it.ItemTags(NamespaceMediaRSS, "restriction"))
	if len(restrictionsParent) == 0 {
		restrictionsParent = it.extractITunesBlock(it.ItemTags(NamespaceITunes, "block"))
	}
	if len(restrictionsParent) == 0 && parent != nil {
		restrictionsParent = it.extractMediaRestrictions(parent.ChannelTags(NamespaceMediaRSS, "restriction"))
	}
	if len(restrictionsParent) == 0 && parent != nil {
		restrictionsParent = it.extractITunesBlock(parent.ChannelTags(NamespaceITunes, "block"))
	}
	if len(restrictionsParent) == 0 {
		restrictionsParent = []Restriction{{Relationship: RestrictionRelationshipAllow, Value: "default"}}
	}

	thumbnailsParent := it.extractThumbnails(it.ItemTags(NamespaceMediaRSS, "thumbnail"))
	if len(thumbnailsParent) == 0 && parent != nil {
		thumbnailsParent = it.extractThumbnails(parent.ChannelTags(NamespaceMediaRSS, "thumbnail"))
	}

	titleParent := ""
	if tags := it.ItemTags(NamespaceMediaRSS, "title"); len(tags) > 0 {
		titleParent = it.sanitize(tags[0].Data, ConstructText, "")
	} else if parent != nil {
		if tags := parent.ChannelTags(NamespaceMediaRSS, "title"); len(tags) > 0 {
			titleParent = it.sanitize(tags[0].Data, ConstructText, "")
		}
	}

	const maxCategoriesPerEnclosure = 64

	type groupMeta struct {
		captions     []Caption
		categories   []Category
		copyright    *Copyright
		credits      []Credit
		description  string
		hashes       []string
		keywords     []string
		player       string
		ratings      []Rating
		restrictions []Restriction
		thumbnails   []string
		title        string
	}

	extractGroupMeta := func(group *Element) *groupMeta {
		if group == nil {
			return nil
		}
		gm := &groupMeta{
			captions:     it.extractCaptions(group.Children(NamespaceMediaRSS, "text")),
			categories:   it.extractMediaCategories(group.Children(NamespaceMediaRSS, "category")),
			copyright:    it.extractMediaCopyright(group.Children(NamespaceMediaRSS, "copyright")),
			credits:      it.extractCredits(group.Children(NamespaceMediaRSS, "credit")),
			hashes:       it.extractHashes(group.Children(NamespaceMediaRSS, "hash")),
			keywords:     it.extractKeywords(group.Children(NamespaceMediaRSS, "keywords")),
			player:       it.extractPlayer(group.Children(NamespaceMediaRSS, "player")),
			ratings:      it.extractMediaRatings(group.Children(NamespaceMediaRSS, "rating")),
			restrictions: it.extractMediaRestrictions(group.Children(NamespaceMediaRSS, "restriction")),
			thumbnails:   it.extractThumbnails(group.Children(NamespaceMediaRSS, "thumbnail")),
		}
		if ds := group.Children(NamespaceMediaRSS, "description"); len(ds) > 0 {
			gm.description = it.sanitize(ds[0].Data, ConstructText, "")
		}
		if tt := group.Children(NamespaceMediaRSS, "title"); len(tt) > 0 {
			gm.title = it.sanitize(tt[0].Data, ConstructText, "")
		}
		return gm
	}

	buildMediaContent := func(content *Element, gm *groupMeta) Enclosure {
		enc := Enclosure{}
		if v, ok := content.Attr("", "bitrate"); ok {
			enc.Bitrate = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "channels"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(it.sanitize(v, ConstructText, ""))); err == nil {
				enc.Channels = &n
			}
		}
		if v, ok := content.Attr("", "duration"); ok {
			if n, err := strconv.Atoi(strings.TrimSpace(it.sanitize(v, ConstructText, ""))); err == nil {
				enc.Duration = &n
			}
		} else if durationParent != nil {
			d := *durationParent
			enc.Duration = &d
		}
		if v, ok := content.Attr("", "expression"); ok {
			enc.Expression = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "framerate"); ok {
			enc.Framerate = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "height"); ok {
			enc.Height = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "lang"); ok {
			enc.Language = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "fileSize"); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			enc.Length = &n
		}
		if v, ok := content.Attr("", "medium"); ok {
			enc.Medium = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "samplingrate"); ok {
			enc.SamplingRate = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "type"); ok {
			enc.Type = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "width"); ok {
			enc.Width = it.sanitize(v, ConstructText, "")
		}
		if v, ok := content.Attr("", "url"); ok {
			enc.Link = it.sanitize(v, ConstructIRI, it.getOwnBase(content))
		}

		// Priority: media:content > pre-extracted media:group > item/channel parent.
		if c := it.extractCaptions(content.Children(NamespaceMediaRSS, "text")); len(c) > 0 {
			enc.Captions = c
		} else if gm != nil && len(gm.captions) > 0 {
			enc.Captions = gm.captions
		} else {
			enc.Captions = captionsParent
		}

		localCats := it.extractMediaCategories(content.Children(NamespaceMediaRSS, "category"))
		if gm != nil && len(gm.categories) > 0 {
			localCats = append(localCats, gm.categories...)
		}
		if len(localCats) == 0 {
			enc.Categories = categoriesParent
		} else {
			capLen := min(len(localCats)+len(categoriesParent), maxCategoriesPerEnclosure)
			cats := make([]Category, 0, capLen)
			for _, c := range localCats {
				if len(cats) >= maxCategoriesPerEnclosure {
					break
				}
				cats = append(cats, c)
			}
			for _, c := range categoriesParent {
				if len(cats) >= maxCategoriesPerEnclosure {
					break
				}
				cats = append(cats, c)
			}
			enc.Categories = uniqueCategories(cats)
		}

		if cp := it.extractMediaCopyright(content.Children(NamespaceMediaRSS, "copyright")); cp != nil {
			enc.Copyright = cp
		} else if gm != nil && gm.copyright != nil {
			enc.Copyright = gm.copyright
		} else {
			enc.Copyright = copyrightParent
		}

		if cr := it.extractCredits(content.Children(NamespaceMediaRSS, "credit")); len(cr) > 0 {
			enc.Credits = cr
		} else if gm != nil && len(gm.credits) > 0 {
			enc.Credits = gm.credits
		} else {
			enc.Credits = creditsParent
		}

		if ds := content.Children(NamespaceMediaRSS, "description"); len(ds) > 0 {
			enc.Description = it.sanitize(ds[0].Data, ConstructText, "")
		} else if gm != nil && gm.description != "" {
			enc.Description = gm.description
		} else {
			enc.Description = descriptionParent
		}

		if hs := it.extractHashes(content.Children(NamespaceMediaRSS, "hash")); len(hs) > 0 {
			enc.Hashes = hs
		} else if gm != nil && len(gm.hashes) > 0 {
			enc.Hashes = gm.hashes
		} else {
			enc.Hashes = hashesParent
		}

		if kw := it.extractKeywords(content.Children(NamespaceMediaRSS, "keywords")); len(kw) > 0 {
			enc.Keywords = kw
		} else if gm != nil && len(gm.keywords) > 0 {
			enc.Keywords = gm.keywords
		} else {
			enc.Keywords = keywordsParent
		}

		if pl := it.extractPlayer(content.Children(NamespaceMediaRSS, "player")); pl != "" {
			enc.Player = pl
		} else if gm != nil && gm.player != "" {
			enc.Player = gm.player
		} else {
			enc.Player = playerParent
		}

		if rt := it.extractMediaRatings(content.Children(NamespaceMediaRSS, "rating")); len(rt) > 0 {
			enc.Ratings = rt
		} else if gm != nil && len(gm.ratings) > 0 {
			enc.Ratings = gm.ratings
		} else {
			enc.Ratings = ratingsParent
		}

		if rs := it.extractMediaRestrictions(content.Children(NamespaceMediaRSS, "restriction")); len(rs) > 0 {
			enc.Restrictions = rs
		} else if gm != nil && len(gm.restrictions) > 0 {
			enc.Restrictions = gm.restrictions
		} else {
			enc.Restrictions = restrictionsParent
		}

		if th := it.extractThumbnails(content.Children(NamespaceMediaRSS, "thumbnail")); len(th) > 0 {
			enc.Thumbnails = th
		} else if gm != nil && len(gm.thumbnails) > 0 {
			enc.Thumbnails = gm.thumbnails
		} else {
			enc.Thumbnails = thumbnailsParent
		}

		if tt := content.Children(NamespaceMediaRSS, "title"); len(tt) > 0 {
			enc.Title = it.sanitize(tt[0].Data, ConstructText, "")
		} else if gm != nil && gm.title != "" {
			enc.Title = gm.title
		} else {
			enc.Title = titleParent
		}

		return newEnclosure(enc)
	}

	maxEnc := DefaultLimits().MaxEnclosuresPerItem
	if it.feed != nil && it.feed.maxEnclosures > 0 {
		maxEnc = it.feed.maxEnclosures
	}
	var list []Enclosure

	// 1. media:group -> media:content (extract group metadata once per group)
	for _, group := range it.ItemTags(NamespaceMediaRSS, "group") {
		if len(list) >= maxEnc {
			break
		}
		gm := extractGroupMeta(group)
		for _, content := range group.Children(NamespaceMediaRSS, "content") {
			if len(list) >= maxEnc {
				break
			}
			if _, ok := content.Attr("", "url"); ok {
				list = append(list, buildMediaContent(content, gm))
			}
		}
	}

	// 2. Standalone media:content
	for _, content := range it.ItemTags(NamespaceMediaRSS, "content") {
		if len(list) >= maxEnc {
			break
		}
		_, hasURL := content.Attr("", "url")
		hasPlayer := len(content.Children(NamespaceMediaRSS, "player")) > 0
		if hasURL || hasPlayer {
			list = append(list, buildMediaContent(content, nil))
		}
	}

	// 3. Atom 1.0 <link rel="enclosure">
	for _, link := range it.ItemTags(NamespaceAtom10, "link") {
		if len(list) >= maxEnc {
			break
		}
		href, hasHref := link.Attr("", "href")
		rel, _ := link.Attr("", "rel")
		if hasHref && rel == "enclosure" {
			enc := Enclosure{
				Link:         it.sanitize(href, ConstructIRI, it.getOwnBase(link)),
				Captions:     captionsParent,
				Categories:   categoriesParent,
				Copyright:    copyrightParent,
				Credits:      creditsParent,
				Description:  descriptionParent,
				Duration:     durationParent,
				Hashes:       hashesParent,
				Keywords:     keywordsParent,
				Player:       playerParent,
				Ratings:      ratingsParent,
				Restrictions: restrictionsParent,
				Thumbnails:   thumbnailsParent,
				Title:        titleParent,
			}
			if v, ok := link.Attr("", "type"); ok {
				enc.Type = it.sanitize(v, ConstructText, "")
			}
			if v, ok := link.Attr("", "length"); ok {
				n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
				enc.Length = &n
			}
			if v, ok := link.Attr("", "title"); ok {
				enc.Title = it.sanitize(v, ConstructText, "")
			}
			list = append(list, newEnclosure(enc))
		}
	}

	// 4. Atom 0.3 <link rel="enclosure">
	for _, link := range it.ItemTags(NamespaceAtom03, "link") {
		if len(list) >= maxEnc {
			break
		}
		href, hasHref := link.Attr("", "href")
		rel, _ := link.Attr("", "rel")
		if hasHref && rel == "enclosure" {
			enc := Enclosure{
				Link:         it.sanitize(href, ConstructIRI, it.getOwnBase(link)),
				Captions:     captionsParent,
				Categories:   categoriesParent,
				Copyright:    copyrightParent,
				Credits:      creditsParent,
				Description:  descriptionParent,
				Duration:     durationParent,
				Hashes:       hashesParent,
				Keywords:     keywordsParent,
				Player:       playerParent,
				Ratings:      ratingsParent,
				Restrictions: restrictionsParent,
				Thumbnails:   thumbnailsParent,
				Title:        titleParent,
			}
			if v, ok := link.Attr("", "type"); ok {
				enc.Type = it.sanitize(v, ConstructText, "")
			}
			if v, ok := link.Attr("", "length"); ok {
				n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
				enc.Length = &n
			}
			list = append(list, newEnclosure(enc))
		}
	}

	// 5. RSS 2.0 <enclosure>
	for _, e := range it.ItemTags(NamespaceRSS20, "enclosure") {
		if len(list) >= maxEnc {
			break
		}
		u, hasURL := e.Attr("", "url")
		if !hasURL {
			continue
		}
		sanitizedURL := it.sanitize(u, ConstructIRI, it.getOwnBase(e))
		sanitizedURL = it.activeSanitizer().HTTPSURL(sanitizedURL)
		enc := Enclosure{
			Link:         sanitizedURL,
			Captions:     captionsParent,
			Categories:   categoriesParent,
			Copyright:    copyrightParent,
			Credits:      creditsParent,
			Description:  descriptionParent,
			Duration:     durationParent,
			Hashes:       hashesParent,
			Keywords:     keywordsParent,
			Player:       playerParent,
			Ratings:      ratingsParent,
			Restrictions: restrictionsParent,
			Thumbnails:   thumbnailsParent,
			Title:        titleParent,
		}
		if v, ok := e.Attr("", "type"); ok {
			enc.Type = it.sanitize(v, ConstructText, "")
		}
		if v, ok := e.Attr("", "length"); ok {
			n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			enc.Length = &n
		}
		list = append(list, newEnclosure(enc))
	}

	// 6. Fallback metadata-only enclosure when item/channel has Media RSS / iTunes metadata without explicit enclosure tag.
	if len(list) == 0 && (len(captionsParent) > 0 || len(categoriesParent) > 0 || copyrightParent != nil ||
		len(creditsParent) > 0 || descriptionParent != "" || durationParent != nil || len(hashesParent) > 0 ||
		len(keywordsParent) > 0 || playerParent != "" || len(ratingsParent) > 0 || len(thumbnailsParent) > 0 ||
		titleParent != "") {
		list = append(list, newEnclosure(Enclosure{
			Captions:     captionsParent,
			Categories:   categoriesParent,
			Copyright:    copyrightParent,
			Credits:      creditsParent,
			Description:  descriptionParent,
			Duration:     durationParent,
			Hashes:       hashesParent,
			Keywords:     keywordsParent,
			Player:       playerParent,
			Ratings:      ratingsParent,
			Restrictions: restrictionsParent,
			Thumbnails:   thumbnailsParent,
			Title:        titleParent,
		}))
	}

	it.enclosures = uniqueEnclosures(list)
	if len(it.enclosures) == 0 {
		return nil
	}
	cp := make([]Enclosure, len(it.enclosures))
	copy(cp, it.enclosures)
	return cp
}

func (it *Item) extractCaptions(elems []*Element) []Caption {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Caption]struct{}, len(elems))
	var out []Caption
	for _, el := range elems {
		c := Caption{}
		if v, ok := el.Attr("", "type"); ok {
			c.Type = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "lang"); ok {
			c.Language = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "start"); ok {
			c.StartTime = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "end"); ok {
			c.EndTime = it.sanitize(v, ConstructText, "")
		}
		if el.Data != "" {
			c.Text = it.sanitize(el.Data, ConstructText, "")
		}
		if _, dup := seen[c]; !dup {
			seen[c] = struct{}{}
			out = append(out, c)
		}
	}
	return out
}

func (it *Item) extractMediaCategories(elems []*Element) []Category {
	var out []Category
	for _, el := range elems {
		c := Category{
			Term:   it.sanitize(el.Data, ConstructText, ""),
			Scheme: "http://search.yahoo.com/mrss/category_schema",
		}
		if v, ok := el.Attr("", "scheme"); ok {
			c.Scheme = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "label"); ok {
			c.Label = it.sanitize(v, ConstructText, "")
		}
		out = append(out, c)
	}
	return out
}

func (it *Item) extractITunesCategories(elems []*Element) []Category {
	var out []Category
	for _, el := range elems {
		label := ""
		if v, ok := el.Attr("", "text"); ok {
			label = it.sanitize(v, ConstructText, "")
		}
		out = append(out, Category{Scheme: NamespaceITunes, Label: label})
		for _, sub := range el.Children(NamespaceITunes, "category") {
			subLabel := label
			if v, ok := sub.Attr("", "text"); ok {
				subLabel = it.sanitize(v, ConstructText, "")
			}
			out = append(out, Category{Scheme: NamespaceITunes, Label: subLabel})
		}
	}
	return out
}

func (it *Item) extractMediaCopyright(elems []*Element) *Copyright {
	if len(elems) == 0 {
		return nil
	}
	c := &Copyright{}
	if v, ok := elems[0].Attr("", "url"); ok {
		c.URL = it.sanitize(v, ConstructText, "")
	}
	if elems[0].Data != "" {
		c.Attribution = it.sanitize(elems[0].Data, ConstructText, "")
	}
	return c
}

func (it *Item) extractCredits(elems []*Element) []Credit {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Credit]struct{}, len(elems))
	var out []Credit
	for _, el := range elems {
		c := Credit{Scheme: "urn:ebu"}
		if v, ok := el.Attr("", "role"); ok {
			c.Role = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "scheme"); ok {
			c.Scheme = it.sanitize(v, ConstructText, "")
		}
		if el.Data != "" {
			c.Name = it.sanitize(el.Data, ConstructText, "")
		}
		if _, dup := seen[c]; !dup {
			seen[c] = struct{}{}
			out = append(out, c)
		}
	}
	return out
}

func (it *Item) extractHashes(elems []*Element) []string {
	if len(elems) == 0 {
		return nil
	}
	var out []string
	for _, el := range elems {
		algo := "md5"
		if v, ok := el.Attr("", "algo"); ok {
			algo = it.sanitize(v, ConstructText, "")
		}
		val := it.sanitize(el.Data, ConstructText, "")
		out = append(out, algo+":"+val)
	}
	return uniqueStrings(out)
}

func (it *Item) extractKeywords(elems []*Element) []string {
	if len(elems) == 0 || elems[0].Data == "" {
		return nil
	}
	parts := strings.Split(it.sanitize(elems[0].Data, ConstructText, ""), ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return uniqueStrings(out)
}

func (it *Item) extractPlayer(elems []*Element) string {
	if len(elems) == 0 {
		return ""
	}
	if v, ok := elems[0].Attr("", "url"); ok {
		return it.sanitize(v, ConstructIRI, it.getOwnBase(elems[0]))
	}
	return ""
}

func (it *Item) extractMediaRatings(elems []*Element) []Rating {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Rating]struct{}, len(elems))
	var out []Rating
	for _, el := range elems {
		r := Rating{Scheme: "urn:simple"}
		if v, ok := el.Attr("", "scheme"); ok {
			r.Scheme = it.sanitize(v, ConstructText, "")
		}
		if el.Data != "" {
			r.Value = it.sanitize(el.Data, ConstructText, "")
		}
		if _, dup := seen[r]; !dup {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

func (it *Item) extractITunesExplicit(elems []*Element) []Rating {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Rating]struct{}, len(elems))
	var out []Rating
	for _, el := range elems {
		r := Rating{Scheme: "urn:itunes", Value: it.sanitize(el.Data, ConstructText, "")}
		if _, dup := seen[r]; !dup {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

func (it *Item) extractMediaRestrictions(elems []*Element) []Restriction {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Restriction]struct{}, len(elems))
	var out []Restriction
	for _, el := range elems {
		r := Restriction{}
		if v, ok := el.Attr("", "relationship"); ok {
			r.Relationship = it.sanitize(v, ConstructText, "")
		}
		if v, ok := el.Attr("", "type"); ok {
			r.Type = it.sanitize(v, ConstructText, "")
		}
		if el.Data != "" {
			r.Value = it.sanitize(el.Data, ConstructText, "")
		}
		if _, dup := seen[r]; !dup {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

func (it *Item) extractITunesBlock(elems []*Element) []Restriction {
	if len(elems) == 0 {
		return nil
	}
	seen := make(map[Restriction]struct{}, len(elems))
	var out []Restriction
	for _, el := range elems {
		rel := RestrictionRelationshipAllow
		if strings.EqualFold(strings.TrimSpace(el.Data), "yes") {
			rel = RestrictionRelationshipDeny
		}
		r := Restriction{Relationship: rel, Value: "itunes"}
		if _, dup := seen[r]; !dup {
			seen[r] = struct{}{}
			out = append(out, r)
		}
	}
	return out
}

func (it *Item) extractThumbnails(elems []*Element) []string {
	if len(elems) == 0 {
		return nil
	}
	var out []string
	for _, el := range elems {
		if v, ok := el.Attr("", "url"); ok {
			out = append(out, it.sanitize(v, ConstructIRI, it.getOwnBase(el)))
		}
	}
	return uniqueStrings(out)
}

func parseITunesDuration(raw string) int {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) == 0 {
		return 0
	}
	seconds, _ := strconv.Atoi(strings.TrimSpace(parts[len(parts)-1]))
	if len(parts) >= 2 {
		mins, _ := strconv.Atoi(strings.TrimSpace(parts[len(parts)-2]))
		seconds += mins * 60
	}
	if len(parts) >= 3 {
		hrs, _ := strconv.Atoi(strings.TrimSpace(parts[len(parts)-3]))
		seconds += hrs * 3600
	}
	return seconds
}

func uniqueEnclosures(in []Enclosure) []Enclosure {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[[32]byte]struct{}, len(in))
	out := make([]Enclosure, 0, len(in))
	for _, e := range in {
		key := enclosureDigest(e)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, e)
	}
	return out
}

func enclosureDigest(e Enclosure) [32]byte {
	h := sha256.New()
	writeStr := func(s string) {
		var lenBuf [8]byte
		n := len(s)
		for i := 0; i < 8; i++ {
			lenBuf[i] = byte(n >> (i * 8))
		}
		_, _ = h.Write(lenBuf[:])
		_, _ = h.Write([]byte(s))
	}
	writeIntPtr := func(p *int) {
		if p == nil {
			_, _ = h.Write([]byte{0})
			return
		}
		_, _ = h.Write([]byte{1})
		writeStr(strconv.Itoa(*p))
	}
	writeInt64Ptr := func(p *int64) {
		if p == nil {
			_, _ = h.Write([]byte{0})
			return
		}
		_, _ = h.Write([]byte{1})
		writeStr(strconv.FormatInt(*p, 10))
	}
	writeStr(e.Link)
	writeStr(e.Type)
	writeInt64Ptr(e.Length)
	writeStr(e.Bitrate)
	writeIntPtr(e.Channels)
	writeStr(e.Description)
	writeIntPtr(e.Duration)
	writeStr(e.Expression)
	writeStr(e.Framerate)
	writeStr(e.Handler)
	writeStr(e.Height)
	writeStr(e.Language)
	writeStr(e.Medium)
	writeStr(e.Player)
	writeStr(e.SamplingRate)
	writeStr(e.Title)
	writeStr(e.Width)
	if e.Copyright != nil {
		writeStr(e.Copyright.URL)
		writeStr(e.Copyright.Attribution)
	}
	writeStr(strconv.Itoa(len(e.Captions)))
	for _, c := range e.Captions {
		writeStr(c.Type)
		writeStr(c.Language)
		writeStr(c.StartTime)
		writeStr(c.EndTime)
		writeStr(c.Text)
	}
	writeStr(strconv.Itoa(len(e.Categories)))
	for _, c := range e.Categories {
		writeStr(c.Term)
		writeStr(c.Scheme)
		writeStr(c.Label)
	}
	writeStr(strconv.Itoa(len(e.Credits)))
	for _, c := range e.Credits {
		writeStr(c.Role)
		writeStr(c.Scheme)
		writeStr(c.Name)
	}
	writeStr(strconv.Itoa(len(e.Hashes)))
	for _, s := range e.Hashes {
		writeStr(s)
	}
	writeStr(strconv.Itoa(len(e.Keywords)))
	for _, s := range e.Keywords {
		writeStr(s)
	}
	writeStr(strconv.Itoa(len(e.Ratings)))
	for _, r := range e.Ratings {
		writeStr(r.Scheme)
		writeStr(r.Value)
	}
	writeStr(strconv.Itoa(len(e.Restrictions)))
	for _, r := range e.Restrictions {
		writeStr(r.Relationship)
		writeStr(r.Type)
		writeStr(r.Value)
	}
	writeStr(strconv.Itoa(len(e.Thumbnails)))
	for _, s := range e.Thumbnails {
		writeStr(s)
	}
	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}
