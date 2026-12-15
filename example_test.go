package feedparser_test

import (
	"fmt"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func ExampleParse() {
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>Example Engineering Blog</title>
    <link>https://example.com/blog</link>
    <description>Synthetic feed for documentation.</description>
    <item>
      <title>First Release</title>
      <link>https://example.com/blog/first-release</link>
      <pubDate>Tue, 15 Dec 2026 10:30:00 GMT</pubDate>
      <description>&lt;p&gt;Hello &lt;strong&gt;world&lt;/strong&gt;.&lt;/p&gt;&lt;script&gt;alert(1)&lt;/script&gt;</description>
    </item>
  </channel>
</rss>`

	feed, err := feedparser.Parse([]byte(xml))
	if err != nil {
		panic(err)
	}
	item := feed.Item(0)
	fmt.Println(feed.Title())
	fmt.Println(item.Title())
	fmt.Println(item.Content(false))
	// Output:
	// Example Engineering Blog
	// First Release
	// <p>Hello <strong>world</strong>.</p>
}
