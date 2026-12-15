// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"bytes"
	"net/http"
	"strings"
)

// SniffContentType determines the effective MIME type of an HTTP response
// following SimplePie's implementation of draft-abarth-mime-sniff-06.
//
// PHP equivalent: SimplePie\Content\Type\Sniffer::get_type().
func SniffContentType(headers http.Header, body []byte) string {
	var contentType, contentEncoding string
	hasContentType := false
	hasContentEncoding := false
	if headers != nil {
		if vals := headers.Values("Content-Type"); len(vals) > 0 {
			contentType = strings.Join(vals, ", ")
			hasContentType = true
		}
		if vals := headers.Values("Content-Encoding"); len(vals) > 0 {
			contentEncoding = strings.Join(vals, ", ")
			hasContentEncoding = contentEncoding != ""
		}
	}

	if hasContentType {
		if !hasContentEncoding &&
			(contentType == "text/plain" ||
				contentType == "text/plain; charset=ISO-8859-1" ||
				contentType == "text/plain; charset=iso-8859-1" ||
				contentType == "text/plain; charset=UTF-8") {
			return sniffTextOrBinary(body)
		}

		official := strings.ToLower(ParseMIME(contentType))
		switch {
		case official == "unknown/unknown" || official == "application/unknown":
			return sniffUnknown(body)
		case strings.HasSuffix(official, "+xml") || official == "text/xml" || official == "application/xml":
			return official
		case strings.HasPrefix(official, "image/"):
			if img := sniffImage(body); img != "" {
				return img
			}
			return official
		case official == "text/html":
			return sniffFeedOrHTML(body)
		default:
			return official
		}
	}

	return sniffUnknown(body)
}

func sniffTextOrBinary(body []byte) string {
	if bytes.HasPrefix(body, []byte{0xFE, 0xFF}) ||
		bytes.HasPrefix(body, []byte{0xFF, 0xFE}) ||
		bytes.HasPrefix(body, []byte{0x00, 0x00, 0xFE, 0xFF}) ||
		bytes.HasPrefix(body, []byte{0xEF, 0xBB, 0xBF}) {
		return "text/plain"
	}
	for _, b := range body {
		if (b <= 0x08) || (b >= 0x0E && b <= 0x1A) || (b >= 0x1C && b <= 0x1F) {
			return "application/octet-stream"
		}
	}
	return "text/plain"
}

func sniffUnknown(body []byte) string {
	trimmed := bytes.TrimLeft(body, "\x09\x0A\x0B\x0C\x0D\x20")
	lower14 := strings.ToLower(string(trimmed[:min(14, len(trimmed))]))
	if strings.HasPrefix(lower14, "<!doctype html") ||
		strings.HasPrefix(lower14, "<html") ||
		strings.HasPrefix(lower14, "<script") {
		return "text/html"
	}
	if bytes.HasPrefix(body, []byte("%PDF-")) {
		return "application/pdf"
	}
	if bytes.HasPrefix(body, []byte("%!PS-Adobe-")) {
		return "application/postscript"
	}
	if img := sniffImage(body); img != "" {
		return img
	}
	return sniffTextOrBinary(body)
}

func sniffImage(body []byte) string {
	switch {
	case bytes.HasPrefix(body, []byte("GIF87a")) || bytes.HasPrefix(body, []byte("GIF89a")):
		return "image/gif"
	case bytes.HasPrefix(body, []byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A}):
		return "image/png"
	case bytes.HasPrefix(body, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(body, []byte{0x42, 0x4D}):
		return "image/bmp"
	case bytes.HasPrefix(body, []byte{0x00, 0x00, 0x01, 0x00}):
		return "image/vnd.microsoft.icon"
	default:
		return ""
	}
}

func sniffFeedOrHTML(body []byte) string {
	pos := 0
	n := len(body)
	// Skip leading whitespace and UTF-8 BOM.
	for pos < n && (body[pos] == 0x09 || body[pos] == 0x0A || body[pos] == 0x0D || body[pos] == 0x20 || body[pos] == 0xEF || body[pos] == 0xBB || body[pos] == 0xBF) {
		pos++
	}
	for pos < n {
		switch body[pos] {
		case 0x09, 0x0A, 0x0D, 0x20:
			pos++
			continue
		case '<':
			pos++
		default:
			return "text/html"
		}

		rest := body[pos:]
		switch {
		case bytes.HasPrefix(rest, []byte("!--")):
			pos += 3
			idx := bytes.Index(body[pos:], []byte("-->"))
			if idx < 0 {
				return "text/html"
			}
			pos += idx + 3
		case bytes.HasPrefix(rest, []byte("!")):
			idx := bytes.IndexByte(body[pos:], '>')
			if idx < 0 {
				return "text/html"
			}
			pos += idx + 1
		case bytes.HasPrefix(rest, []byte("?")):
			idx := bytes.Index(body[pos:], []byte("?>"))
			if idx < 0 {
				return "text/html"
			}
			pos += idx + 2
		case bytes.HasPrefix(rest, []byte("rss")) || bytes.HasPrefix(rest, []byte("rdf:RDF")):
			return "application/rss+xml"
		case bytes.HasPrefix(rest, []byte("feed")):
			return "application/atom+xml"
		default:
			return "text/html"
		}
	}
	return "text/html"
}

func isFeedMIME(mimeType string, checkHTML bool) bool {
	switch mimeType {
	case "application/rss+xml", "application/rdf+xml", "text/rdf",
		"application/atom+xml", "text/xml", "application/xml", "application/x-rss+xml":
		return true
	case "text/html":
		return checkHTML
	default:
		return false
	}
}
