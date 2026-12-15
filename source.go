// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

// Source represents an `<atom:source>` element embedded inside an [Item].
//
// PHP equivalent: SimplePie\Source.
type Source struct {
	item        *Item
	elem        *Element
	linksCached bool
	linksMap    map[string][]string
}

// Item returns the parent [*Item] of this source.
//
// PHP equivalent: SimplePie\Source::get_item().
func (s *Source) Item() *Item {
	if s == nil {
		return nil
	}
	return s.item
}

// SourceTags returns raw child elements inside `<atom:source>`.
//
// PHP equivalent: SimplePie\Source::get_source_tags().
func (s *Source) SourceTags(namespace, tag string) []*Element {
	if s == nil || s.elem == nil {
		return nil
	}
	return s.elem.Children(namespace, tag)
}

// Base returns the base URL for resolving relative URLs inside elem.
//
// PHP equivalent: SimplePie\Source::get_base().
func (s *Source) Base(elem *Element) string {
	return s.item.Base(elem)
}

func (s *Source) sanitize(data string, ct ConstructType, base string) string {
	return s.item.sanitize(data, ct, base)
}

// Title returns the source feed's title.
//
// PHP equivalent: SimplePie\Source::get_title().
func (s *Source) Title() string {
	if tags := s.SourceTags(NamespaceAtom10, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceAtom03, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS10, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS090, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS20, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceDC11, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC10, "title"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	return ""
}

// Description returns the source feed's subtitle/description.
//
// PHP equivalent: SimplePie\Source::get_description().
func (s *Source) Description() string {
	if tags := s.SourceTags(NamespaceAtom10, "subtitle"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceAtom03, "tagline"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS10, "description"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS090, "description"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS20, "description"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructMaybeHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceDC11, "description"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC10, "description"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceITunes, "summary"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructHTML, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceITunes, "subtitle"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructHTML, s.Base(tags[0]))
	}
	return ""
}

// Copyright returns the source feed's copyright notice.
//
// PHP equivalent: SimplePie\Source::get_copyright().
func (s *Source) Copyright() string {
	if tags := s.SourceTags(NamespaceAtom10, "rights"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom10ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceAtom03, "copyright"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, atom03ConstructType(tags[0].Attribs), s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceRSS20, "copyright"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC11, "rights"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC10, "rights"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	return ""
}

// Language returns the source feed's language.
//
// PHP equivalent: SimplePie\Source::get_language().
func (s *Source) Language() string {
	if tags := s.SourceTags(NamespaceRSS20, "language"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC11, "language"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if tags := s.SourceTags(NamespaceDC10, "language"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructText, "")
	}
	if s.elem != nil && s.elem.XMLLang != "" {
		return s.sanitize(s.elem.XMLLang, ConstructText, "")
	}
	return ""
}

// Latitude returns the source feed's latitude.
//
// PHP equivalent: SimplePie\Source::get_latitude().
func (s *Source) Latitude() *float64 {
	return extractLatitude(s.SourceTags)
}

// Longitude returns the source feed's longitude.
//
// PHP equivalent: SimplePie\Source::get_longitude().
func (s *Source) Longitude() *float64 {
	return extractLongitude(s.SourceTags)
}

// ImageURL returns the source feed's logo/icon URL.
//
// PHP equivalent: SimplePie\Source::get_image_url().
func (s *Source) ImageURL() string {
	if tags := s.SourceTags(NamespaceITunes, "image"); len(tags) > 0 {
		if href, ok := tags[0].Attr("", "href"); ok {
			return s.sanitize(href, ConstructIRI, "")
		}
	}
	if tags := s.SourceTags(NamespaceAtom10, "logo"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructIRI, s.Base(tags[0]))
	}
	if tags := s.SourceTags(NamespaceAtom10, "icon"); len(tags) > 0 {
		return s.sanitize(tags[0].Data, ConstructIRI, s.Base(tags[0]))
	}
	return ""
}

// Permalink returns the source feed's first alternate link.
//
// PHP equivalent: SimplePie\Source::get_permalink().
func (s *Source) Permalink() string {
	return s.Link(0, "alternate")
}

// Link returns the index-th link for the source matching rel.
//
// PHP equivalent: SimplePie\Source::get_link().
func (s *Source) Link(index int, rel string) string {
	links := s.Links(rel)
	if index < 0 || index >= len(links) {
		return ""
	}
	return links[index]
}

// Links returns all links for the source matching rel.
//
// PHP equivalent: SimplePie\Source::get_links().
func (s *Source) Links(rel string) []string {
	if rel == "" {
		rel = "alternate"
	}
	if !s.linksCached {
		s.linksCached = true
		s.linksMap = collectLinks(s.SourceTags, s.Base, s.sanitize, false)
	}
	if res := s.linksMap[rel]; len(res) > 0 {
		cp := make([]string, len(res))
		copy(cp, res)
		return cp
	}
	return nil
}

// Author returns the index-th author of the source, or nil.
//
// PHP equivalent: SimplePie\Source::get_author().
func (s *Source) Author(index int) *Author {
	authors := s.Authors()
	if index < 0 || index >= len(authors) {
		return nil
	}
	a := authors[index]
	return &a
}

// Authors returns all authors of the source.
//
// PHP equivalent: SimplePie\Source::get_authors().
func (s *Source) Authors() []Author {
	return collectAuthors(s.SourceTags, s.Base, s.sanitize, false)
}

// Contributor returns the index-th contributor of the source, or nil.
//
// PHP equivalent: SimplePie\Source::get_contributor().
func (s *Source) Contributor(index int) *Author {
	list := s.Contributors()
	if index < 0 || index >= len(list) {
		return nil
	}
	c := list[index]
	return &c
}

// Contributors returns all contributors of the source.
//
// PHP equivalent: SimplePie\Source::get_contributors().
func (s *Source) Contributors() []Author {
	return collectContributors(s.SourceTags, s.Base, s.sanitize)
}

// Category returns the index-th category of the source, or nil.
//
// PHP equivalent: SimplePie\Source::get_category().
func (s *Source) Category(index int) *Category {
	cats := s.Categories()
	if index < 0 || index >= len(cats) {
		return nil
	}
	c := cats[index]
	return &c
}

// Categories returns all categories of the source.
//
// PHP equivalent: SimplePie\Source::get_categories().
func (s *Source) Categories() []Category {
	return collectCategories(s.SourceTags, s.sanitize, false)
}
