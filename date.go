// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
// SPDX-FileCopyrightText: 2004-2023 Ryan Parman, Sam Sneddon, Ryan McCue

package feedparser

import (
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DateParser parses feed date strings in W3C-DTF (ISO 8601), RFC 2822 / RFC 822
// (including multilingual weekday/month names, RFC 2822 comments, and legacy
// timezone abbreviations), RFC 850, C99 asctime, and common fallback formats.
// All parsed instants are normalised to UTC.
//
// PHP equivalent: SimplePie\Parse\Date.
type DateParser struct {
	callbacks []func(string) (time.Time, bool)
}

// NewDateParser returns a new [DateParser].
func NewDateParser() *DateParser {
	return &DateParser{}
}

// AddCallback registers a custom date parser tried before the built-in parsers.
//
// PHP equivalent: SimplePie\Parse\Date::add_callback().
func (p *DateParser) AddCallback(fn func(string) (time.Time, bool)) {
	if fn != nil {
		p.callbacks = append(p.callbacks, fn)
	}
}

// ParseDate parses a feed date string using the default [DateParser] and
// returns the UTC [time.Time] and true on success.
//
// PHP equivalent: SimplePie\Misc::parse_date().
func ParseDate(raw string) (time.Time, bool) {
	return defaultDateParser.Parse(raw)
}

var defaultDateParser = NewDateParser()

// Parse parses raw and returns the UTC [time.Time] and true on success.
//
// PHP equivalent: SimplePie\Parse\Date::parse().
func (p *DateParser) Parse(raw string) (time.Time, bool) {
	for _, cb := range p.callbacks {
		if t, ok := cb(raw); ok {
			return t.UTC(), true
		}
	}
	if t, ok := parseW3CDTF(raw); ok {
		return t.UTC(), true
	}
	if t, ok := parseRFC2822(raw); ok {
		return t.UTC(), true
	}
	if t, ok := parseRFC850(raw); ok {
		return t.UTC(), true
	}
	if t, ok := parseAsctime(raw); ok {
		return t.UTC(), true
	}
	if t, ok := parseFallbackDate(raw); ok {
		return t.UTC(), true
	}
	return time.Time{}, false
}

// RemoveRFC2822Comments removes nested parenthesised RFC 2822 comments from s.
//
// PHP equivalent: SimplePie\Parse\Date::remove_rfc2822_comments().
func RemoveRFC2822Comments(s string) string {
	pos := 0
	length := len(s)
	depth := 0
	var out strings.Builder
	out.Grow(length)

	for pos < length {
		idx := strings.IndexByte(s[pos:], '(')
		if idx < 0 {
			break
		}
		abs := pos + idx
		out.WriteString(s[pos:abs])
		pos = abs + 1
		if abs == 0 || s[abs-1] != '\\' {
			depth++
			for depth > 0 && pos < length {
				next := strings.IndexAny(s[pos:], "()")
				if next < 0 {
					pos = length
					break
				}
				pos += next
				if pos > 0 && s[pos-1] == '\\' {
					pos++
					continue
				}
				switch s[pos] {
				case '(':
					depth++
				case ')':
					depth--
				}
				pos++
			}
		} else {
			out.WriteByte('(')
		}
	}
	if pos < length {
		out.WriteString(s[pos:])
	}
	return out.String()
}

var (
	reW3CDTF = regexp.MustCompile(
		`^([0-9]{4})(?:-?([0-9]{2})(?:-?([0-9]{2})(?:[Tt\x09\x20]+([0-9]{2})(?::?([0-9]{2})(?::?([0-9]{2})(?:\.([0-9]*))?)?)?(?:(Z)|([+\-])([0-9]{1,2}):?([0-9]{1,2})))?)?)?$`,
	)
	reRFC2822 *regexp.Regexp
	reRFC850  *regexp.Regexp
	reAsctime *regexp.Regexp
)

func init() {
	dayPattern := buildAltPattern(dateDays)
	monthPattern := buildAltPattern(dateMonths)

	wsp := `[\x09\x20]`
	fws := `(?:` + wsp + `+|` + wsp + `*(?:\x0D\x0A` + wsp + `+)+)`
	optFWS := fws + `?`
	day := `([0-9]{1,2})`
	twoDigit := `([0-9]{2})`
	year := `([0-9]{2,4})`
	numZone := `([+\-])([0-9]{2})([0-9]{2})`
	charZone := `([A-Za-z]{1,5})`
	zone := `(?:` + numZone + `|` + charZone + `)`

	reRFC2822 = regexp.MustCompile(
		`(?i)(?:` + optFWS + dayPattern + optFWS + `,)?` + optFWS + day + fws + monthPattern + fws + year + fws + twoDigit + optFWS + `:` + optFWS + twoDigit + `(?:` + optFWS + `:` + optFWS + twoDigit + `)?` + fws + zone,
	)

	space := `[\x09\x20]+`
	reRFC850 = regexp.MustCompile(
		`(?i)^` + dayPattern + `,` + space + day + `-` + monthPattern + `-` + twoDigit + space + twoDigit + `:` + twoDigit + `:` + twoDigit + space + charZone + `$`,
	)

	reAsctime = regexp.MustCompile(
		`(?i)^` + dayPattern + space + monthPattern + space + day + space + twoDigit + `:` + twoDigit + `:` + twoDigit + space + `([0-9]{4})\x0A?\x00?$`,
	)
}

func buildAltPattern(m map[string]int) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	// Longest first so Go's leftmost-first RE2 matches full names before prefixes (e.g., "september" before "sep").
	sort.Slice(keys, func(i, j int) bool {
		if len(keys[i]) != len(keys[j]) {
			return len(keys[i]) > len(keys[j])
		}
		return keys[i] < keys[j]
	})
	quoted := make([]string, len(keys))
	for i, k := range keys {
		quoted[i] = regexp.QuoteMeta(k)
	}
	return `(` + strings.Join(quoted, `|`) + `)`
}

