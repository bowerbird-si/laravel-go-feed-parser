// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"fmt"
	"math"
	"path"
	"strings"

	"golang.org/x/net/idna"
)

// Element represents a parsed XML element node, exposing raw text data,
// namespaced attributes, child elements, and inherited xml:base / xml:lang
// metadata.
//
// PHP equivalent: array node entries returned by SimplePie::get_feed_tags(),
// get_channel_tags(), get_image_tags(), and Item::get_item_tags().
type Element struct {
	Data            string
	Attribs         map[string]map[string]string
	Child           map[string]map[string][]*Element
	XMLBase         string
	XMLBaseExplicit bool
	XMLLang         string
}

// Attr returns the attribute value for the given namespace and local name.
func (e *Element) Attr(namespace, name string) (string, bool) {
	if e == nil || e.Attribs == nil {
		return "", false
	}
	nsMap, ok := e.Attribs[namespace]
	if !ok {
		return "", false
	}
	v, ok := nsMap[name]
	return v, ok
}

// Children returns child elements matching namespace and local tag name.
func (e *Element) Children(namespace, tag string) []*Element {
	if e == nil || e.Child == nil {
		return nil
	}
	nsMap, ok := e.Child[namespace]
	if !ok {
		return nil
	}
	return nsMap[tag]
}

// Author holds author or contributor metadata for a feed, item, or source.
//
// PHP equivalent: SimplePie\Author.
type Author struct {
	Name  string
	Link  string
	Email string
}

// GetName returns the author's name, matching SimplePie\Author::get_name().
func (a Author) GetName() string { return a.Name }

// GetLink returns the author's URI/link, matching SimplePie\Author::get_link().
func (a Author) GetLink() string { return a.Link }

// GetEmail returns the author's email address, matching SimplePie\Author::get_email().
func (a Author) GetEmail() string { return a.Email }

// Category holds category or Dublin Core subject metadata.
//
// PHP equivalent: SimplePie\Category.
type Category struct {
	Term   string
	Scheme string
	Label  string
	Type   string
}

// GetTerm returns the category term, matching SimplePie\Category::get_term().
func (c Category) GetTerm() string { return c.Term }

// GetScheme returns the category scheme/domain, matching SimplePie\Category::get_scheme().
func (c Category) GetScheme() string { return c.Scheme }

// GetLabel returns the human-readable label. When strict is false and Label is
// empty, it falls back to Term, matching SimplePie\Category::get_label().
func (c Category) GetLabel(strict bool) string {
	if c.Label == "" && !strict {
		return c.Term
	}
	return c.Label
}

// GetType returns the category type ("category" or "subject"), matching
// SimplePie\Category::get_type().
func (c Category) GetType() string { return c.Type }

// Thumbnail holds `<media:thumbnail>` metadata for a feed item.
//
// PHP equivalent: array returned by SimplePie\Item::get_thumbnail().
type Thumbnail struct {
	URL    string
	Height string
	Width  string
	Time   string
}

// Caption holds `<media:text>` caption metadata for an enclosure.
//
// PHP equivalent: SimplePie\Caption.
type Caption struct {
	Type      string
	Language  string
	StartTime string
	EndTime   string
	Text      string
}

// Copyright holds `<media:copyright>` metadata for an enclosure.
//
// PHP equivalent: SimplePie\Copyright.
type Copyright struct {
	URL         string
	Attribution string
}

// Credit holds `<media:credit>` metadata for an enclosure.
//
// PHP equivalent: SimplePie\Credit.
type Credit struct {
	Role   string
	Scheme string
	Name   string
}

// Rating holds `<media:rating>` or `<itunes:explicit>` metadata for an enclosure.
//
// PHP equivalent: SimplePie\Rating.
type Rating struct {
	Scheme string
	Value  string
}

// Restriction holds `<media:restriction>` or `<itunes:block>` metadata for an enclosure.
//
// PHP equivalent: SimplePie\Restriction.
type Restriction struct {
	Relationship string
	Type         string
	Value        string
}

// Enclosure holds media attachment metadata from RSS `<enclosure>`, Atom
// `<link rel="enclosure">`, Media RSS, and iTunes extensions.
//
// PHP equivalent: SimplePie\Enclosure.
type Enclosure struct {
	Link         string
	Type         string
	Length       *int64
	Bitrate      string
	Captions     []Caption
	Categories   []Category
	Channels     *int
	Copyright    *Copyright
	Credits      []Credit
	Description  string
	Duration     *int
	Expression   string
	Framerate    string
	Handler      string
	Hashes       []string
	Height       string
	Keywords     []string
	Language     string
	Medium       string
	Player       string
	Ratings      []Rating
	Restrictions []Restriction
	SamplingRate string
	Thumbnails   []string
	Title        string
	Width        string
}

func newEnclosure(e Enclosure) Enclosure {
	// Convert non-ASCII hostnames to IDNA ASCII, matching SimplePie\Enclosure::__construct().
	if e.Link != "" {
		parsed := ParseURL(e.Link)
		if parsed.Authority != "" && !isASCIIPrintable(parsed.Authority) {
			if ascii, err := idna.Lookup.ToASCII(parsed.Authority); err == nil && ascii != "" {
				e.Link = CompressParsedURL(parsed.Scheme, ascii, parsed.Path, parsed.Query, parsed.Fragment)
			}
		}
	}
	e.Handler = e.GetHandler()
	return e
}

func isASCIIPrintable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// GetExpression returns the Media RSS expression attribute, defaulting to "full"
// when unset.
//
// PHP equivalent: SimplePie\Enclosure::get_expression().
func (e Enclosure) GetExpression() string {
	if e.Expression != "" {
		return e.Expression
	}
	return "full"
}

