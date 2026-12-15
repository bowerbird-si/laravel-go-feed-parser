// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"bytes"
	"encoding/binary"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

// XMLDeclaration holds the attributes parsed from an XML declaration (`<?xml ... ?>`).
//
// PHP equivalent: SimplePie\XML\Declaration\Parser.
type XMLDeclaration struct {
	Version    string
	Encoding   string
	Standalone bool
}

// ParseXMLDeclaration parses the inner body of an XML declaration (everything
// between `<?xml` and `?>`), matching SimplePie\XML\Declaration\Parser.
func ParseXMLDeclaration(body string) (XMLDeclaration, bool) {
	decl := XMLDeclaration{
		Version:    "1.0",
		Encoding:   "UTF-8",
		Standalone: false,
	}
	pos := 0
	n := len(body)

	skipWS := func() int {
		start := pos
		for pos < n && (body[pos] == 0x09 || body[pos] == 0x0A || body[pos] == 0x0D || body[pos] == 0x20) {
			pos++
		}
		return pos - start
	}

	readQuoted := func() (string, bool) {
		if pos >= n {
			return "", false
		}
		q := body[pos]
		if q != '"' && q != '\'' {
			return "", false
		}
		pos++
		start := pos
		for pos < n && body[pos] != q {
			pos++
		}
		if pos >= n {
			return "", false
		}
		val := body[start:pos]
		pos++
		return val, true
	}

	if skipWS() == 0 {
		return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
	}

	// version
	if !strings.HasPrefix(body[pos:], "version") {
		return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
	}
	pos += 7
	skipWS()
	if pos >= n || body[pos] != '=' {
		return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
	}
	pos++
	skipWS()
	ver, ok := readQuoted()
	if !ok || ver == "" {
		return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
	}
	decl.Version = ver
	skipWS()
	if pos >= n {
		return decl, true
	}

	// optional encoding
	if strings.HasPrefix(body[pos:], "encoding") {
		pos += 8
		skipWS()
		if pos >= n || body[pos] != '=' {
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		pos++
		skipWS()
		enc, ok := readQuoted()
		if !ok || enc == "" {
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		decl.Encoding = enc
		skipWS()
		if pos >= n {
			return decl, true
		}
	}

	// optional standalone
	if strings.HasPrefix(body[pos:], "standalone") {
		pos += 10
		skipWS()
		if pos >= n || body[pos] != '=' {
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		pos++
		skipWS()
		st, ok := readQuoted()
		if !ok {
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		switch st {
		case "yes":
			decl.Standalone = true
		case "no":
			decl.Standalone = false
		default:
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		skipWS()
		if pos < n {
			return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
		}
		return decl, true
	}

	return XMLDeclaration{Version: "1.0", Encoding: "UTF-8"}, false
}

// DetectXMLEncoding detects candidate encodings for XML bytes according to
// XML 1.0 Appendix F.1 (BOM and XML declaration sniffing).
//
// PHP equivalent: SimplePie\Misc::xml_encoding().
func DetectXMLEncoding(data []byte) []string {
	var encodings []string
	switch {
	case bytes.HasPrefix(data, []byte{0x00, 0x00, 0xFE, 0xFF}):
		encodings = append(encodings, "UTF-32BE")
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0x00, 0x00}):
		encodings = append(encodings, "UTF-32LE")
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		encodings = append(encodings, "UTF-16BE")
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		encodings = append(encodings, "UTF-16LE")
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		encodings = append(encodings, "UTF-8")
	case bytes.HasPrefix(data, []byte{0x00, 0x00, 0x00, 0x3C, 0x00, 0x00, 0x00, 0x3F, 0x00, 0x00, 0x00, 0x78, 0x00, 0x00, 0x00, 0x6D, 0x00, 0x00, 0x00, 0x6C}):
		if pos := bytes.Index(data, []byte{0x00, 0x00, 0x00, 0x3F, 0x00, 0x00, 0x00, 0x3E}); pos > 20 {
			if decoded, err := ChangeEncoding(data[20:pos], "UTF-32BE", "UTF-8"); err == nil {
				if decl, ok := ParseXMLDeclaration(string(decoded)); ok {
					encodings = append(encodings, decl.Encoding)
				}
			}
		}
		encodings = append(encodings, "UTF-32BE")
	case bytes.HasPrefix(data, []byte{0x3C, 0x00, 0x00, 0x00, 0x3F, 0x00, 0x00, 0x00, 0x78, 0x00, 0x00, 0x00, 0x6D, 0x00, 0x00, 0x00, 0x6C, 0x00, 0x00, 0x00}):
		if pos := bytes.Index(data, []byte{0x3F, 0x00, 0x00, 0x00, 0x3E, 0x00, 0x00, 0x00}); pos > 20 {
			if decoded, err := ChangeEncoding(data[20:pos], "UTF-32LE", "UTF-8"); err == nil {
				if decl, ok := ParseXMLDeclaration(string(decoded)); ok {
					encodings = append(encodings, decl.Encoding)
				}
			}
		}
		encodings = append(encodings, "UTF-32LE")
	case bytes.HasPrefix(data, []byte{0x00, 0x3C, 0x00, 0x3F, 0x00, 0x78, 0x00, 0x6D, 0x00, 0x6C}):
		if pos := bytes.Index(data, []byte{0x00, 0x3F, 0x00, 0x3E}); pos > 10 {
			if decoded, err := ChangeEncoding(data[10:pos], "UTF-16BE", "UTF-8"); err == nil {
				if decl, ok := ParseXMLDeclaration(string(decoded)); ok {
					encodings = append(encodings, decl.Encoding)
				}
			}
		}
		encodings = append(encodings, "UTF-16BE")
	case bytes.HasPrefix(data, []byte{0x3C, 0x00, 0x3F, 0x00, 0x78, 0x00, 0x6D, 0x00, 0x6C, 0x00}):
		if pos := bytes.Index(data, []byte{0x3F, 0x00, 0x3E, 0x00}); pos > 10 {
			if decoded, err := ChangeEncoding(data[10:pos], "UTF-16LE", "UTF-8"); err == nil {
				if decl, ok := ParseXMLDeclaration(string(decoded)); ok {
					encodings = append(encodings, decl.Encoding)
				}
			}
		}
		encodings = append(encodings, "UTF-16LE")
	default:
		// Also tolerate leading ASCII whitespace before <?xml
		trimmed := bytes.TrimLeft(data, "\x09\x0A\x0D\x20")
		if bytes.HasPrefix(trimmed, []byte("<?xml")) {
			if pos := bytes.Index(trimmed, []byte("?>")); pos > 5 {
				if decl, ok := ParseXMLDeclaration(string(trimmed[5:pos])); ok {
					encodings = append(encodings, decl.Encoding)
				}
			}
			encodings = append(encodings, "UTF-8")
		} else {
			encodings = append(encodings, "UTF-8")
		}
	}
	return encodings
}

var reHeaderCharset = regexp.MustCompile(`(?i);\x20?charset=([^;]*)`)

// detectCandidateEncodings builds the ordered, deduplicated list of encodings
// to try, matching SimplePie::init() RFC 3023 precedence.
func detectCandidateEncodings(data []byte, inputOverride string, headers http.Header, sniffed string) []string {
	var list []string
	if inputOverride != "" {
		list = append(list, strings.ToUpper(strings.TrimSpace(inputOverride)))
	}

	if sniffed != "" {
		ct := ""
		if headers != nil {
			ct = headers.Get("Content-Type")
		}
		isAppXML := sniffed == "application/xml" || sniffed == "application/xml-dtd" ||
			sniffed == "application/xml-external-parsed-entity" ||
			(strings.HasPrefix(sniffed, "application/") && strings.HasSuffix(sniffed, "+xml"))
		isTextXML := sniffed == "text/xml" || sniffed == "text/xml-external-parsed-entity" ||
			(strings.HasPrefix(sniffed, "text/") && strings.HasSuffix(sniffed, "+xml"))

		switch {
		case isAppXML:
			if m := reHeaderCharset.FindStringSubmatch(ct); len(m) == 2 {
				cs := strings.Trim(strings.TrimSpace(m[1]), `"'`)
				if cs != "" {
					list = append(list, strings.ToUpper(cs))
				}
			}
			list = append(list, DetectXMLEncoding(data)...)
			list = append(list, "UTF-8")
		case isTextXML:
			if m := reHeaderCharset.FindStringSubmatch(ct); len(m) == 2 {
				cs := strings.Trim(strings.TrimSpace(m[1]), `"'`)
				if cs != "" {
					list = append(list, strings.ToUpper(cs))
				}
			}
			list = append(list, "US-ASCII")
		case strings.HasPrefix(sniffed, "text/"):
			list = append(list, "UTF-8")
		}
	}

	list = append(list, DetectXMLEncoding(data)...)
	list = append(list, "UTF-8", "ISO-8859-1")

	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, enc := range list {
		if enc == "" {
			continue
		}
		if _, ok := seen[enc]; ok {
			continue
		}
		seen[enc] = struct{}{}
		out = append(out, enc)
	}
	return out
}

// NormalizeEncoding standardises a character-set label using UTS #22
// normalisation rules, matching SimplePie\Misc::encoding().
func NormalizeEncoding(charset string) string {
	key := uts22Key(charset)
	if canonical, ok := encodingAliases[key]; ok {
		return canonical
	}
	return charset
}

// uts22Key normalises charset per UTS #22: removes non-alphanumeric chars and
// strips leading zeros after non-digit chars, then lowercases.
func uts22Key(s string) string {
	// Match PHP: strtolower(preg_replace('/(?:[^a-zA-Z0-9]+|([^0-9])0+)/', '\1', $charset))
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); {
		c := s[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit {
			i++
			continue
		}
		if isAlpha {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteByte(c)
			i++
			// Strip leading zeros directly following a non-digit character
			for i < len(s) && s[i] == '0' {
				i++
			}
			continue
		}
		b.WriteByte(c)
		i++
	}
	return b.String()
}

var encodingAliases = map[string]string{
	"big5":                "Big5",
	"csbig5":              "Big5",
	"big5hkscs":           "Big5-HKSCS",
	"eucjp":               "EUC-JP",
	"cseucpkdfmtjapanese": "EUC-JP",
	"gb18030":             "GB18030",
	"chinese":             "GBK",
	"cp936":               "GBK",
	"csgb2312":            "GBK",
	"csiso58gb231280":     "GBK",
	"gb2312":              "GBK",
	"gb231280":            "GBK",
	"gbk":                 "GBK",
	"isoir58":             "GBK",
	"ms936":               "GBK",
	"windows936":          "GBK",
	"csiso2022jp":         "ISO-2022-JP",
	"iso2022jp":           "ISO-2022-JP",
	"csisolatin2":         "ISO-8859-2",
	"iso88592":            "ISO-8859-2",
	"iso885921987":        "ISO-8859-2",
	"isoir101":            "ISO-8859-2",
	"l2":                  "ISO-8859-2",
	"latin2":              "ISO-8859-2",
	"csisolatin3":         "ISO-8859-3",
	"iso88593":            "ISO-8859-3",
	"iso885931988":        "ISO-8859-3",
	"isoir109":            "ISO-8859-3",
	"l3":                  "ISO-8859-3",
	"latin3":              "ISO-8859-3",
	"csisolatin4":         "ISO-8859-4",
	"iso88594":            "ISO-8859-4",
	"iso885941988":        "ISO-8859-4",
	"isoir110":            "ISO-8859-4",
	"l4":                  "ISO-8859-4",
	"latin4":              "ISO-8859-4",
	"csisolatincyrillic":  "ISO-8859-5",
	"cyrillic":            "ISO-8859-5",
	"iso88595":            "ISO-8859-5",
	"iso885951988":        "ISO-8859-5",
	"isoir144":            "ISO-8859-5",
	"arabic":              "ISO-8859-6",
	"asmo708":             "ISO-8859-6",
	"csisolatinarabic":    "ISO-8859-6",
	"ecma114":             "ISO-8859-6",
	"iso88596":            "ISO-8859-6",
	"iso885961987":        "ISO-8859-6",
	"isoir127":            "ISO-8859-6",
	"csisolatingreek":     "ISO-8859-7",
	"ecma118":             "ISO-8859-7",
	"elot928":             "ISO-8859-7",
	"greek":               "ISO-8859-7",
	"greek8":              "ISO-8859-7",
	"iso88597":            "ISO-8859-7",
	"iso885971987":        "ISO-8859-7",
	"isoir126":            "ISO-8859-7",
	"csisolatinhebrew":    "ISO-8859-8",
	"hebrew":              "ISO-8859-8",
	"iso88598":            "ISO-8859-8",
	"iso885981988":        "ISO-8859-8",
	"isoir138":            "ISO-8859-8",
	"iso88598i":           "ISO-8859-8-I",
	"csisolatin6":         "ISO-8859-10",
	"iso885910":           "ISO-8859-10",
	"iso8859101992":       "ISO-8859-10",
	"isoir157":            "ISO-8859-10",
	"l6":                  "ISO-8859-10",
	"latin6":              "ISO-8859-10",
	"iso885913":           "ISO-8859-13",
	"iso885914":           "ISO-8859-14",
	"iso8859141998":       "ISO-8859-14",
	"isoceltic":           "ISO-8859-14",
	"isoir199":            "ISO-8859-14",
	"l8":                  "ISO-8859-14",
	"latin8":              "ISO-8859-14",
	"iso885915":           "ISO-8859-15",
	"latin9":              "ISO-8859-15",
	"iso885916":           "ISO-8859-16",
	"iso8859162001":       "ISO-8859-16",
	"isoir226":            "ISO-8859-16",
	"l10":                 "ISO-8859-16",
	"latin10":             "ISO-8859-16",
	"cskoi8r":             "KOI8-R",
	"koi8r":               "KOI8-R",
	"koi8u":               "KOI8-U",
	"csmacintosh":         "macintosh",
	"mac":                 "macintosh",
	"macintosh":           "macintosh",
	"ansix341968":         "US-ASCII",
	"ansix341986":         "US-ASCII",
	"ascii":               "US-ASCII",
	"cp367":               "US-ASCII",
	"csascii":             "US-ASCII",
	"ibm367":              "US-ASCII",
	"iso646irv1991":       "US-ASCII",
	"iso646us":            "US-ASCII",
	"isoir6":              "US-ASCII",
	"us":                  "US-ASCII",
	"usascii":             "US-ASCII",
	"utf8":                "UTF-8",
	"utf16":               "UTF-16",
	"utf16be":             "UTF-16BE",
	"utf16le":             "UTF-16LE",
	"utf32":               "UTF-32",
	"utf32be":             "UTF-32BE",
	"utf32le":             "UTF-32LE",
	"csshiftjis":          "Windows-31J",
	"cswindows31j":        "Windows-31J",
	"mskanji":             "Windows-31J",
	"shiftjis":            "Windows-31J",
	"windows31j":          "Windows-31J",
	"iso885911":           "windows-874",
	"tis620":              "windows-874",
	"windows874":          "windows-874",
	"cseuckr":             "windows-949",
	"csksc56011987":       "windows-949",
	"euckr":               "windows-949",
	"isoir149":            "windows-949",
	"korean":              "windows-949",
	"ksc5601":             "windows-949",
	"ksc56011987":         "windows-949",
	"ksc56011989":         "windows-949",
	"windows949":          "windows-949",
	"windows1250":         "windows-1250",
	"windows1251":         "windows-1251",
	"cp819":               "windows-1252",
	"csisolatin1":         "windows-1252",
	"ibm819":              "windows-1252",
	"iso88591":            "windows-1252",
	"iso885911987":        "windows-1252",
	"isoir100":            "windows-1252",
	"l1":                  "windows-1252",
	"latin1":              "windows-1252",
	"windows1252":         "windows-1252",
	"windows1253":         "windows-1253",
	"csisolatin5":         "windows-1254",
	"iso88599":            "windows-1254",
	"iso885991989":        "windows-1254",
	"isoir148":            "windows-1254",
	"l5":                  "windows-1254",
	"latin5":              "windows-1254",
	"windows1254":         "windows-1254",
	"windows1255":         "windows-1255",
	"windows1256":         "windows-1256",
	"windows1257":         "windows-1257",
	"windows1258":         "windows-1258",
	"ibm866":              "IBM866",
	"cp866":               "IBM866",
	"866":                 "IBM866",
}

// Windows1252ToUTF8 converts Windows-1252 bytes to UTF-8, matching
// SimplePie\Misc::windows_1252_to_utf8() (including U+FFFD for undefined
// 0x81, 0x8D, 0x8F, 0x90, 0x9D).
func Windows1252ToUTF8(data []byte) []byte {
	var b bytes.Buffer
	b.Grow(len(data))
	for _, c := range data {
		if c < 0x80 {
			b.WriteByte(c)
			continue
		}
		if c >= 0xA0 {
			b.WriteRune(rune(c))
			continue
		}
		b.WriteRune(win1252High[c-0x80])
	}
	return b.Bytes()
}

var win1252High = [32]rune{
	0x20AC, 0xFFFD, 0x201A, 0x0192, 0x201E, 0x2026, 0x2020, 0x2021,
	0x02C6, 0x2030, 0x0160, 0x2039, 0x0152, 0xFFFD, 0x017D, 0xFFFD,
	0xFFFD, 0x2018, 0x2019, 0x201C, 0x201D, 0x2022, 0x2013, 0x2014,
	0x02DC, 0x2122, 0x0161, 0x203A, 0x0153, 0xFFFD, 0x017E, 0x0178,
}

// ChangeEncoding converts bytes from inputEncoding to outputEncoding.
//
// PHP equivalent: SimplePie\Misc::change_encoding().
func ChangeEncoding(data []byte, inputEncoding, outputEncoding string) ([]byte, error) {
	in := NormalizeEncoding(inputEncoding)
	out := NormalizeEncoding(outputEncoding)

	// Match SimplePie's US-ASCII truncation at first non-ASCII byte.
	if in == "US-ASCII" {
		for i, c := range data {
			if c >= 0x80 {
				data = data[:i]
				break
			}
		}
	}

	// Step 1: decode input to UTF-8.
	utf8Bytes, err := decodeToUTF8(data, in)
	if err != nil {
		return nil, err
	}

	// Step 2: encode UTF-8 to output.
	if out == "UTF-8" || out == "US-ASCII" {
		return utf8Bytes, nil
	}
	return encodeFromUTF8(utf8Bytes, out)
}

func decodeToUTF8(data []byte, canonical string) ([]byte, error) {
	switch canonical {
	case "UTF-8", "US-ASCII":
		if !utf8.Valid(data) {
			return nil, &Error{Kind: ErrEncoding, Op: "decode", Message: "invalid UTF-8 byte sequence"}
		}
		return data, nil
	case "windows-1252":
		return Windows1252ToUTF8(data), nil
	case "UTF-16":
		if bytes.HasPrefix(data, []byte{0xFE, 0xFF}) {
			return decodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.UseBOM))
		}
		if bytes.HasPrefix(data, []byte{0xFF, 0xFE}) {
			return decodeWithEncoding(data, unicode.UTF16(unicode.LittleEndian, unicode.UseBOM))
		}
		return decodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM))
	case "UTF-16BE":
		return decodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.UseBOM))
	case "UTF-16LE":
		return decodeWithEncoding(data, unicode.UTF16(unicode.LittleEndian, unicode.UseBOM))
	case "UTF-32":
		if bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0x00, 0x00}) {
			return decodeUTF32(data[4:], true)
		}
		if bytes.HasPrefix(data, []byte{0x00, 0x00, 0xFE, 0xFF}) {
			return decodeUTF32(data[4:], false)
		}
		return decodeUTF32(data, false)
	case "UTF-32BE":
		if bytes.HasPrefix(data, []byte{0x00, 0x00, 0xFE, 0xFF}) {
			data = data[4:]
		}
		return decodeUTF32(data, false)
	case "UTF-32LE":
		if bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0x00, 0x00}) {
			data = data[4:]
		}
		return decodeUTF32(data, true)
	}

	enc := lookupXTextEncoding(canonical)
	if enc == nil {
		return nil, &Error{Kind: ErrEncoding, Op: "decode", Message: "unsupported input encoding " + canonical}
	}
	return decodeWithEncoding(data, enc)
}

