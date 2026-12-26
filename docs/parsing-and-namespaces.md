# Parsing and namespaces

Read RSS 0.9x, 1.0, and 2.0 plus Atom 0.3 and 1.0 feeds with Dublin Core, content:encoded, iTunes, Media RSS, and GeoRSS metadata, normalised dates, and legacy charsets.

## Supported feed formats

`Feed.Type()` returns a `FeedType` bitmask matching SimplePie's `TYPE_*` constants:

| Format | Bitmask | Matches |
| --- | --- | --- |
| RSS 0.90 (RDF) | `TypeRSS090` | `TypeRSSRDF`, `TypeRSSAll`, `TypeAll` |
| RSS 0.91 Netscape / Userland | `TypeRSS091Netscape`, `TypeRSS091Userland` | `TypeRSS091`, `TypeRSSAll`, `TypeAll` |
| RSS 0.92 / 0.93 / 0.94 | `TypeRSS092`, `TypeRSS093`, `TypeRSS094` | `TypeRSSAll`, `TypeAll` |
| RSS 1.0 (RDF) | `TypeRSS10` | `TypeRSSRDF`, `TypeRSSAll`, `TypeAll` |
| RSS 2.0 | `TypeRSS20` | `TypeRSSAll`, `TypeAll` |
| Atom 0.3 | `TypeAtom03` | `TypeAtomAll`, `TypeAll` |
| Atom 1.0 | `TypeAtom10` | `TypeAtomAll`, `TypeAll` |

Documents whose root element is not RSS, RDF, or Atom return `ErrNotAFeed`. Malformed XML returns `ErrInvalidXML`.

## Namespaces

Every element and attribute with a prefix needs that prefix declared (`xmlns:p="..."`) on its own element or on one around it. A prefix that is not declared, a prefix declared with an empty namespace name, a declaration that XML forbids (such as `xml` bound to another namespace), and a closing tag that differs from its opening tag return `ErrInvalidXML`, as SimplePie's parser refuses them. A namespace name may be written with character references: `http://www.w3.org/2005&#47;Atom` is the namespace of Atom.

A namespace name is resolved once, at its declaration. At most 256 namespace declarations may be in scope at one time (`MaxXMLNamespaceDeclarations`, a fixed bound that is not a field of `Limits`); a feed with more is refused with `ErrLimitExceeded`. Declare namespaces on the outer elements instead of again on each element inside.

## Feed and item accessors

Accessors follow SimplePie's namespace fallback order:

- **Feed metadata**: `Title()`, `Description()`, `Permalink()`, `Link(index, rel)`, `Links(rel)`, `SubscribeURL(permanent)`, `Authors()`, `Contributors()`, `Categories()`, `Copyright()`, `Language()`, `ImageTitle()`, `ImageURL()`, `ImageLink()`, `ImageWidth()` (default `88`), `ImageHeight()` (default `31`), `Latitude()`, `Longitude()`, and `Base(el)`.
- **Item metadata**: `ID(hash)`, `Title()`, `Description(descriptionOnly)`, `Content(contentOnly)`, `Permalink()`, `Link(index, rel)`, `Links(rel)`, `Authors()`, `Contributors()`, `Categories()`, `Copyright()`, `Latitude()`, `Longitude()`, `Thumbnail()`, `Source()`, and `Enclosures()`.
- **Raw tag inspection**: `Feed.FeedTags(ns, tag)`, `Feed.ChannelTags(ns, tag)`, `Feed.ImageTags(ns, tag)`, and `Item.ItemTags(ns, tag)` expose underlying parsed XML nodes for custom extension namespaces.

## Ordering, slicing, and merging feeds

By default, `Feed.Items()` sorts items newest-first while preserving original feed order for equal timestamps and placing undated items before dated ones (matching `SimplePie::sort_items()`). Call `WithOrderByDate(false)` to keep document order.

- `Feed.ItemsSlice(start, length)` slices the sorted item list.
- `Feed.ItemQuantity(max)` returns the item count, capped at `max` when `max > 0`.
- `feedparser.MergeItems(feeds, start, end, limit)` merges multiple parsed feeds with an optional per-feed `limit`, matching `SimplePie::merge_items()`.
- `Parser.FetchAll(ctx, urls)` fetches multiple URLs, merges all feeds that succeeded, and returns per-URL errors alongside the merged feed.

## Enclosures, Media RSS, and iTunes

`Item.Enclosures()` collects RSS `<enclosure>`, Atom `<link rel="enclosure">`, and Media RSS `<media:group>` / `<media:content>` elements (normalising common Media RSS namespace URI typos). Media metadata inherits from `<channel>` -> `<item>` -> `<media:group>` -> `<media:content>`:

- **Core fields**: `Link`, `Type`, `Length`, `Duration` (`*int` seconds), `Title`, `Description`, `Width`, `Height`, `Medium`, `Expression`, `Bitrate`, `Framerate`, `SamplingRate`, `Channels`, `Language`
- **Metadata collections**: `Captions`, `Categories`, `Copyright`, `Credits`, `Hashes`, `Keywords`, `Player`, `Ratings`, `Restrictions`, `Thumbnails`
- **Helper methods**: `GetDurationHMS()` (formats `HH:MM:SS`), `GetSize()` (MiB), `GetExtension()`, `GetRealType()`, `GetHandler()`, `GetExpression()`

## Dates and timezone normalisation

`DateParser` normalises feed timestamps to UTC:

- W3C-DTF / ISO 8601 (including compact forms, fractional seconds with half-up rounding, date-only, year-month, and year-only)
- RFC 2822 / RFC 5322 (including nested parenthetical comments, 2-digit years, 150+ timezone abbreviations, and day/month names across English, Dutch, French, German, Italian, Spanish, Polish, Norwegian, Danish, and Swedish)
- RFC 850 and C `asctime()` formats

Use `Item.Date()` / `Item.UpdatedDate()` for UTC `*time.Time` values (format with Go's `dt.UTC().Format(time.RFC3339)`), or `Item.RawDate()` / `Item.RawUpdatedDate()` for the original unparsed string. Register custom parsers with `DateParser.AddCallback`.

## Character-set detection and transcoding

`feedparser` detects encodings using RFC 3023 precedence:

1. Explicit `WithInputEncoding(...)` override (if configured)
2. HTTP `Content-Type` charset parameter (when fetched over HTTP; `text/xml` without a charset parameter also adds `US-ASCII` per RFC 3023)
3. UTF-8, UTF-16BE/LE, or UTF-32BE/LE BOM
4. XML declaration `encoding="..."` attribute
5. Fallback to `UTF-8` and `ISO-8859-1`

Legacy encodings (including `ISO-8859-*`, `Windows-1252`, `Shift_JIS`, `EUC-JP`, `EUC-KR`, `GBK`, `GB18030`, `Big5`, `KOI8-R`, `KOI8-U`, and `IBM866`) are transcoded to UTF-8 via `golang.org/x/text`. Use `WithOutputEncoding(...)` if a downstream consumer requires a non-UTF-8 output encoding.