func parseW3CDTF(raw string) (time.Time, bool) {
	m := reW3CDTF.FindStringSubmatch(raw)
	if m == nil {
		return time.Time{}, false
	}
	year, _ := strconv.Atoi(m[1])
	month := 1
	if m[2] != "" {
		month, _ = strconv.Atoi(m[2])
	}
	day := 1
	if m[3] != "" {
		day, _ = strconv.Atoi(m[3])
	}
	hour := 0
	if m[4] != "" {
		hour, _ = strconv.Atoi(m[4])
	}
	minute := 0
	if m[5] != "" {
		minute, _ = strconv.Atoi(m[5])
	}
	second := 0
	if m[6] != "" {
		second, _ = strconv.Atoi(m[6])
	}
	if m[7] != "" {
		// Round fractional seconds like PHP round($second + $second_fraction).
		frac, _ := strconv.ParseFloat("0."+m[7], 64)
		second = int(math.Round(float64(second) + frac))
	}

	tzOffset := 0
	if m[9] != "" {
		tzH, _ := strconv.Atoi(m[10])
		tzM, _ := strconv.Atoi(m[11])
		tzOffset = tzH*3600 + tzM*60
		if m[9] == "-" {
			tzOffset = -tzOffset
		}
	}

	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if tzOffset != 0 {
		t = t.Add(-time.Duration(tzOffset) * time.Second)
	}
	return t, true
}

func parseRFC2822(raw string) (time.Time, bool) {
	cleaned := RemoveRFC2822Comments(raw)
	m := reRFC2822.FindStringSubmatch(cleaned)
	if m == nil {
		return time.Time{}, false
	}
	day, _ := strconv.Atoi(m[2])
	month, ok := lookupMonth(m[3])
	if !ok {
		return time.Time{}, false
	}
	year, _ := strconv.Atoi(m[4])
	hour, _ := strconv.Atoi(m[5])
	minute, _ := strconv.Atoi(m[6])
	second := 0
	if m[7] != "" {
		second, _ = strconv.Atoi(m[7])
	}

	var tzOffset int
	if m[8] != "" {
		tzH, _ := strconv.Atoi(m[9])
		tzM, _ := strconv.Atoi(m[10])
		tzOffset = tzH*3600 + tzM*60
		if m[8] == "-" {
			tzOffset = -tzOffset
		}
	} else {
		tzCode := strings.ToUpper(m[11])
		if off, ok := dateTimezones[tzCode]; ok {
			tzOffset = off
		}
	}

	if year < 50 {
		year += 2000
	} else if year < 1000 {
		year += 1900
	}

	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if tzOffset != 0 {
		t = t.Add(-time.Duration(tzOffset) * time.Second)
	}
	return t, true
}