func encodeFromUTF8(data []byte, canonical string) ([]byte, error) {
	switch canonical {
	case "UTF-16BE":
		return encodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.IgnoreBOM))
	case "UTF-16LE":
		return encodeWithEncoding(data, unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM))
	case "UTF-16":
		return encodeWithEncoding(data, unicode.UTF16(unicode.BigEndian, unicode.UseBOM))
	}
	enc := lookupXTextEncoding(canonical)
	if enc == nil {
		return nil, &Error{Kind: ErrEncoding, Op: "encode", Message: "unsupported output encoding " + canonical}
	}
	return encodeWithEncoding(data, enc)
}

func decodeWithEncoding(data []byte, enc encoding.Encoding) ([]byte, error) {
	out, err := enc.NewDecoder().Bytes(data)
	if err != nil {
		return nil, &Error{Kind: ErrEncoding, Op: "decode", Message: err.Error(), Err: err}
	}
	return out, nil
}

func encodeWithEncoding(data []byte, enc encoding.Encoding) ([]byte, error) {
	out, err := enc.NewEncoder().Bytes(data)
	if err != nil {
		return nil, &Error{Kind: ErrEncoding, Op: "encode", Message: err.Error(), Err: err}
	}
	return out, nil
}

func decodeUTF32(data []byte, littleEndian bool) ([]byte, error) {
	if len(data)%4 != 0 {
		return nil, &Error{Kind: ErrEncoding, Op: "decode", Message: "UTF-32 byte length is not a multiple of 4"}
	}
	var out bytes.Buffer
	out.Grow(len(data))
	for i := 0; i < len(data); i += 4 {
		var cp uint32
		if littleEndian {
			cp = binary.LittleEndian.Uint32(data[i : i+4])
		} else {
			cp = binary.BigEndian.Uint32(data[i : i+4])
		}
		if cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF) {
			out.WriteRune(utf8.RuneError)
		} else {
			out.WriteRune(rune(cp))
		}
	}
	return out.Bytes(), nil
}

