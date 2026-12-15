package laravelfeedparser

import (
	"net/http"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func TestLaravelHTTPClientMultiHopRedirectNeverRestoresCredentials(t *testing.T) {
	t.Parallel()

	var hop1Auth, hop2Auth, hop2Cookie, hop3Auth, hop3Cookie string
	httpClient := newLaravelHTTPClient(feedparser.FetchOptions{
		MaxRedirects: 5,
	})

	app := laraveltest.New(t, laravel.Options{
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Get("/test-redirect", func(r *web.Request) *web.Response {
					_, err := httpClient.Get(r, feedparser.HTTPRequest{
						URL: "https://origin-a.example/start",
						Headers: http.Header{
							"Authorization": {"Bearer top-secret"},
							"Cookie":        {"sid=secret"},
						},
					})
					if err != nil {
						return web.Text(err.Error()).WithStatus(http.StatusBadGateway)
					}
					return web.Text("ok")
				})
			},
		},
	})

	httpclienttest.New(app).PreventStrayRequests().
		Respond("https://origin-a.example/start", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			hop1Auth = req.Header.Get("Authorization")
			return httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://origin-b.example/hop2")
		})).
		Respond("https://origin-b.example/hop2", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			hop2Auth = req.Header.Get("Authorization")
			hop2Cookie = req.Header.Get("Cookie")
			return httpclienttest.Status(http.StatusFound).WithHeader("Location", "https://origin-b.example/hop3")
		})).
		Respond("https://origin-b.example/hop3", httpclienttest.AnswerFunc(func(req *httpclienttest.Request) httpclienttest.Answer {
			hop3Auth = req.Header.Get("Authorization")
			hop3Cookie = req.Header.Get("Cookie")
			return httpclienttest.Text("<rss version=\"2.0\"><channel><title>OK</title></channel></rss>").
				WithHeader("Content-Type", "application/rss+xml")
		}))

	app.Get("/test-redirect").AssertOK().AssertSee("ok")
	if hop1Auth != "Bearer top-secret" {
		t.Fatalf("expected hop 1 to receive Authorization, got %q", hop1Auth)
	}
	if hop2Auth != "" || hop2Cookie != "" {
		t.Errorf("hop 2 leaked credentials: auth=%q cookie=%q", hop2Auth, hop2Cookie)
	}
	if hop3Auth != "" || hop3Cookie != "" {
		t.Errorf("hop 3 restored credentials after cross-origin redirect: auth=%q cookie=%q", hop3Auth, hop3Cookie)
	}
}
