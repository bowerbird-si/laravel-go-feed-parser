// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import "fmt"

// Limits bounds untrusted XML, HTML, HTTP, discovery, and cache inputs to
// protect memory and CPU.
type Limits struct {
	// MaxDocumentBytes caps the size of an XML feed document passed to parsing.
	// Default: 10 MiB.
	MaxDocumentBytes int
	// MaxNestingDepth caps XML element nesting depth.
	// Default: 128.
	MaxNestingDepth int
	// MaxItems caps the number of <item>/<entry> elements parsed from a single feed.
	// Default: 10,000.
	MaxItems int
	// MaxAttributesPerElement caps attributes on any single XML or HTML element.
	// Default: 256.
	MaxAttributesPerElement int
	// MaxTotalElements caps total XML elements parsed in a single document.
	// Default: 250,000.
	MaxTotalElements int
	// MaxStartTagBytes caps the raw byte length of a single XML start tag
	// checked before the XML decoder allocates attribute slices.
	// Default: 64 KiB.
	MaxStartTagBytes int
	// MaxEnclosuresPerItem caps the number of enclosures materialised per item.
	// Default: 256.
	MaxEnclosuresPerItem int
	// MaxHTMLInputBytes caps the size of any HTML fragment passed to sanitisation
	// or autodiscovery.
	// Default: 5 MiB.
	MaxHTMLInputBytes int
	// MaxHTMLNodes caps total HTML tokens/nodes allowed during pre-flight and
	// sanitisation or autodiscovery traversal.
	// Default: 100,000.
	MaxHTMLNodes int
	// MaxHTMLDepth caps HTML nesting depth allowed during pre-flight and
	// sanitisation or autodiscovery traversal.
	// Default: 128.
	MaxHTMLDepth int
	// MaxURLLength caps individual resolved URL lengths.
	// Default: 8,192 bytes.
	MaxURLLength int
	// MaxDiscoveryCandidates caps total candidate links collected during HTML
	// autodiscovery.
	// Default: 512.
	MaxDiscoveryCandidates int
	// MaxDiscoveryBytes caps aggregate resolved URL bytes retained during HTML
	// autodiscovery.
	// Default: 1 MiB.
	MaxDiscoveryBytes int
	// MaxRedirects caps HTTP redirect hops per fetch.
	// Default: 5 (matches SimplePie).
	MaxRedirects int
	// MaxCheckedFeeds caps candidate URLs probed during HTML autodiscovery.
	// Default: 10 (matches SimplePie).
	MaxCheckedFeeds int
	// MaxResponseBytes caps both raw and decompressed HTTP response body bytes.
	// Default: 10 MiB.
	MaxResponseBytes int64
	// MaxCacheEnvelopeBytes caps raw cache entry bytes read or written before
	// JSON decoding (accounts for base64 body expansion).
	// Default: 24 MiB.
	MaxCacheEnvelopeBytes int64
	// MaxEncodingAttempts caps character-encoding conversion retries per document.
	// Default: 8.
	MaxEncodingAttempts int
}

// DefaultLimits returns conservative security defaults for untrusted feeds.
func DefaultLimits() Limits {
	return Limits{
		MaxDocumentBytes:        10 << 20,
		MaxNestingDepth:         128,
		MaxItems:                10000,
		MaxAttributesPerElement: 256,
		MaxTotalElements:        250000,
		MaxStartTagBytes:        64 << 10,
		MaxEnclosuresPerItem:    256,
		MaxHTMLInputBytes:       5 << 20,
		MaxHTMLNodes:            100000,
		MaxHTMLDepth:            128,
		MaxURLLength:            8192,
		MaxDiscoveryCandidates:  512,
		MaxDiscoveryBytes:       1 << 20,
		MaxRedirects:            5,
		MaxCheckedFeeds:         10,
		MaxResponseBytes:        10 << 20,
		MaxCacheEnvelopeBytes:   24 << 20,
		MaxEncodingAttempts:     8,
	}
}

