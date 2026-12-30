package feedparser_test

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

func loadJSONFile[T any](t *testing.T, relPath string) T {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", relPath))
	if err != nil {
		t.Fatalf("read %s: %v", relPath, err)
	}
	var out T
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal %s: %v", relPath, err)
	}
	return out
}

func indexFixturesByID[T any](t *testing.T, items []T, idOf func(T) string) map[string]T {
	t.Helper()
	out := make(map[string]T, len(items))
	for _, item := range items {
		id := idOf(item)
		if id == "" {
			t.Fatalf("fixture entry has empty id")
		}
		if _, dup := out[id]; dup {
			t.Fatalf("duplicate fixture id %q", id)
		}
		out[id] = item
	}
	return out
}

func requireFixture[T any](t *testing.T, m map[string]T, id string) T {
	t.Helper()
	v, ok := m[id]
	if !ok {
		t.Fatalf("missing expected fixture for case id %q", id)
	}
	return v
}

func TestConformanceDates(t *testing.T) {
	type dateCase struct {
		ID    string `json:"id"`
		Input string `json:"input"`
	}
	type dateFixture struct {
		ID        string  `json:"id"`
		Input     string  `json:"input"`
		Timestamp *int64  `json:"timestamp"`
		UTC       *string `json:"utc"`
	}
	cases := loadJSONFile[struct {
		Cases []dateCase `json:"cases"`
	}](t, "cases/dates.json")
	fixtures := loadJSONFile[struct {
		Cases []dateFixture `json:"cases"`
	}](t, "fixtures/dates.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f dateFixture) string { return f.ID })
	if len(cases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(cases.Cases), len(fixtures.Cases))
	}

	for _, c := range cases.Cases {
		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			got, ok := feedparser.ParseDate(c.Input)
			if exp.Timestamp == nil {
				if ok {
					t.Fatalf("expected parse failure for %q, got %s (%d)", c.Input, got.Format("2006-01-02T15:04:05Z"), got.Unix())
				}
				return
			}
			if !ok {
				t.Fatalf("expected timestamp %d (%s) for %q, got failure", *exp.Timestamp, *exp.UTC, c.Input)
			}
			if got.Unix() != *exp.Timestamp {
				t.Errorf("timestamp mismatch for %q: got %d (%s), want %d (%s)", c.Input, got.Unix(), got.Format("2006-01-02T15:04:05Z"), *exp.Timestamp, *exp.UTC)
			}
		})
	}
}

func TestConformanceIRI(t *testing.T) {
	type iriCase struct {
		ID       string `json:"id"`
		Base     string `json:"base"`
		Relative string `json:"relative"`
	}
	type iriFixture struct {
		ID       string  `json:"id"`
		Base     string  `json:"base"`
		Relative string  `json:"relative"`
		Result   *string `json:"result"`
	}
	cases := loadJSONFile[struct {
		Cases []iriCase `json:"cases"`
	}](t, "cases/iri.json")
	fixtures := loadJSONFile[struct {
		Cases []iriFixture `json:"cases"`
	}](t, "fixtures/iri.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f iriFixture) string { return f.ID })
	if len(cases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(cases.Cases), len(fixtures.Cases))
	}

	for _, c := range cases.Cases {
		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			res, ok := feedparser.AbsolutizeIRI(feedparser.ParseIRI(c.Base), feedparser.ParseIRI(c.Relative))
			if exp.Result == nil {
				if ok {
					t.Fatalf("expected false, got %q", res.GetIRI())
				}
				return
			}
			if !ok {
				t.Fatalf("expected %q, got false", *exp.Result)
			}
			if res.GetIRI() != *exp.Result {
				t.Errorf("got %q, want %q", res.GetIRI(), *exp.Result)
			}
		})
	}
}

