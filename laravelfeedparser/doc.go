// Package laravelfeedparser integrates [github.com/bowerbird-si/laravel-go-feed-parser]
// with Laravel for Go applications.
//
// Register [New] in [laravel.Options.Packages] to wire feed fetching through
// Laravel's HTTP client ([go.laravel.com/httpclient]) with SSRF protection,
// redirect validation, timeouts, and response size caps, and feed/autodiscovery
// caching through Laravel's cache ([go.laravel.com/cache]):
//
//	opts := laravel.Options{
//		Packages: []laravel.Package{
//			laravelfeedparser.New(),
//		},
//	}
//
// Then fetch, discover, or parse feeds from any handler, job, command, or test
// context:
//
//	feed, err := laravelfeedparser.Fetch(r, "https://example.com/feed.xml")
//
// Configuration is loaded from FEED_PARSER_* environment variables first, then
// any callbacks passed to [New] run in order. Malformed configuration fails
// closed at application startup.
//
// Community package, not affiliated with Laravel.
package laravelfeedparser