func parseRFC850(raw string) (time.Time, bool) {
	m := reRFC850.FindStringSubmatch(raw)
	if m == nil {
		return time.Time{}, false
	}
	day, _ := strconv.Atoi(m[2])
	month, ok := lookupMonth(m[3])
	if !ok {
		return time.Time{}, false
	}
	year, _ := strconv.Atoi(m[4])
	hour, _ := strconv.Atoi(m[5])
	minute, _ := strconv.Atoi(m[6])
	second, _ := strconv.Atoi(m[7])
	tzCode := strings.ToUpper(m[8])
	tzOffset := dateTimezones[tzCode]

	if year < 50 {
		year += 2000
	} else {
		year += 1900
	}

	t := time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC)
	if tzOffset != 0 {
		t = t.Add(-time.Duration(tzOffset) * time.Second)
	}
	return t, true
}

func parseAsctime(raw string) (time.Time, bool) {
	m := reAsctime.FindStringSubmatch(raw)
	if m == nil {
		return time.Time{}, false
	}
	month, ok := lookupMonth(m[2])
	if !ok {
		return time.Time{}, false
	}
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	second, _ := strconv.Atoi(m[6])
	year, _ := strconv.Atoi(m[7])
	return time.Date(year, time.Month(month), day, hour, minute, second, 0, time.UTC), true
}

var fallbackLayouts = []string{
	time.RFC3339,
	time.RFC3339Nano,
	time.RFC1123Z,
	time.RFC1123,
	time.RFC822Z,
	time.RFC822,
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05",
	"2006-01-02 15:04",
	"2006/01/02 15:04:05",
	"2006/01/02",
	"January 2, 2006 3:04 PM",
	"January 2, 2006 15:04:05",
	"January 2 2006 3:04pm MST",
	"January 2, 2006",
	"Jan 2, 2006 15:04:05",
	"Jan 2, 2006",
	"2 Jan 2006 15:04:05",
	"2 Jan 2006",
	"02 Jan 2006 15:04:05",
	"Mon, 2 Jan 2006 15:04:05",
	"Monday, 2 Jan 2006 15:04:05",
}

func parseFallbackDate(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for _, layout := range fallbackLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	return time.Time{}, false
}

func lookupMonth(s string) (int, bool) {
	if m, ok := dateMonths[s]; ok {
		return m, true
	}
	if m, ok := dateMonths[strings.ToLower(s)]; ok {
		return m, true
	}
	return 0, false
}

var dateDays = map[string]int{
	// English
	"mon": 1, "monday": 1, "tue": 2, "tuesday": 2, "wed": 3, "wednesday": 3,
	"thu": 4, "thursday": 4, "fri": 5, "friday": 5, "sat": 6, "saturday": 6, "sun": 7, "sunday": 7,
	// Dutch
	"maandag": 1, "dinsdag": 2, "woensdag": 3, "donderdag": 4, "vrijdag": 5, "zaterdag": 6, "zondag": 7,
	// French
	"lundi": 1, "mardi": 2, "mercredi": 3, "jeudi": 4, "vendredi": 5, "samedi": 6, "dimanche": 7,
	// German
	"montag": 1, "mo": 1, "dienstag": 2, "di": 2, "mittwoch": 3, "mi": 3,
	"donnerstag": 4, "do": 4, "freitag": 5, "fr": 5, "samstag": 6, "sa": 6, "sonnabend": 6, "so": 7, "sonntag": 7,
	// Italian
	"lunedì": 1, "martedì": 2, "mercoledì": 3, "giovedì": 4, "venerdì": 5, "sabato": 6, "domenica": 7,
	// Spanish
	"lunes": 1, "martes": 2, "miércoles": 3, "jueves": 4, "viernes": 5, "sábado": 6, "domingo": 7,
	// Finnish
	"maanantai": 1, "tiistai": 2, "keskiviikko": 3, "torstai": 4, "perjantai": 5, "lauantai": 6, "sunnuntai": 7,
	// Hungarian
	"hétfő": 1, "kedd": 2, "szerda": 3, "csütörtok": 4, "péntek": 5, "szombat": 6, "vasárnap": 7,
	// Greek
	"Δευ": 1, "Τρι": 2, "Τετ": 3, "Πεμ": 4, "Παρ": 5, "Σαβ": 6, "Κυρ": 7,
	// Russian
	"Пн.": 1, "Вт.": 2, "Ср.": 3, "Чт.": 4, "Пт.": 5, "Сб.": 6, "Вс.": 7,
}