func TestConformanceSanitize(t *testing.T) {
	type sanCase struct {
		ID                   string                       `json:"id"`
		Construct            string                       `json:"construct"`
		Input                string                       `json:"input"`
		Base                 string                       `json:"base"`
		StripHTMLTags        []string                     `json:"strip_htmltags"`
		HasStripHTMLTags     bool                         `json:"-"`
		EncodeInsteadOfStrip *bool                        `json:"encode_instead_of_strip"`
		StripAttributes      []string                     `json:"strip_attributes"`
		RenameAttributes     []string                     `json:"rename_attributes"`
		AddAttributes        map[string]map[string]string `json:"add_attributes"`
		StripComments        *bool                        `json:"strip_comments"`
		RemoveDiv            *bool                        `json:"remove_div"`
		HTTPSDomains         []string                     `json:"https_domains"`
	}
	type sanFixture struct {
		ID     string `json:"id"`
		Output string `json:"output"`
	}

	rawCases := loadJSONFile[struct {
		Cases []json.RawMessage `json:"cases"`
	}](t, "cases/sanitize.json")
	fixtures := loadJSONFile[struct {
		Cases []sanFixture `json:"cases"`
	}](t, "fixtures/sanitize.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f sanFixture) string { return f.ID })
	if len(rawCases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(rawCases.Cases), len(fixtures.Cases))
	}

	for _, raw := range rawCases.Cases {
		var c sanCase
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatalf("unmarshal sanitize case: %v", err)
		}
		var rawMap map[string]json.RawMessage
		_ = json.Unmarshal(raw, &rawMap)
		_, hasStripTags := rawMap["strip_htmltags"]
		_, hasStripAttrs := rawMap["strip_attributes"]

		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			san := feedparser.NewSanitizer()
			if hasStripTags {
				san.StripHTMLTags = c.StripHTMLTags
			}
			if c.EncodeInsteadOfStrip != nil {
				san.EncodeInsteadOfStrip = *c.EncodeInsteadOfStrip
			}
			if hasStripAttrs {
				san.StripAttributes = c.StripAttributes
			}
			if c.RenameAttributes != nil {
				san.RenameAttributes = c.RenameAttributes
			}
			if c.AddAttributes != nil {
				san.AddAttributes = c.AddAttributes
			}
			if c.StripComments != nil {
				san.StripComments = *c.StripComments
			}
			if c.RemoveDiv != nil {
				san.RemoveDiv = *c.RemoveDiv
			}
			if c.HTTPSDomains != nil {
				san.HTTPSDomains = c.HTTPSDomains
			}

			var ct feedparser.ConstructType
			switch c.Construct {
			case "text":
				ct = feedparser.ConstructText
			case "html":
				ct = feedparser.ConstructHTML
			case "xhtml":
				ct = feedparser.ConstructXHTML
			case "base64_html":
				ct = feedparser.ConstructBase64 | feedparser.ConstructHTML
			case "base64_text":
				ct = feedparser.ConstructBase64 | feedparser.ConstructText
			case "iri":
				ct = feedparser.ConstructIRI
			case "maybe_html":
				ct = feedparser.ConstructMaybeHTML
			default:
				t.Fatalf("unknown construct %q", c.Construct)
			}

			got := san.Sanitize(c.Input, ct, c.Base)
			if got != exp.Output {
				t.Errorf("sanitize mismatch:\n got: %q\nwant: %q", got, exp.Output)
			}
		})
	}
}

func TestConformanceDiscovery(t *testing.T) {
	type discCase struct {
		ID         string            `json:"id"`
		Kind       string            `json:"kind"`
		Headers    map[string]string `json:"headers"`
		Body       string            `json:"body"`
		BodyBase64 string            `json:"body_base64"`
		URL        string            `json:"url"`
		HTML       string            `json:"html"`
		RelLinks   []string          `json:"rel_links"`
	}
	type discFixture struct {
		ID                      string             `json:"id"`
		Kind                    string             `json:"kind"`
		SniffedType             string             `json:"sniffed_type"`
		Base                    string             `json:"base"`
		AutodiscoveryCandidates []string           `json:"autodiscovery_candidates"`
		LocalLinks              []string           `json:"local_links"`
		RemoteLinks             []string           `json:"remote_links"`
		RelLinks                map[string]*string `json:"rel_links"`
	}

	cases := loadJSONFile[struct {
		Cases []discCase `json:"cases"`
	}](t, "cases/discovery.json")
	fixtures := loadJSONFile[struct {
		Cases []discFixture `json:"cases"`
	}](t, "fixtures/discovery.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f discFixture) string { return f.ID })
	if len(cases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(cases.Cases), len(fixtures.Cases))
	}

	for _, c := range cases.Cases {
		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			switch c.Kind {
			case "sniffer":
				body := []byte(c.Body)
				if c.BodyBase64 != "" {
					var err error
					body, err = base64.StdEncoding.DecodeString(c.BodyBase64)
					if err != nil {
						t.Fatalf("base64 decode: %v", err)
					}
				}
				h := make(http.Header)
				for k, v := range c.Headers {
					h.Set(k, v)
				}
				got := feedparser.SniffContentType(h, body)
				if got != exp.SniffedType {
					t.Errorf("sniffed type mismatch: got %q, want %q", got, exp.SniffedType)
				}

			case "html_links":
				cands := feedparser.DiscoverLinksFromHTML([]byte(c.HTML), c.URL, feedparser.DefaultLimits())
				gotURLs := make([]string, 0, len(cands))
				for _, cand := range cands {
					gotURLs = append(gotURLs, cand.URL)
				}
				if !reflect.DeepEqual(gotURLs, exp.AutodiscoveryCandidates) {
					t.Errorf("autodiscovery candidates mismatch:\n got: %#v\nwant: %#v", gotURLs, exp.AutodiscoveryCandidates)
				}

				resp := &feedparser.HTTPResponse{
					StatusCode: 200,
					Headers:    http.Header{"Content-Type": {"text/html"}},
					Body:       []byte(c.HTML),
					FinalURL:   c.URL,
				}
				loc := feedparser.NewLocator(resp, nil, 10, feedparser.DefaultLimits())
				if gotBase := loc.BaseURL(); gotBase != exp.Base {
					t.Errorf("base mismatch: got %q, want %q", gotBase, exp.Base)
				}
				if gotLocal := loc.LocalLinks(); !reflect.DeepEqual(gotLocal, exp.LocalLinks) {
					t.Errorf("local_links mismatch:\n got: %#v\nwant: %#v", gotLocal, exp.LocalLinks)
				}
				if gotRemote := loc.RemoteLinks(); !reflect.DeepEqual(gotRemote, exp.RemoteLinks) {
					t.Errorf("remote_links mismatch:\n got: %#v\nwant: %#v", gotRemote, exp.RemoteLinks)
				}
				for rel, want := range exp.RelLinks {
					gotRel := loc.GetRelLink(rel)
					wantStr := ""
					if want != nil {
						wantStr = *want
					}
					if gotRel != wantStr {
						t.Errorf("rel %q mismatch: got %q, want %q", rel, gotRel, wantStr)
					}
				}
			default:
				t.Fatalf("unknown discovery kind %q", c.Kind)
			}
		})
	}
}

