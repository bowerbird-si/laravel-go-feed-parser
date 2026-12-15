// Package feedparser is a Go port of simplepie/simplepie 1.9.0: a fault-tolerant
// RSS (0.9x, 1.0, 2.0) and Atom (0.3, 1.0) feed parser with common namespace
// support (Dublin Core, iTunes, Media RSS, GeoRSS, W3C Basic Geo, content:encoded),
// date normalisation, character-set detection, HTML sanitisation, feed
// autodiscovery, SSRF-safe HTTP fetching, and caching.
//
// This root package is framework-free and depends only on the Go standard
// library, golang.org/x/net, and golang.org/x/text. For Laravel for Go
// integration, import github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser.
//
// Community package, not affiliated with Laravel.
//
// Ported from simplepie/simplepie 1.9.0 (BSD-3-Clause).
package feedparser