var dateMonths = map[string]int{
	// English
	"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3,
	"apr": 4, "april": 4, "may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7,
	"aug": 8, "august": 8, "sep": 9, "september": 9, "oct": 10, "october": 10,
	"nov": 11, "november": 11, "dec": 12, "december": 12,
	// Dutch
	"januari": 1, "februari": 2, "maart": 3, "mei": 5, "juni": 6, "juli": 7, "augustus": 8, "oktober": 10,
	// French
	"janvier": 1, "février": 2, "mars": 3, "avril": 4, "mai": 5, "juin": 6,
	"juillet": 7, "août": 8, "septembre": 9, "octobre": 10, "novembre": 11, "décembre": 12,
	// German
	"januar": 1, "februar": 2, "märz": 3, "mär": 3, "okt": 10, "dezember": 12, "dez": 12,
	// Italian
	"gennaio": 1, "febbraio": 2, "marzo": 3, "aprile": 4, "maggio": 5, "giugno": 6,
	"luglio": 7, "agosto": 8, "settembre": 9, "ottobre": 10, "dicembre": 12,
	// Spanish
	"enero": 1, "febrero": 2, "abril": 4, "mayo": 5, "junio": 6, "julio": 7,
	"septiembre": 9, "setiembre": 9, "octubre": 10, "noviembre": 11, "diciembre": 12,
	// Finnish
	"tammikuu": 1, "helmikuu": 2, "maaliskuu": 3, "huhtikuu": 4, "toukokuu": 5, "kesäkuu": 6,
	"heinäkuu": 7, "elokuu": 8, "suuskuu": 9, "lokakuu": 10, "marras": 11, "joulukuu": 12,
	// Hungarian
	"január": 1, "február": 2, "március": 3, "április": 4, "május": 5, "június": 6,
	"július": 7, "augusztus": 8, "szeptember": 9, "október": 10,
	// Greek
	"Ιαν": 1, "Φεβ": 2, "Μάώ": 3, "Μαώ": 3, "Απρ": 4, "Μάι": 5, "Μαϊ": 5, "Μαι": 5,
	"Ιούν": 6, "Ιον": 6, "Ιούλ": 7, "Ιολ": 7, "Αύγ": 8, "Αυγ": 8, "Σεπ": 9, "Οκτ": 10, "Νοέ": 11, "Δεκ": 12,
	// Russian
	"Янв": 1, "января": 1, "Фев": 2, "февраля": 2, "Мар": 3, "марта": 3, "Апр": 4, "апреля": 4,
	"Май": 5, "мая": 5, "Июн": 6, "июня": 6, "Июл": 7, "июля": 7, "Авг": 8, "августа": 8,
	"Сен": 9, "сентября": 9, "Окт": 10, "октября": 10, "Ноя": 11, "ноября": 11, "Дек": 12, "декабря": 12,
}