func TestConformanceEncodings(t *testing.T) {
	type encCase struct {
		ID            string  `json:"id"`
		XML           string  `json:"xml"`
		XMLBase64     string  `json:"xml_base64"`
		InputEncoding *string `json:"input_encoding"`
	}
	type encFixture struct {
		ID                string   `json:"id"`
		DetectedEncodings []string `json:"detected_encodings"`
		OK                bool     `json:"ok"`
		Title             *string  `json:"title"`
		ItemTitle         *string  `json:"item_title"`
		ItemDescription   *string  `json:"item_description"`
	}

	cases := loadJSONFile[struct {
		Cases []encCase `json:"cases"`
	}](t, "cases/encodings.json")
	fixtures := loadJSONFile[struct {
		Cases []encFixture `json:"cases"`
	}](t, "fixtures/encodings.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f encFixture) string { return f.ID })
	if len(cases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(cases.Cases), len(fixtures.Cases))
	}

	for _, c := range cases.Cases {
		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			raw := []byte(c.XML)
			if c.XMLBase64 != "" {
				var err error
				raw, err = base64.StdEncoding.DecodeString(c.XMLBase64)
				if err != nil {
					t.Fatalf("base64 decode: %v", err)
				}
			}

			detected := feedparser.DetectXMLEncoding(raw)
			if !reflect.DeepEqual(detected, exp.DetectedEncodings) {
				t.Errorf("DetectXMLEncoding mismatch: got %v, want %v", detected, exp.DetectedEncodings)
			}

			var opts []feedparser.Option
			if c.InputEncoding != nil {
				opts = append(opts, feedparser.WithInputEncoding(*c.InputEncoding))
			}
			feed, err := feedparser.Parse(raw, opts...)
			if !exp.OK {
				if err == nil {
					t.Fatalf("expected parse error, got success")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected parse error: %v", err)
			}
			assertOptStr(t, "title", feed.Title(), exp.Title)
			item0 := feed.Item(0)
			if item0 == nil {
				t.Fatalf("expected item 0")
			}
			assertOptStr(t, "item_title", item0.Title(), exp.ItemTitle)
			assertOptStr(t, "item_description", item0.Description(false), exp.ItemDescription)
		})
	}
}

