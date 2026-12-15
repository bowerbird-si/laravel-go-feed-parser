# Migrating from PHP

Map existing `simplepie/simplepie` 1.9.0 PHP calls to `laravel-go-feed-parser` and review every deliberate difference before switching production code.

## Before and after

PHP (`simplepie/simplepie`):

```php
$feed = new \SimplePie\SimplePie();
$feed->set_feed_url('https://example.com/blog');
$feed->set_cache_duration(1800);
$feed->init();

$title = $feed->get_title();
foreach ($feed->get_items() as $item) {
    $headline = $item->get_title();
    $body = $item->get_content();
    $date = $item->get_gmdate('c');
}
```

Go (`feedparser`):

```go
parser, err := feedparser.New(
	feedparser.WithCache(feedparser.NewMemoryCache(256)),
	feedparser.WithCacheDuration(30*time.Minute),
)
if err != nil {
	return err
}
feed, err := parser.Fetch(ctx, "https://example.com/blog")
if err != nil {
	return err
}

title := feed.Title()
for _, item := range feed.Items() {
	headline := item.Title()
	body := item.Content(false)
	var date string
	if dt := item.Date(); dt != nil {
		date = dt.UTC().Format(time.RFC3339)
	}
}
```

## API mapping

| PHP (`SimplePie`) | Go (`feedparser` / `laravelfeedparser`) |
| --- | --- |
| `$sp->set_raw_data($xml); $sp->init();` | `feedparser.Parse([]byte(xml))` or `parser.ParseBytes(data, baseURL)` |
| `$sp->set_feed_url($url); $sp->init();` | `parser.Fetch(ctx, url)` or `laravelfeedparser.Fetch(r, url)` |
| `$sp->set_feed_url([$a, $b]); $sp->init();` | `parser.FetchAll(ctx, []string{a, b})` |
| `SimplePie::merge_items($feeds, $start, $end, $limit)` | `feedparser.MergeItems(feeds, start, end, limit)` |
| `$sp->get_type()` | `feed.Type()` (`TypeRSS20`, `TypeAtom10`, etc.) |
| `$sp->get_title()` / `get_description()` | `feed.Title()` / `feed.Description()` |
| `$sp->get_permalink()` / `subscribe_url($perm)` | `feed.Permalink()` / `feed.SubscribeURL(perm)` |
| `$sp->get_items($start, $len)` | `feed.Items()` / `feed.ItemsSlice(start, len)` |
| `$item->get_id($hash)` | `item.ID(hash)` |
| `$item->get_title()` | `item.Title()` |
| `$item->get_description($only)` / `get_content($only)` | `item.Description(only)` / `item.Content(only)` |
| `$item->get_gmdate($fmt)` / `get_date('U')` | `item.Date()` (`*time.Time`, format with `dt.UTC().Format(...)` or `dt.Unix()`) |
| `$item->get_enclosures()` | `item.Enclosures()` |
| `$sp->force_feed(true)` | `feedparser.WithForceFeed(true)` |
| `$sp->set_autodiscovery_level($lvl)` | `feedparser.WithAutodiscovery(lvl)` |
| `$sp->enable_order_by_date(false)` | `feedparser.WithOrderByDate(false)` |
| `$sp->set_input_encoding($enc)` | `feedparser.WithInputEncoding(enc)` |
| `$sp->set_output_encoding($enc)` | `feedparser.WithOutputEncoding(enc)` |
| `$sp->set_cache($psr16)` | `feedparser.WithCache(cache)` or Laravel default cache in `laravelfeedparser` |
| `$sp->force_cache_fallback(true)` | `feedparser.WithForceCacheFallback(true)` |
| `$sp->get_all_discovered_feeds()` | `feed.DiscoveredFeeds()` or `parser.Discover(ctx, url)` |

## Deliberate differences from PHP

Every `diverged` entry in [`parity.toml`](../parity.toml) is listed below:

1. **Legacy media embeds (`enclosure.legacy_embed`)**: `Enclosure::embed()`, `Enclosure::native_embed()`, and `Misc::output_javascript()` are omitted. They emitted Flash, Windows Media Player, and QuickTime HTML/JS markup. Read `enc.Link`, `enc.GetRealType()`, `enc.Width`, and `enc.Height` to render `<audio>` or `<video>` tags directly.
2. **Legacy direct database/socket cache drivers (`cache.legacy_drivers`)**: SimplePie's direct MySQL, Memcache, Memcached, and Redis cache drivers are replaced by the core `Cache` interface (`MemoryCache`, `FileCache`) and the `laravelfeedparser` adapter backed by `go.laravel.com/cache`.
3. **PHP runtime-specific APIs (`misc.legacy_php_apis`)**: `Registry` class overrides, `force_fsockopen()`, `set_curl_options()`, `handle_content_type()`, `get_favicon()`, `set_image_handler()`, locale-dependent `get_local_date()`, and optional microformats2 (`mf2`) parsing are omitted in favour of Go functional options, interfaces, and standard time formatting.

## Migration traps

- **Dates return `*time.Time`**: `Item.Date()` and `Item.UpdatedDate()` return `nil` when an item has no parseable date, or a UTC `*time.Time`. Format with Go layouts (such as `time.RFC3339`) rather than PHP `date()` format letters.
- **Local files and private networks are blocked by default**: `Fetch` and `Discover` accept only `http://` and `https://` URLs without credentials and reject `file://`, `localhost`, `127.0.0.1`, `::1`, RFC 1918 ranges, scoped IPv6 zones, and link-local addresses (`169.254.0.0/16`) with `ErrBlockedURL`. To parse a local feed file, read bytes with `os.ReadFile` and pass them to `feedparser.Parse`. In local tests against `httptest.Server`, pass `feedparser.WithAllowPrivateNetworks(true)` or stub responses with `httpclienttest.New`.
- **No `set_stupidly_fast()` shortcut**: to relax filtering for explicitly trusted feeds, pass `feedparser.WithOrderByDate(false)` with a custom `*feedparser.Sanitizer` where `EnforceAllowlist = false`, `StripHTMLTags = nil`, `StripAttributes = nil`, `StripAllEventHandlers = false`, `BlockUnsafeURLSchemes = false`, and `StripComments = false` (HTML DOM parsing and entity normalisation still apply).
- **Immutable `Parser` vs mutable `SimplePie`**: configure a `*feedparser.Parser` once with `New(...)` and reuse it safely across goroutines; each `Parse` or `Fetch` returns an independent `*Feed`.
- **Stricter XML and XSS defaults**: feeds with `<!ENTITY` DTD declarations or duplicate XML attributes return `ErrInvalidXML`, oversized documents return `ErrLimitExceeded`, Atom unknown/binary content types are HTML-escaped, and the sanitiser applies a positive passive-HTML allowlist (dropping `<svg>`, `<math>`, `<template>`, `<link>`, `<plaintext>`, comments, `on*` handlers, `iframe[srcdoc]`, and `javascript:`/`vbscript:`/`data:`/`file:` URLs) by default.