var dateTimezones = map[string]int{
	"ACDT": 37800, "ACIT": 28800, "ACST": 34200, "ACT": -18000, "ACWDT": 35100, "ACWST": 31500,
	"AEDT": 39600, "AEST": 36000, "AFT": 16200, "AKDT": -28800, "AKST": -32400, "AMDT": 18000,
	"AMT": -14400, "ANAST": 46800, "ANAT": 43200, "ART": -10800, "AZOST": -3600, "AZST": 18000,
	"AZT": 14400, "BIOT": 21600, "BIT": -43200, "BOT": -14400, "BRST": -7200, "BRT": -10800,
	"BST": 3600, "BTT": 21600, "CAST": 18000, "CAT": 7200, "CCT": 23400, "CDT": -18000,
	"CEDT": 7200, "CEST": 7200, "CET": 3600, "CGST": -7200, "CGT": -10800, "CHADT": 49500,
	"CHAST": 45900, "CIST": -28800, "CKT": -36000, "CLDT": -10800, "CLST": -14400, "COT": -18000,
	"CST": -21600, "CVT": -3600, "CXT": 25200, "DAVT": 25200, "DTAT": 36000, "EADT": -18000,
	"EAST": -21600, "EAT": 10800, "ECT": -18000, "EDT": -14400, "EEST": 10800, "EET": 7200,
	"EGT": -3600, "EKST": 21600, "EST": -18000, "FJT": 43200, "FKDT": -10800, "FKST": -14400,
	"FNT": -7200, "GALT": -21600, "GEDT": 14400, "GEST": 10800, "GFT": -10800, "GILT": 43200,
	"GIT": -32400, "GMT": 0, "GST": 14400, "GYT": -14400, "HAA": -10800, "HAC": -18000,
	"HADT": -32400, "HAE": -14400, "HAP": -25200, "HAR": -21600, "HAST": -36000, "HAT": -9000,
	"HAY": -28800, "HKST": 28800, "HMT": 18000, "HNA": -14400, "HNC": -21600, "HNE": -18000,
	"HNP": -28800, "HNR": -25200, "HNT": -12600, "HNY": -32400, "IRDT": 16200, "IRKST": 32400,
	"IRKT": 28800, "IRST": 12600, "JFDT": -10800, "JFST": -14400, "JST": 32400, "KGST": 21600,
	"KGT": 18000, "KOST": 39600, "KOVST": 28800, "KOVT": 25200, "KRAST": 28800, "KRAT": 25200,
	"KST": 32400, "LHDT": 39600, "LHST": 37800, "LINT": 50400, "LKT": 21600, "MAGST": 43200,
	"MAGT": 39600, "MAWT": 21600, "MDT": -21600, "MESZ": 7200, "MEZ": 3600, "MHT": 43200,
	"MIT": -34200, "MNST": 32400, "MSDT": 14400, "MSST": 10800, "MST": -25200, "MUT": 14400,
	"MVT": 18000, "MYT": 28800, "NCT": 39600, "NDT": -9000, "NFT": 41400, "NMIT": 36000,
	"NOVST": 25200, "NOVT": 21600, "NPT": 20700, "NRT": 43200, "NST": -12600, "NUT": -39600,
	"NZDT": 46800, "NZST": 43200, "OMSST": 25200, "OMST": 21600, "PDT": -25200, "PET": -18000,
	"PETST": 46800, "PETT": 43200, "PGT": 36000, "PHOT": 46800, "PHT": 28800, "PKT": 18000,
	"PMDT": -7200, "PMST": -10800, "PONT": 39600, "PST": -28800, "PWT": 32400, "PYST": -10800,
	"PYT": -14400, "RET": 14400, "ROTT": -10800, "SAMST": 18000, "SAMT": 14400, "SAST": 7200,
	"SBT": 39600, "SCDT": 46800, "SCST": 43200, "SCT": 14400, "SEST": 3600, "SGT": 28800,
	"SIT": 28800, "SRT": -10800, "SST": -39600, "SYST": 10800, "SYT": 7200, "TFT": 18000,
	"THAT": -36000, "TJT": 18000, "TKT": -36000, "TMT": 18000, "TOT": 46800, "TPT": 32400,
	"TRUT": 36000, "TVT": 43200, "TWT": 28800, "UT": 0, "UTC": 0, "UYST": -7200, "UYT": -10800,
	"UZT": 18000, "VET": -14400, "VLAST": 39600, "VLAT": 36000, "VOST": 21600, "VUT": 39600,
	"WAST": 7200, "WAT": 3600, "WDT": 32400, "WEST": 3600, "WFT": 43200, "WIB": 25200,
	"WIT": 32400, "WITA": 28800, "WKST": 18000, "WST": 28800, "YAKST": 36000, "YAKT": 32400,
	"YAPT": 36000, "YEKST": 21600, "YEKT": 18000, "Z": 0,
}
