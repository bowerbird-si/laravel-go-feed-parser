// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).

package feedparser

import "fmt"

// Limits bounds untrusted XML, HTML, and HTTP inputs to protect memory and CPU.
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
	// MaxAttributesPerElement caps attributes on any single XML element.
	// Default: 256.
	MaxAttributesPerElement int
	// MaxTotalElements caps total XML elements parsed in a single document.
	// Default: 250,000.
	MaxTotalElements int
	// MaxHTMLInputBytes caps the size of any HTML fragment passed to sanitisation
	// or autodiscovery.
	// Default: 5 MiB.
	MaxHTMLInputBytes int
	// MaxHTMLNodes caps total DOM nodes walked during HTML sanitisation or autodiscovery.
	// Default: 100,000.
	MaxHTMLNodes int
	// MaxHTMLDepth caps DOM depth walked during HTML sanitisation or autodiscovery.
	// Default: 128.
	MaxHTMLDepth int
	// MaxRedirects caps HTTP redirect hops per fetch.
	// Default: 5 (matches SimplePie).
	MaxRedirects int
	// MaxCheckedFeeds caps candidate URLs probed during HTML autodiscovery.
	// Default: 10 (matches SimplePie).
	MaxCheckedFeeds int
	// MaxResponseBytes caps both raw and decompressed HTTP response body bytes.
	// Default: 10 MiB.
	MaxResponseBytes int64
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
		MaxHTMLInputBytes:       5 << 20,
		MaxHTMLNodes:            100000,
		MaxHTMLDepth:            128,
		MaxRedirects:            5,
		MaxCheckedFeeds:         10,
		MaxResponseBytes:        10 << 20,
		MaxEncodingAttempts:     8,
	}
}

// Validate checks that every configured limit is non-negative and applies
// defaults to any zero field when called via withDefaults.
func (l Limits) Validate() error {
	if l.MaxDocumentBytes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxDocumentBytes must be >= 0, got %d", l.MaxDocumentBytes)}
	}
	if l.MaxNestingDepth < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxNestingDepth must be >= 0, got %d", l.MaxNestingDepth)}
	}
	if l.MaxItems < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxItems must be >= 0, got %d", l.MaxItems)}
	}
	if l.MaxAttributesPerElement < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxAttributesPerElement must be >= 0, got %d", l.MaxAttributesPerElement)}
	}
	if l.MaxTotalElements < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxTotalElements must be >= 0, got %d", l.MaxTotalElements)}
	}
	if l.MaxHTMLInputBytes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxHTMLInputBytes must be >= 0, got %d", l.MaxHTMLInputBytes)}
	}
	if l.MaxHTMLNodes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxHTMLNodes must be >= 0, got %d", l.MaxHTMLNodes)}
	}
	if l.MaxHTMLDepth < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxHTMLDepth must be >= 0, got %d", l.MaxHTMLDepth)}
	}
	if l.MaxRedirects < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxRedirects must be >= 0, got %d", l.MaxRedirects)}
	}
	if l.MaxCheckedFeeds < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxCheckedFeeds must be >= 0, got %d", l.MaxCheckedFeeds)}
	}
	if l.MaxResponseBytes < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxResponseBytes must be >= 0, got %d", l.MaxResponseBytes)}
	}
	if l.MaxEncodingAttempts < 0 {
		return &Error{Kind: ErrInvalidConfig, Op: "limits", Message: fmt.Sprintf("MaxEncodingAttempts must be >= 0, got %d", l.MaxEncodingAttempts)}
	}
	return nil
}

func (l Limits) withDefaults() Limits {
	d := DefaultLimits()
	if l.MaxDocumentBytes == 0 {
		l.MaxDocumentBytes = d.MaxDocumentBytes
	}
	if l.MaxNestingDepth == 0 {
		l.MaxNestingDepth = d.MaxNestingDepth
	}
	if l.MaxItems == 0 {
		l.MaxItems = d.MaxItems
	}
	if l.MaxAttributesPerElement == 0 {
		l.MaxAttributesPerElement = d.MaxAttributesPerElement
	}
	if l.MaxTotalElements == 0 {
		l.MaxTotalElements = d.MaxTotalElements
	}
	if l.MaxHTMLInputBytes == 0 {
		l.MaxHTMLInputBytes = d.MaxHTMLInputBytes
	}
	if l.MaxHTMLNodes == 0 {
		l.MaxHTMLNodes = d.MaxHTMLNodes
	}
	if l.MaxHTMLDepth == 0 {
		l.MaxHTMLDepth = d.MaxHTMLDepth
	}
	if l.MaxRedirects == 0 {
		l.MaxRedirects = d.MaxRedirects
	}
	if l.MaxCheckedFeeds == 0 {
		l.MaxCheckedFeeds = d.MaxCheckedFeeds
	}
	if l.MaxResponseBytes == 0 {
		l.MaxResponseBytes = d.MaxResponseBytes
	}
	if l.MaxEncodingAttempts == 0 {
		l.MaxEncodingAttempts = d.MaxEncodingAttempts
	}
	return l
}
