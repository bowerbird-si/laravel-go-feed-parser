package laravelfeedparser_test

import (
	"fmt"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser"
)

func ExampleNew() {
	opts := laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(),
		},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/feed", func(r *web.Request) *web.Response {
					feed, err := laravelfeedparser.Fetch(r, "https://example.com/feed.xml")
					if err != nil {
						return web.Fail(err)
					}
					return web.Text(feed.Title())
				})
			},
		},
	}

	fmt.Println(len(opts.Packages))
	// Output:
	// 1
}