func TestConformanceFeeds(t *testing.T) {
	type rawTagCheck struct {
		Scope     string `json:"scope"`
		Namespace string `json:"namespace"`
		Tag       string `json:"tag"`
	}
	type feedCase struct {
		ID            string        `json:"id"`
		Kind          string        `json:"kind"`
		XML           string        `json:"xml"`
		XMLBase64     string        `json:"xml_base64"`
		Feeds         []string      `json:"feeds"`
		Start         int           `json:"start"`
		End           int           `json:"end"`
		Limit         int           `json:"limit"`
		OrderByDate   *bool         `json:"order_by_date"`
		InputEncoding *string       `json:"input_encoding"`
		HTTPSDomains  []string      `json:"https_domains"`
		StripComments *bool         `json:"strip_comments"`
		RawTags       []rawTagCheck `json:"raw_tags"`
	}

	type authorFix struct {
		Name  *string `json:"name"`
		Link  *string `json:"link"`
		Email *string `json:"email"`
	}
	type categoryFix struct {
		Term        *string `json:"term"`
		Scheme      *string `json:"scheme"`
		Label       *string `json:"label"`
		LabelStrict *string `json:"label_strict"`
		Type        *string `json:"type"`
	}
	type captionFix struct {
		Type      *string `json:"type"`
		Language  *string `json:"language"`
		StartTime *string `json:"start_time"`
		EndTime   *string `json:"end_time"`
		Text      *string `json:"text"`
	}
	type creditFix struct {
		Role   *string `json:"role"`
		Scheme *string `json:"scheme"`
		Name   *string `json:"name"`
	}
	type ratingFix struct {
		Scheme *string `json:"scheme"`
		Value  *string `json:"value"`
	}
	type restrictionFix struct {
		Relationship *string `json:"relationship"`
		Type         *string `json:"type"`
		Value        *string `json:"value"`
	}
	type copyrightFix struct {
		URL         *string `json:"url"`
		Attribution *string `json:"attribution"`
	}
	type enclosureFix struct {
		Link              *string          `json:"link"`
		Type              *string          `json:"type"`
		RealType          *string          `json:"real_type"`
		Length            *int64           `json:"length"`
		Size              *float64         `json:"size"`
		Extension         *string          `json:"extension"`
		Handler           *string          `json:"handler"`
		Bitrate           *string          `json:"bitrate"`
		Channels          *int             `json:"channels"`
		Duration          *int             `json:"duration"`
		DurationFormatted *string          `json:"duration_formatted"`
		Expression        string           `json:"expression"`
		Framerate         *string          `json:"framerate"`
		Height            *string          `json:"height"`
		Width             *string          `json:"width"`
		Language          *string          `json:"language"`
		Medium            *string          `json:"medium"`
		Player            *string          `json:"player"`
		SamplingRate      *string          `json:"sampling_rate"`
		Title             *string          `json:"title"`
		Description       *string          `json:"description"`
		Hashes            []string         `json:"hashes"`
		Keywords          []string         `json:"keywords"`
		Thumbnails        []string         `json:"thumbnails"`
		Captions          []captionFix     `json:"captions"`
		Categories        []categoryFix    `json:"categories"`
		Copyright         *copyrightFix    `json:"copyright"`
		Credits           []creditFix      `json:"credits"`
		Ratings           []ratingFix      `json:"ratings"`
		Restrictions      []restrictionFix `json:"restrictions"`
	}
	type sourceFix struct {
		Title          *string       `json:"title"`
		Description    *string       `json:"description"`
		Permalink      *string       `json:"permalink"`
		LinksAlternate []string      `json:"links_alternate"`
		Authors        []authorFix   `json:"authors"`
		Contributors   []authorFix   `json:"contributors"`
		Categories     []categoryFix `json:"categories"`
		Copyright      *string       `json:"copyright"`
		Language       *string       `json:"language"`
		Latitude       *float64      `json:"latitude"`
		Longitude      *float64      `json:"longitude"`
		ImageURL       *string       `json:"image_url"`
	}
	type itemFix struct {
		ID               *string           `json:"id"`
		IDHash           *string           `json:"id_hash"`
		Title            *string           `json:"title"`
		Description      *string           `json:"description"`
		DescriptionOnly  *string           `json:"description_only"`
		Content          *string           `json:"content"`
		ContentOnly      *string           `json:"content_only"`
		Permalink        *string           `json:"permalink"`
		LinksAlternate   []string          `json:"links_alternate"`
		LinksEnclosure   []string          `json:"links_enclosure"`
		LinksRelated     []string          `json:"links_related"`
		DateTimestamp    *int64            `json:"date_timestamp"`
		DateGMDate       *string           `json:"date_gmdate"`
		UpdatedTimestamp *int64            `json:"updated_timestamp"`
		UpdatedGMDate    *string           `json:"updated_gmdate"`
		Authors          []authorFix       `json:"authors"`
		Contributors     []authorFix       `json:"contributors"`
		Categories       []categoryFix     `json:"categories"`
		Copyright        *string           `json:"copyright"`
		Latitude         *float64          `json:"latitude"`
		Longitude        *float64          `json:"longitude"`
		Thumbnail        map[string]string `json:"thumbnail"`
		Enclosures       []enclosureFix    `json:"enclosures"`
		Source           *sourceFix        `json:"source"`
	}
	type imageFix struct {
		Title  *string `json:"title"`
		URL    *string `json:"url"`
		Link   *string `json:"link"`
		Width  *int    `json:"width"`
		Height *int    `json:"height"`
	}
	type rawTagResult struct {
		Scope     string  `json:"scope"`
		Namespace string  `json:"namespace"`
		Tag       string  `json:"tag"`
		Count     int     `json:"count"`
		FirstData *string `json:"first_data"`
	}
	type feedFixture struct {
		ID                 string         `json:"id"`
		Kind               string         `json:"kind"`
		OK                 bool           `json:"ok"`
		HasError           bool           `json:"has_error"`
		Type               int            `json:"type"`
		Title              *string        `json:"title"`
		Description        *string        `json:"description"`
		Permalink          *string        `json:"permalink"`
		LinksAlternate     []string       `json:"links_alternate"`
		LinksSelf          []string       `json:"links_self"`
		LinksIANAAlternate []string       `json:"links_iana_alternate"`
		Language           *string        `json:"language"`
		Copyright          *string        `json:"copyright"`
		Latitude           *float64       `json:"latitude"`
		Longitude          *float64       `json:"longitude"`
		Base               string         `json:"base"`
		Image              *imageFix      `json:"image"`
		Authors            []authorFix    `json:"authors"`
		Contributors       []authorFix    `json:"contributors"`
		Categories         []categoryFix  `json:"categories"`
		ItemQuantity       int            `json:"item_quantity"`
		Items              []itemFix      `json:"items"`
		RawTags            []rawTagResult `json:"raw_tags"`
	}

	checkAuthors := func(t *testing.T, label string, got []feedparser.Author, want []authorFix) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s len: got %d (%+v), want %d (%+v)", label, len(got), got, len(want), want)
			return
		}
		for i := range want {
			assertOptStr(t, label+".name", got[i].Name, want[i].Name)
			assertOptStr(t, label+".link", got[i].Link, want[i].Link)
			assertOptStr(t, label+".email", got[i].Email, want[i].Email)
		}
	}

	checkCategories := func(t *testing.T, label string, got []feedparser.Category, want []categoryFix) {
		t.Helper()
		if len(got) != len(want) {
			t.Errorf("%s len: got %d (%+v), want %d (%+v)", label, len(got), got, len(want), want)
			return
		}
		for i := range want {
			assertOptStr(t, label+".term", got[i].Term, want[i].Term)
			assertOptStr(t, label+".scheme", got[i].Scheme, want[i].Scheme)
			assertOptStr(t, label+".label", got[i].GetLabel(false), want[i].Label)
			assertOptStr(t, label+".label_strict", got[i].GetLabel(true), want[i].LabelStrict)
			assertOptStr(t, label+".type", got[i].Type, want[i].Type)
		}
	}

	checkItem := func(t *testing.T, idx int, got *feedparser.Item, want itemFix) {
		t.Helper()
		assertOptStr(t, "item.id", got.ID(false), want.ID)
		assertOptStr(t, "item.id_hash", got.ID(true), want.IDHash)
		assertOptStr(t, "item.title", got.Title(), want.Title)
		assertOptStr(t, "item.description", got.Description(false), want.Description)
		assertOptStr(t, "item.description_only", got.Description(true), want.DescriptionOnly)
		assertOptStr(t, "item.content", got.Content(false), want.Content)
		assertOptStr(t, "item.content_only", got.Content(true), want.ContentOnly)
		assertOptStr(t, "item.permalink", got.Permalink(), want.Permalink)
		assertStringSlice(t, "item.links_alternate", got.Links("alternate"), want.LinksAlternate)
		assertStringSlice(t, "item.links_enclosure", got.Links("enclosure"), want.LinksEnclosure)
		assertStringSlice(t, "item.links_related", got.Links("related"), want.LinksRelated)

		gotDate := got.Date()
		if want.DateTimestamp == nil {
			if gotDate != nil {
				t.Errorf("item[%d].date: got %d, want nil", idx, gotDate.Unix())
			}
		} else {
			if gotDate == nil {
				t.Errorf("item[%d].date: got nil, want %d", idx, *want.DateTimestamp)
			} else if gotDate.Unix() != *want.DateTimestamp {
				t.Errorf("item[%d].date: got %d, want %d", idx, gotDate.Unix(), *want.DateTimestamp)
			}
		}

		gotUpdated := got.UpdatedDate()
		if want.UpdatedTimestamp == nil {
			if gotUpdated != nil {
				t.Errorf("item[%d].updated: got %d, want nil", idx, gotUpdated.Unix())
			}
		} else {
			if gotUpdated == nil {
				t.Errorf("item[%d].updated: got nil, want %d", idx, *want.UpdatedTimestamp)
			} else if gotUpdated.Unix() != *want.UpdatedTimestamp {
				t.Errorf("item[%d].updated: got %d, want %d", idx, gotUpdated.Unix(), *want.UpdatedTimestamp)
			}
		}

		checkAuthors(t, "item.authors", got.Authors(), want.Authors)
		checkAuthors(t, "item.contributors", got.Contributors(), want.Contributors)
		checkCategories(t, "item.categories", got.Categories(), want.Categories)
		assertOptStr(t, "item.copyright", got.Copyright(), want.Copyright)
		assertOptFloat(t, "item.latitude", got.Latitude(), want.Latitude)
		assertOptFloat(t, "item.longitude", got.Longitude(), want.Longitude)

		gotThumb := got.Thumbnail()
		if len(want.Thumbnail) == 0 {
			if gotThumb != nil {
				t.Errorf("item[%d].thumbnail: got %+v, want nil", idx, gotThumb)
			}
		} else {
			if gotThumb == nil {
				t.Errorf("item[%d].thumbnail: got nil, want %+v", idx, want.Thumbnail)
			} else {
				if gotThumb.URL != want.Thumbnail["url"] {
					t.Errorf("item[%d].thumbnail.url: got %q, want %q", idx, gotThumb.URL, want.Thumbnail["url"])
				}
				if gotThumb.Width != want.Thumbnail["width"] {
					t.Errorf("item[%d].thumbnail.width: got %q, want %q", idx, gotThumb.Width, want.Thumbnail["width"])
				}
				if gotThumb.Height != want.Thumbnail["height"] {
					t.Errorf("item[%d].thumbnail.height: got %q, want %q", idx, gotThumb.Height, want.Thumbnail["height"])
				}
			}
		}

		gotEncs := got.Enclosures()
		if len(gotEncs) != len(want.Enclosures) {
			t.Errorf("item[%d].enclosures len: got %d, want %d", idx, len(gotEncs), len(want.Enclosures))
		} else {
			for j, we := range want.Enclosures {
				ge := gotEncs[j]
				assertOptStr(t, "enc.link", ge.Link, we.Link)
				assertOptStr(t, "enc.type", ge.Type, we.Type)
				assertOptStr(t, "enc.real_type", ge.GetRealType(), we.RealType)
				assertOptInt64(t, "enc.length", ge.Length, we.Length)
				assertOptFloat(t, "enc.size", ge.GetSize(), we.Size)
				assertOptStr(t, "enc.extension", ge.GetExtension(), we.Extension)
				assertOptStr(t, "enc.handler", ge.GetHandler(), we.Handler)
				assertOptStr(t, "enc.bitrate", ge.Bitrate, we.Bitrate)
				assertOptInt(t, "enc.channels", ge.Channels, we.Channels)
				assertOptInt(t, "enc.duration", ge.Duration, we.Duration)
				assertOptStr(t, "enc.duration_formatted", ge.GetDurationHMS(), we.DurationFormatted)
				if ge.GetExpression() != we.Expression {
					t.Errorf("enc.expression: got %q, want %q", ge.GetExpression(), we.Expression)
				}
				assertOptStr(t, "enc.framerate", ge.Framerate, we.Framerate)
				assertOptStr(t, "enc.height", ge.Height, we.Height)
				assertOptStr(t, "enc.width", ge.Width, we.Width)
				assertOptStr(t, "enc.language", ge.Language, we.Language)
				assertOptStr(t, "enc.medium", ge.Medium, we.Medium)
				assertOptStr(t, "enc.player", ge.Player, we.Player)
				assertOptStr(t, "enc.sampling_rate", ge.SamplingRate, we.SamplingRate)
				assertOptStr(t, "enc.title", ge.Title, we.Title)
				assertOptStr(t, "enc.description", ge.Description, we.Description)
				assertStringSlice(t, "enc.hashes", ge.Hashes, we.Hashes)
				assertStringSlice(t, "enc.keywords", ge.Keywords, we.Keywords)
				assertStringSlice(t, "enc.thumbnails", ge.Thumbnails, we.Thumbnails)
				checkCategories(t, "enc.categories", ge.Categories, we.Categories)
				if len(ge.Captions) != len(we.Captions) {
					t.Errorf("enc.captions len: got %d, want %d", len(ge.Captions), len(we.Captions))
				} else {
					for k := range we.Captions {
						assertOptStr(t, "caption.type", ge.Captions[k].Type, we.Captions[k].Type)
						assertOptStr(t, "caption.lang", ge.Captions[k].Language, we.Captions[k].Language)
						assertOptStr(t, "caption.start", ge.Captions[k].StartTime, we.Captions[k].StartTime)
						assertOptStr(t, "caption.end", ge.Captions[k].EndTime, we.Captions[k].EndTime)
						assertOptStr(t, "caption.text", ge.Captions[k].Text, we.Captions[k].Text)
					}
				}
				if we.Copyright == nil {
					if ge.Copyright != nil {
						t.Errorf("enc.copyright: got %+v, want nil", ge.Copyright)
					}
				} else if ge.Copyright == nil {
					t.Errorf("enc.copyright: got nil, want %+v", we.Copyright)
				} else {
					assertOptStr(t, "enc.copyright.url", ge.Copyright.URL, we.Copyright.URL)
					assertOptStr(t, "enc.copyright.attribution", ge.Copyright.Attribution, we.Copyright.Attribution)
				}
				if len(ge.Credits) != len(we.Credits) {
					t.Errorf("enc.credits len: got %d, want %d", len(ge.Credits), len(we.Credits))
				} else {
					for k := range we.Credits {
						assertOptStr(t, "credit.role", ge.Credits[k].Role, we.Credits[k].Role)
						assertOptStr(t, "credit.scheme", ge.Credits[k].Scheme, we.Credits[k].Scheme)
						assertOptStr(t, "credit.name", ge.Credits[k].Name, we.Credits[k].Name)
					}
				}
				if len(ge.Ratings) != len(we.Ratings) {
					t.Errorf("enc.ratings len: got %d, want %d", len(ge.Ratings), len(we.Ratings))
				} else {
					for k := range we.Ratings {
						assertOptStr(t, "rating.scheme", ge.Ratings[k].Scheme, we.Ratings[k].Scheme)
						assertOptStr(t, "rating.value", ge.Ratings[k].Value, we.Ratings[k].Value)
					}
				}
				if len(ge.Restrictions) != len(we.Restrictions) {
					t.Errorf("enc.restrictions len: got %d, want %d", len(ge.Restrictions), len(we.Restrictions))
				} else {
					for k := range we.Restrictions {
						assertOptStr(t, "restriction.rel", ge.Restrictions[k].Relationship, we.Restrictions[k].Relationship)
						assertOptStr(t, "restriction.type", ge.Restrictions[k].Type, we.Restrictions[k].Type)
						assertOptStr(t, "restriction.value", ge.Restrictions[k].Value, we.Restrictions[k].Value)
					}
				}
			}
		}

		gotSrc := got.Source()
		if want.Source == nil {
			if gotSrc != nil {
				t.Errorf("item[%d].source: got non-nil, want nil", idx)
			}
		} else if gotSrc == nil {
			t.Errorf("item[%d].source: got nil, want non-nil", idx)
		} else {
			assertOptStr(t, "source.title", gotSrc.Title(), want.Source.Title)
			assertOptStr(t, "source.description", gotSrc.Description(), want.Source.Description)
			assertOptStr(t, "source.permalink", gotSrc.Permalink(), want.Source.Permalink)
			assertStringSlice(t, "source.links_alternate", gotSrc.Links("alternate"), want.Source.LinksAlternate)
			checkAuthors(t, "source.authors", gotSrc.Authors(), want.Source.Authors)
			checkAuthors(t, "source.contributors", gotSrc.Contributors(), want.Source.Contributors)
			checkCategories(t, "source.categories", gotSrc.Categories(), want.Source.Categories)
			assertOptStr(t, "source.copyright", gotSrc.Copyright(), want.Source.Copyright)
			assertOptStr(t, "source.language", gotSrc.Language(), want.Source.Language)
			assertOptFloat(t, "source.latitude", gotSrc.Latitude(), want.Source.Latitude)
			assertOptFloat(t, "source.longitude", gotSrc.Longitude(), want.Source.Longitude)
			assertOptStr(t, "source.image_url", gotSrc.ImageURL(), want.Source.ImageURL)
		}
	}

	cases := loadJSONFile[struct {
		Cases []feedCase `json:"cases"`
	}](t, "cases/feeds.json")
	fixtures := loadJSONFile[struct {
		Cases []feedFixture `json:"cases"`
	}](t, "fixtures/feeds.json")

	expByID := indexFixturesByID(t, fixtures.Cases, func(f feedFixture) string { return f.ID })
	if len(cases.Cases) != len(fixtures.Cases) {
		t.Fatalf("case/fixture count mismatch: %d vs %d", len(cases.Cases), len(fixtures.Cases))
	}

	for _, c := range cases.Cases {
		t.Run(c.ID, func(t *testing.T) {
			exp := requireFixture(t, expByID, c.ID)
			if c.Kind == "merge" {
				feeds := make([]*feedparser.Feed, 0, len(c.Feeds))
				for _, x := range c.Feeds {
					f, err := feedparser.Parse([]byte(x))
					if err != nil {
						t.Fatalf("parse merge feed: %v", err)
					}
					feeds = append(feeds, f)
				}
				merged := feedparser.MergeItems(feeds, c.Start, c.End, c.Limit)
				if len(merged) != len(exp.Items) {
					t.Fatalf("merged items len: got %d, want %d", len(merged), len(exp.Items))
				}
				for i, it := range merged {
					checkItem(t, i, it, exp.Items[i])
				}
				return
			}

			raw := []byte(c.XML)
			if c.XMLBase64 != "" {
				var err error
				raw, err = base64.StdEncoding.DecodeString(c.XMLBase64)
				if err != nil {
					t.Fatalf("base64 decode: %v", err)
				}
			}
			var opts []feedparser.Option
			if c.OrderByDate != nil {
				opts = append(opts, feedparser.WithOrderByDate(*c.OrderByDate))
			}
			if c.InputEncoding != nil {
				opts = append(opts, feedparser.WithInputEncoding(*c.InputEncoding))
			}
			if c.HTTPSDomains != nil {
				opts = append(opts, feedparser.WithHTTPSDomains(c.HTTPSDomains))
			}
			if c.StripComments != nil {
				opts = append(opts, feedparser.WithStripComments(*c.StripComments))
			}

			feed, err := feedparser.Parse(raw, opts...)
			if !exp.OK {
				if err == nil {
					t.Fatalf("expected parse failure for %s, got type=%d", c.ID, feed.Type())
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected parse error for %s: %v", c.ID, err)
			}

			if int(feed.Type()) != exp.Type {
				t.Errorf("feed.Type(): got %d, want %d", int(feed.Type()), exp.Type)
			}
			assertOptStr(t, "feed.title", feed.Title(), exp.Title)
			assertOptStr(t, "feed.description", feed.Description(), exp.Description)
			assertOptStr(t, "feed.permalink", feed.Permalink(), exp.Permalink)
			assertStringSlice(t, "feed.links_alternate", feed.Links("alternate"), exp.LinksAlternate)
			assertStringSlice(t, "feed.links_self", feed.Links("self"), exp.LinksSelf)
			assertStringSlice(t, "feed.links_iana_alternate", feed.Links(feedparser.IANALinkRelationsRegistry+"alternate"), exp.LinksIANAAlternate)
			assertOptStr(t, "feed.language", feed.Language(), exp.Language)
			assertOptStr(t, "feed.copyright", feed.Copyright(), exp.Copyright)
			assertOptFloat(t, "feed.latitude", feed.Latitude(), exp.Latitude)
			assertOptFloat(t, "feed.longitude", feed.Longitude(), exp.Longitude)
			if feed.Base(nil) != exp.Base {
				t.Errorf("feed.Base(): got %q, want %q", feed.Base(nil), exp.Base)
			}
			if exp.Image != nil {
				assertOptStr(t, "image.title", feed.ImageTitle(), exp.Image.Title)
				assertOptStr(t, "image.url", feed.ImageURL(), exp.Image.URL)
				assertOptStr(t, "image.link", feed.ImageLink(), exp.Image.Link)
				assertOptInt(t, "image.width", feed.ImageWidth(), exp.Image.Width)
				assertOptInt(t, "image.height", feed.ImageHeight(), exp.Image.Height)
			}
			checkAuthors(t, "feed.authors", feed.Authors(), exp.Authors)
			checkAuthors(t, "feed.contributors", feed.Contributors(), exp.Contributors)
			checkCategories(t, "feed.categories", feed.Categories(), exp.Categories)
			if feed.ItemQuantity(0) != exp.ItemQuantity {
				t.Errorf("feed.ItemQuantity: got %d, want %d", feed.ItemQuantity(0), exp.ItemQuantity)
			}

			items := feed.ItemsSlice(c.Start, c.End)
			if len(items) != len(exp.Items) {
				t.Fatalf("items len: got %d, want %d", len(items), len(exp.Items))
			}
			for i, it := range items {
				checkItem(t, i, it, exp.Items[i])
			}

			for _, rt := range exp.RawTags {
				var tags []*feedparser.Element
				switch rt.Scope {
				case "feed":
					tags = feed.FeedTags(rt.Namespace, rt.Tag)
				case "channel":
					tags = feed.ChannelTags(rt.Namespace, rt.Tag)
				case "image":
					tags = feed.ImageTags(rt.Namespace, rt.Tag)
				case "item0":
					if len(items) > 0 {
						tags = items[0].ItemTags(rt.Namespace, rt.Tag)
					}
				}
				if len(tags) != rt.Count {
					t.Errorf("raw_tags %s %s:%s count: got %d, want %d", rt.Scope, rt.Namespace, rt.Tag, len(tags), rt.Count)
				}
				if rt.FirstData != nil && len(tags) > 0 && tags[0].Data != *rt.FirstData {
					t.Errorf("raw_tags %s %s:%s first_data: got %q, want %q", rt.Scope, rt.Namespace, rt.Tag, tags[0].Data, *rt.FirstData)
				}
			}
		})
	}
}