// GetDurationHMS formats the enclosure duration as "hh:mm:ss" or "m:ss",
// matching SimplePie\Enclosure::get_duration(true) and SimplePie\Misc::time_hms().
func (e Enclosure) GetDurationHMS() string {
	if e.Duration == nil {
		return ""
	}
	return TimeHMS(*e.Duration)
}

// GetSize returns the enclosure length in mebibytes rounded to 2 decimal places,
// or nil if length is absent.
//
// PHP equivalent: SimplePie\Enclosure::get_size().
func (e Enclosure) GetSize() *float64 {
	if e.Length == nil {
		return nil
	}
	v := math.Round((float64(*e.Length)/1048576.0)*100) / 100
	return &v
}

// GetExtension extracts the file extension from the enclosure URL path (without
// leading dot), matching SimplePie\Enclosure::get_extension().
func (e Enclosure) GetExtension() string {
	if e.Link == "" {
		return ""
	}
	u := ParseURL(e.Link)
	if u.Path == "" {
		return ""
	}
	ext := path.Ext(u.Path)
	return strings.TrimPrefix(ext, ".")
}

// GetRealType returns the normalised MIME type for the enclosure, falling back
// to file-extension detection when the declared type is absent or unknown.
//
// PHP equivalent: SimplePie\Enclosure::get_real_type().
func (e Enclosure) GetRealType() string {
	t, _ := e.resolveRealTypeAndHandler()
	return t
}

// GetHandler returns the preferred legacy media handler category ("flash",
// "fmedia", "quicktime", "wmedia", or "mp3"), matching SimplePie\Enclosure::get_handler().
func (e Enclosure) GetHandler() string {
	_, h := e.resolveRealTypeAndHandler()
	return h
}

func (e Enclosure) resolveRealTypeAndHandler() (string, string) {
	mimeType := strings.ToLower(e.Type)
	if handler := handlerForMIME(mimeType); handler != "" {
		return mimeType, handler
	}

	ext := strings.ToLower(e.GetExtension())
	if ext == "" {
		return "", ""
	}

	switch ext {
	case "aac", "adts":
		mimeType = "audio/acc"
	case "aif", "aifc", "aiff", "cdda":
		mimeType = "audio/aiff"
	case "bwf", "wav":
		mimeType = "audio/wav"
	case "kar", "mid", "midi", "smf":
		mimeType = "audio/midi"
	case "m4a":
		mimeType = "audio/x-m4a"
	case "mp3", "swa":
		mimeType = "audio/mp3"
	case "wax":
		mimeType = "audio/x-ms-wax"
	case "wma":
		mimeType = "audio/x-ms-wma"
	case "3gp", "3gpp":
		mimeType = "video/3gpp"
	case "3g2", "3gp2":
		mimeType = "video/3gpp2"
	case "asf":
		mimeType = "video/x-ms-asf"
	case "flv":
		mimeType = "video/x-flv"
	case "m1a", "m1s", "m1v", "m15", "m75", "mp2", "mpa", "mpeg", "mpg", "mpm", "mpv":
		mimeType = "video/mpeg"
	case "m4v":
		mimeType = "video/x-m4v"
	case "mov", "qt":
		mimeType = "video/quicktime"
	case "mp4", "mpg4":
		mimeType = "video/mp4"
	case "sdv":
		mimeType = "video/sd-video"
	case "wm":
		mimeType = "video/x-ms-wm"
	case "wmv":
		mimeType = "video/x-ms-wmv"
	case "wvx":
		mimeType = "video/x-ms-wvx"
	case "spl":
		mimeType = "application/futuresplash"
	case "swf":
		mimeType = "application/x-shockwave-flash"
	}

	return mimeType, handlerForMIME(mimeType)
}

func handlerForMIME(mimeType string) string {
	switch mimeType {
	case "application/x-shockwave-flash", "application/futuresplash":
		return "flash"
	case "video/flv", "video/x-flv", "flv-application/octet-stream":
		return "fmedia"
	case "audio/3gpp", "audio/3gpp2", "audio/aac", "audio/x-aac", "audio/aiff", "audio/x-aiff",
		"audio/mid", "audio/midi", "audio/x-midi", "audio/mp4", "audio/m4a", "audio/x-m4a",
		"audio/wav", "audio/x-wav", "video/3gpp", "video/3gpp2", "video/m4v", "video/x-m4v",
		"video/mp4", "video/mpeg", "video/x-mpeg", "video/quicktime", "video/sd-video":
		return "quicktime"
	case "application/asx", "application/x-mplayer2", "audio/x-ms-wma", "audio/x-ms-wax",
		"video/x-ms-asf-plugin", "video/x-ms-asf", "video/x-ms-wm", "video/x-ms-wmv", "video/x-ms-wvx":
		return "wmedia"
	case "audio/mp3", "audio/x-mp3", "audio/mpeg", "audio/x-mpeg":
		return "mp3"
	default:
		return ""
	}
}

// TimeHMS formats seconds as "h:mm:ss" (when >= 1 hour) or "m:ss", matching
// SimplePie\Misc::time_hms().
func TimeHMS(seconds int) string {
	hours := seconds / 3600
	remainder := seconds % 3600
	minutes := remainder / 60
	secs := remainder % 60
	if hours > 0 {
		return fmt.Sprintf("%d:%02d:%02d", hours, minutes, secs)
	}
	return fmt.Sprintf("%d:%02d", minutes, secs)
}

// DiscoveredFeed describes a feed candidate discovered from an HTML page.
type DiscoveredFeed struct {
	// URL is the final resolved URL of the discovered feed.
	URL string
	// ContentType is the sniffed MIME type of the feed response.
	ContentType string
	// StatusCode is the HTTP status code returned when probing the candidate.
	StatusCode int
}