// Validate checks that every configured limit is non-negative and within sane bounds.
func (l Limits) Validate() error {
	checkInt := func(name string, v int) error {
		if v < 0 {
			return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("%s must be >= 0 (got %d)", name, v)}
		}
		return nil
	}
	for _, pair := range []struct {
		name string
		val  int
	}{
		{"MaxDocumentBytes", l.MaxDocumentBytes},
		{"MaxNestingDepth", l.MaxNestingDepth},
		{"MaxItems", l.MaxItems},
		{"MaxAttributesPerElement", l.MaxAttributesPerElement},
		{"MaxTotalElements", l.MaxTotalElements},
		{"MaxStartTagBytes", l.MaxStartTagBytes},
		{"MaxEnclosuresPerItem", l.MaxEnclosuresPerItem},
		{"MaxHTMLInputBytes", l.MaxHTMLInputBytes},
		{"MaxHTMLNodes", l.MaxHTMLNodes},
		{"MaxHTMLDepth", l.MaxHTMLDepth},
		{"MaxURLLength", l.MaxURLLength},
		{"MaxDiscoveryCandidates", l.MaxDiscoveryCandidates},
		{"MaxDiscoveryBytes", l.MaxDiscoveryBytes},
		{"MaxRedirects", l.MaxRedirects},
		{"MaxCheckedFeeds", l.MaxCheckedFeeds},
		{"MaxEncodingAttempts", l.MaxEncodingAttempts},
	} {
		if err := checkInt(pair.name, pair.val); err != nil {
			return err
		}
	}
	if l.MaxResponseBytes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxResponseBytes must be >= 0 (got %d)", l.MaxResponseBytes)}
	}
	if l.MaxCacheEnvelopeBytes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxCacheEnvelopeBytes must be >= 0 (got %d)", l.MaxCacheEnvelopeBytes)}
	}
	return nil
}

// withDefaults returns a copy of l where any zero field is replaced by DefaultLimits().
func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxDocumentBytes <= 0 {
		l.MaxDocumentBytes = d.MaxDocumentBytes
	}
	if l.MaxNestingDepth <= 0 {
		l.MaxNestingDepth = d.MaxNestingDepth
	}
	if l.MaxItems <= 0 {
		l.MaxItems = d.MaxItems
	}
	if l.MaxAttributesPerElement <= 0 {
		l.MaxAttributesPerElement = d.MaxAttributesPerElement
	}
	if l.MaxTotalElements <= 0 {
		l.MaxTotalElements = d.MaxTotalElements
	}
	if l.MaxStartTagBytes <= 0 {
		l.MaxStartTagBytes = d.MaxStartTagBytes
	}
	if l.MaxEnclosuresPerItem <= 0 {
		l.MaxEnclosuresPerItem = d.MaxEnclosuresPerItem
	}
	if l.MaxHTMLInputBytes <= 0 {
		l.MaxHTMLInputBytes = d.MaxHTMLInputBytes
	}
	if l.MaxHTMLNodes <= 0 {
		l.MaxHTMLNodes = d.MaxHTMLNodes
	}
	if l.MaxHTMLDepth <= 0 {
		l.MaxHTMLDepth = d.MaxHTMLDepth
	}
	if l.MaxURLLength <= 0 {
		l.MaxURLLength = d.MaxURLLength
	}
	if l.MaxDiscoveryCandidates <= 0 {
		l.MaxDiscoveryCandidates = d.MaxDiscoveryCandidates
	}
	if l.MaxDiscoveryBytes <= 0 {
		l.MaxDiscoveryBytes = d.MaxDiscoveryBytes
	}
	if l.MaxRedirects <= 0 {
		l.MaxRedirects = d.MaxRedirects
	}
	if l.MaxCheckedFeeds <= 0 {
		l.MaxCheckedFeeds = d.MaxCheckedFeeds
	}
	if l.MaxResponseBytes <= 0 {
		l.MaxResponseBytes = d.MaxResponseBytes
	}
	if l.MaxCacheEnvelopeBytes <= 0 {
		l.MaxCacheEnvelopeBytes = d.MaxCacheEnvelopeBytes
	}
	if l.MaxEncodingAttempts <= 0 {
		l.MaxEncodingAttempts = d.MaxEncodingAttempts
	}
	return l
}