func lookupXTextEncoding(canonical string) encoding.Encoding {
	switch canonical {
	case "ISO-8859-2":
		return charmap.ISO8859_2
	case "ISO-8859-3":
		return charmap.ISO8859_3
	case "ISO-8859-4":
		return charmap.ISO8859_4
	case "ISO-8859-5":
		return charmap.ISO8859_5
	case "ISO-8859-6":
		return charmap.ISO8859_6
	case "ISO-8859-7":
		return charmap.ISO8859_7
	case "ISO-8859-8", "ISO-8859-8-I":
		return charmap.ISO8859_8
	case "ISO-8859-10":
		return charmap.ISO8859_10
	case "ISO-8859-13":
		return charmap.ISO8859_13
	case "ISO-8859-14":
		return charmap.ISO8859_14
	case "ISO-8859-15":
		return charmap.ISO8859_15
	case "ISO-8859-16":
		return charmap.ISO8859_16
	case "KOI8-R":
		return charmap.KOI8R
	case "KOI8-U":
		return charmap.KOI8U
	case "macintosh":
		return charmap.Macintosh
	case "windows-874":
		return charmap.Windows874
	case "windows-1250":
		return charmap.Windows1250
	case "windows-1251":
		return charmap.Windows1251
	case "windows-1252":
		return charmap.Windows1252
	case "windows-1253":
		return charmap.Windows1253
	case "windows-1254":
		return charmap.Windows1254
	case "windows-1255":
		return charmap.Windows1255
	case "windows-1256":
		return charmap.Windows1256
	case "windows-1257":
		return charmap.Windows1257
	case "windows-1258":
		return charmap.Windows1258
	case "IBM866":
		return charmap.CodePage866
	case "Windows-31J":
		return japanese.ShiftJIS
	case "EUC-JP":
		return japanese.EUCJP
	case "ISO-2022-JP":
		return japanese.ISO2022JP
	case "windows-949":
		return korean.EUCKR
	case "GBK":
		return simplifiedchinese.GBK
	case "GB18030":
		return simplifiedchinese.GB18030
	case "Big5", "Big5-HKSCS":
		return traditionalchinese.Big5
	default:
		return nil
	}
}
