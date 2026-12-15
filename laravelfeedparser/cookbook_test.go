package laravelfeedparser_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
	"github.com/bowerbird-si/laravel-go-feed-parser/laravelfeedparser"
)

func TestCookbookLaravelRouteAndFake(t *testing.T) {
	t.Parallel()

	type itemDTO struct {
		Title     string `json:"title"`
		Permalink string `json:"permalink"`
		Date      string `json:"date"`
	}

	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravelfeedparser.New(func(cfg *laravelfeedparser.Config) {
				cfg.CacheDuration = 30 * time.Minute
				cfg.Timeout = 10 * time.Second
			}),
		},
		Routes: laravel.Routes{
			API: func(route *routing.Router, _ *config.Config) {
				route.Get("/feeds/preview", func(r *web.Request) *web.Response {
					target := r.URL.Query().Get("url")
					feed, err := laravelfeedparser.Fetch(r, target)
					if err != nil {
						if errors.Is(err, feedparser.ErrBlockedURL) {
							return web.JSON(map[string]string{"error": "URL is not allowed"}).WithStatus(http.StatusUnprocessableEntity)
						}
						return web.JSON(map[string]string{"error": "feed unavailable"}).WithStatus(http.StatusBadGateway)
					}
					items := make([]itemDTO, 0, len(feed.Items()))
					for _, it := range feed.Items() {
						dateStr := ""
						if dt := it.Date(); dt != nil {
							dateStr = dt.UTC().Format(time.RFC3339)
						}
						items = append(items, itemDTO{
							Title:     it.Title(),
							Permalink: it.Permalink(),
							Date:      dateStr,
						})
					}
					return web.JSON(map[string]any{
						"title": feed.Title(),
						"items": items,
					})
				})
			},
		},
	})

	httpclienttest.New(app).PreventStrayRequests().
		Respond("https://example.com/feed.xml", httpclienttest.Text(testRSS).
			WithHeader("Content-Type", "application/rss+xml"))

	app.Get("/api/feeds/preview?url=https://example.com/feed.xml").
		AssertOK().
		AssertSee("Laravel Feed Parser Test").
		AssertSee("First Entry")

	app.Get("/api/feeds/preview?url=http://169.254.169.254/latest/meta-data/").
		AssertStatus(http.StatusUnprocessableEntity)
}