func assertOptStr(t *testing.T, label, got string, want *string) {
	t.Helper()
	w := ""
	if want != nil {
		w = *want
	}
	if got != w {
		t.Errorf("%s: got %q, want %q", label, got, w)
	}
}

func assertStringSlice(t *testing.T, label string, got, want []string) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s: got %#v, want %#v", label, got, want)
	}
}

func assertOptInt(t *testing.T, label string, got, want *int) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s: got %d, want nil", label, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s: got nil, want %d", label, *want)
		return
	}
	if *got != *want {
		t.Errorf("%s: got %d, want %d", label, *got, *want)
	}
}

func assertOptInt64(t *testing.T, label string, got, want *int64) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s: got %d, want nil", label, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s: got nil, want %d", label, *want)
		return
	}
	if *got != *want {
		t.Errorf("%s: got %d, want %d", label, *got, *want)
	}
}

func assertOptFloat(t *testing.T, label string, got, want *float64) {
	t.Helper()
	if want == nil {
		if got != nil {
			t.Errorf("%s: got %v, want nil", label, *got)
		}
		return
	}
	if got == nil {
		t.Errorf("%s: got nil, want %v", label, *want)
		return
	}
	if math.Abs(*got-*want) > 1e-9 {
		t.Errorf("%s: got %v, want %v", label, *got, *want)
	}
}

func TestSanitizeFragmentTokens(t *testing.T) {
	s := feedparser.NewSanitizer()
	s.StripComments = false
	for _, tc := range []struct{ input, want string }{
		{"<p><!-- a &amp; b &#65; --></p>", "<p><!-- a &amp; b &#65; --></p>"},
		{"<pre>\nx</pre>", "<pre>\nx</pre>"},
		{"<pre><td>\n<b>y</b></td>z", "<pre>\n<b>y</b>z</pre>"},
		{"<table><caption>c<th>x</th></table>", "<table><caption>c</caption><tbody><tr><th>x</th></tr></tbody></table>"},
		{"<table><tr><td>x</th>z</table>", "<table><tbody><tr><td>xz</td></tr></tbody></table>"},
		{"<noscript> x</noscript>y", "y"},
		{"<svg><![CDATA[ &amp; <b> ]]></svg>", ""},
	} {
		if got := s.Sanitize(tc.input, feedparser.ConstructHTML, ""); got != tc.want {
			t.Errorf("%q => %q, want %q", tc.input, got, tc.want)
		}
	}
}
