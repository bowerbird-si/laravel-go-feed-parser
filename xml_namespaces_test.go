package feedparser_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	feedparser "github.com/bowerbird-si/laravel-go-feed-parser"
)

const (
	atomNs = feedparser.NamespaceAtom10
	xmlNs  = feedparser.NamespaceXML

	undeclaredPrefix = "an element or an attribute uses a namespace prefix that is not declared"
	reservedPrefix   = "a namespace declaration binds a prefix or a namespace name that XML reserves"
	emptyNamespace   = "a namespace prefix is declared with an empty namespace name"
)

// parseFeed reads a feed with the default limits.
func parseFeed(t *testing.T, xml string) *feedparser.Feed {
	t.Helper()
	feed, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits()))
	if err != nil {
		t.Fatalf("Parse: %v\n%s", err, xml)
	}
	return feed
}

// refusedFeed gives the error of a feed that is refused.
func refusedFeed(t *testing.T, xml string) error {
	t.Helper()
	_, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits()))
	if err == nil {
		t.Fatalf("the feed is read: %s", xml)
	}
	return err
}

// invalidXML gives the error of a feed that is refused as invalid XML.
func invalidXML(t *testing.T, xml string) error {
	t.Helper()
	err := refusedFeed(t, xml)
	if !errors.Is(err, feedparser.ErrInvalidXML) {
		t.Fatalf("not an XML error: %v", err)
	}
	return err
}

// namespaceName gives a name of n bytes.
func namespaceName(n int) string {
	var b strings.Builder
	b.WriteString("urn:x-test:")
	for b.Len() < n {
		b.WriteString("abcdefghijklmnopqrstuvwxyz0123456789")
	}
	return b.String()[:n]
}

// bestRead gives the shortest of three readings of `read`, with the garbage collected before each.
func bestRead(read func() time.Duration) time.Duration {
	best := time.Hour
	for range 3 {
		runtime.GC()
		if d := read(); d < best {
			best = d
		}
	}
	return best
}

// nineLevels opens a feed with nine nested elements that each declare one namespace of nameLen bytes.
func nineLevels(nameLen int) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<feed xmlns="%s"><title>T</title><entry><title>E</title>`, atomNs)
	for i := range 9 {
		fmt.Fprintf(&b, `<l%d xmlns:p%d="%s">`, i, i, namespaceName(nameLen)+string(rune('a'+i)))
	}
	return b.String()
}

const nineLevelsClose = `</l8></l7></l6></l5></l4></l3></l2></l1></l0></entry></feed>`

func TestANamespaceNameWrittenWithReferencesIsThatName(t *testing.T) {
	// The default namespace and a prefix, each written with a reference for one character.
	for _, name := range []string{
		"http://www.w3.org/2005&#47;Atom",
		"http:&#x2F;&#x2F;www.w3.org&#x2f;2005&#x2F;Atom",
	} {
		for _, xml := range []string{
			fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry><title>E1</title></entry></feed>`, name),
			fmt.Sprintf(`<a:feed xmlns:a="%s"><a:title>T</a:title><a:entry><a:title>E1</a:title></a:entry></a:feed>`, name),
			// A second prefix for the namespace the root already declares.
			fmt.Sprintf(`<feed xmlns="%s" xmlns:a="%s"><title>T</title><a:entry><a:title>E1</a:title></a:entry></feed>`, atomNs, name),
		} {
			feed := parseFeed(t, xml)
			if feed.Title() != "T" || len(feed.Items()) != 1 || feed.Items()[0].Title() != "E1" {
				t.Errorf("%s: title %q, %d items", xml, feed.Title(), len(feed.Items()))
			}
		}
	}
	// Other namespaces of a feed, and the namespace of XHTML content.
	feed := parseFeed(t, `<feed xmlns="http://www.w3.org/2005&#47;Atom"`+
		` xmlns:itunes="http://www.itunes.com/dtds/podcast&#45;1.0.dtd"`+
		` xmlns:media="http://search.yahoo.com/mrss&#47;"><title>T</title>`+
		`<entry><title type="xhtml"><div xmlns="http://www.w3.org/1999/&#120;html">Hello <b>world</b></div></title>`+
		`<itunes:author>Jane</itunes:author><media:content url="https://e.test/v.mp4" type="video/mp4"/></entry></feed>`)
	item := feed.Items()[0]
	if item.Title() != "Hello <b>world</b>" {
		t.Errorf("title %q", item.Title())
	}
	if tags := item.ItemTags(feedparser.NamespaceITunes, "author"); len(tags) != 1 || tags[0].Data != "Jane" {
		t.Errorf("the iTunes namespace is read through a reference: %v", tags)
	}
	if len(item.Enclosures()) != 1 {
		t.Errorf("the Media RSS namespace is read through a reference: %d enclosures", len(item.Enclosures()))
	}
}

func TestAnElementOrAnAttributeWithAPrefixThatIsNotDeclaredIsRefused(t *testing.T) {
	for _, xml := range []string{
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><x:entry><x:title>E1</x:title></x:entry></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry x:kind="a"><title>E1</title></entry></feed>`, atomNs),
		// Declared on an element that closed already.
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry xmlns:x="urn:x"/><x:entry/></feed>`, atomNs),
		// A closing tag repeats the name of its opening tag as it is written.
		fmt.Sprintf(`<feed xmlns="%s" xmlns:a="urn:x" xmlns:b="urn:x"><title>T</title><a:entry><a:title>E1</b:title></a:entry></feed>`, atomNs),
		// Declared with an empty namespace name: PHP's parser refuses that too.
		fmt.Sprintf(`<feed xmlns="%s" xmlns:p="%s"><p:entry xmlns:p=""><p:title>E1</p:title></p:entry></feed>`, atomNs, atomNs),
	} {
		_ = invalidXML(t, xml)
	}
	for _, xml := range []string{
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><x:entry/></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s" x:kind="a"><title>T</title></feed>`, atomNs),
	} {
		if err := invalidXML(t, xml); !strings.Contains(err.Error(), undeclaredPrefix) {
			t.Errorf("%s: got %v", xml, err)
		}
	}
	err := invalidXML(t, fmt.Sprintf(`<feed xmlns="%s" xmlns:p="%s" xmlns:q=""><q:x/></feed>`, atomNs, atomNs))
	if !strings.Contains(err.Error(), emptyNamespace) {
		t.Errorf("got %v", err)
	}
	// The declarations of an element are in scope over its whole start tag: one that comes after
	// an attribute binds the prefix of that attribute. The `xml` prefix needs no declaration.
	feed := parseFeed(t, fmt.Sprintf(
		`<feed xmlns="%s" a:kind="x" xmlns:a="urn:x" xml:lang="nl"><title>T</title></feed>`, atomNs))
	if feed.Title() != "T" || feed.Language() != "nl" {
		t.Errorf("title %q, language %q", feed.Title(), feed.Language())
	}
}

func TestADeclarationThatXMLForbidsIsRefused(t *testing.T) {
	for _, declaration := range []string{
		`xmlns:xml="urn:x"`,
		`xmlns:xmlns="urn:x"`,
		fmt.Sprintf(`xmlns:a="%s"`, xmlNs),
		`xmlns:a="http://www.w3.org/2000/xmlns/"`,
		fmt.Sprintf(`xmlns="%s"`, xmlNs),
	} {
		xml := fmt.Sprintf(`<feed xmlns="%s" %s><title>T</title></feed>`, atomNs, declaration)
		if err := invalidXML(t, xml); !strings.Contains(err.Error(), reservedPrefix) {
			t.Errorf("%s: got %v", declaration, err)
		}
	}
	// Binding the `xml` prefix to its own namespace says nothing new.
	feed := parseFeed(t, fmt.Sprintf(
		`<feed xmlns="%s" xmlns:xml="http://www.w3.org/XML/1998/namespac&#101;" xml:lang="nl"><title>T</title></feed>`, atomNs))
	if feed.Language() != "nl" {
		t.Errorf("language %q", feed.Language())
	}
}

func TestAtMost256NamespaceDeclarationsAreInScope(t *testing.T) {
	declared := func(from, count int) string {
		var b strings.Builder
		for i := from; i < from+count; i++ {
			fmt.Fprintf(&b, ` xmlns:p%d="urn:x:%d"`, i, i)
		}
		return b.String()
	}
	verdict := func(xml string) string {
		switch _, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits())); {
		case err == nil:
			return "read"
		case errors.Is(err, feedparser.ErrLimitExceeded):
			return "limit exceeded"
		default:
			return fmt.Sprintf("another error: %v", err)
		}
	}
	// The declarations of an element are among its attributes, 256 at most here. The root holds
	// that many with its default namespace.
	root := fmt.Sprintf(`<feed xmlns="%s"%s><title>T</title>`, atomNs, declared(1, 255))
	if got := verdict(root + `</feed>`); got != "read" {
		t.Errorf("256 on the root: %s", got)
	}
	if got := verdict(fmt.Sprintf(`<feed xmlns="%s"%s><title>T</title></feed>`, atomNs, declared(1, 256))); got != "limit exceeded" {
		t.Errorf("257 attributes on the root: %s", got)
	}
	// One more inside is one too many.
	if got := verdict(root + `<entry xmlns:p0="urn:x"/></feed>`); got != "limit exceeded" {
		t.Errorf("257 in scope: %s", got)
	}
	// Nesting counts the same way: 201 on the root with its default namespace and 55 on the
	// element inside are the most.
	wide := fmt.Sprintf(`<feed xmlns="%s"%s><title>T</title>`, atomNs, declared(1, 200))
	if got := verdict(fmt.Sprintf(`%s<entry%s><x/></entry></feed>`, wide, declared(201, 55))); got != "read" {
		t.Errorf("256 nested: %s", got)
	}
	if got := verdict(fmt.Sprintf(`%s<entry%s><x/></entry></feed>`, wide, declared(201, 56))); got != "limit exceeded" {
		t.Errorf("257 nested: %s", got)
	}
	// An element that closes at once may add one when 255 are in scope.
	if got := verdict(fmt.Sprintf(`%s<entry%s><x xmlns:p300="urn:x"/></entry></feed>`, wide, declared(201, 54))); got != "read" {
		t.Errorf("255 nested and one more on an empty element: %s", got)
	}
	if got := verdict(fmt.Sprintf(`%s<entry%s><x xmlns:p300="urn:x"/></entry></feed>`, wide, declared(201, 55))); got != "limit exceeded" {
		t.Errorf("256 nested and one more on an empty element: %s", got)
	}
	// Declarations of an element that closed are out of the way.
	if got := verdict(fmt.Sprintf(`%s<entry%s/><entry%s/></feed>`, wide, declared(201, 55), declared(201, 55))); got != "read" {
		t.Errorf("two siblings: %s", got)
	}
}

// The time to read grows with the number of elements when each looks its namespace up through the
// most declarations that may be in scope: four times the elements take less than sixteen times as
// long.
func TestReadingTimeGrowsThroughTheDeclarationsInScope(t *testing.T) {
	var head strings.Builder
	fmt.Fprintf(&head, `<feed xmlns="%s"`, atomNs)
	for i := 1; i <= 255; i++ {
		fmt.Fprintf(&head, ` xmlns:p%d="urn:x:%d"`, i, i)
	}
	head.WriteString(`><title>T</title>`)
	read := func(elements int) time.Duration {
		xml := head.String() + strings.Repeat("<p1:x/>", elements) + `</feed>`
		return bestRead(func() time.Duration {
			start := time.Now()
			if _, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits())); err != nil {
				t.Fatal(err)
			}
			return time.Since(start)
		})
	}
	read(2_000)
	small, large := read(20_000), read(80_000)
	t.Logf("20,000 elements in %v, 80,000 in %v", small, large)
	if float64(large) >= 16*float64(small) {
		t.Fatalf("four times the elements took %v against %v", large, small)
	}
}

// A comment, an instruction or a CDATA section that never ends: 500,000 openings are each refused
// in under ten seconds.
func TestReadingTimeWhenAConstructNeverEnds(t *testing.T) {
	for _, opening := range []string{"<!--", "<?p ", "<![CDATA["} {
		xml := `<feed xmlns="` + atomNs + `"><title>` + strings.Repeat(opening, 500_000)
		bestRead(func() time.Duration {
			start := time.Now()
			if _, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits())); err == nil {
				t.Fatalf("%q never ends: the feed is read", opening)
			}
			refused := time.Since(start)
			if refused >= 10*time.Second {
				t.Fatalf("%q: 500,000 openings took %v, the limit is 10s", opening, refused)
			}
			return refused
		})
	}
}

// Elements with 128 attributes each, half of them with a prefix: four times the elements take less
// than sixteen times as long.
func TestReadingTimeGrowsWithTheAttributesOfTheElements(t *testing.T) {
	var attributes strings.Builder
	for i := range 128 {
		if i%2 == 0 {
			fmt.Fprintf(&attributes, ` a%d="v%d"`, i, i)
		} else {
			fmt.Fprintf(&attributes, ` p:b%d="v%d"`, i, i)
		}
	}
	element := `<e` + attributes.String() + `/>`
	read := func(elements int) time.Duration {
		xml := fmt.Sprintf(`<feed xmlns="%s" xmlns:p="urn:x"><title>T</title>%s</feed>`,
			atomNs, strings.Repeat(element, elements))
		return bestRead(func() time.Duration {
			start := time.Now()
			if _, err := feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits())); err != nil {
				t.Fatal(err)
			}
			return time.Since(start)
		})
	}
	read(100)
	small, large := read(500), read(2_000)
	t.Logf("500 elements in %v, 2,000 in %v", small, large)
	if float64(large) >= 16*float64(small) {
		t.Fatalf("four times the elements took %v against %v", large, small)
	}
}

// Feeds with elements or attributes in namespaces of 60 KB, as long as a start tag may be: one
// namespace with 200,000 elements, nine namespaces among the attributes, and nine among the
// children. The name of a namespace counts towards the decoded-bytes budget with each element and
// attribute in it, so each feed is read or refused in under two seconds.
func TestReadingTimeWithNamespacesOfLongNames(t *testing.T) {
	var attributes strings.Builder
	for k := range 256 {
		fmt.Fprintf(&attributes, ` p%d:a%d=""`, k%9, k)
	}
	one := fmt.Sprintf(`<feed xmlns="%s" xmlns:p="%s"><title>T</title>%s</feed>`,
		atomNs, namespaceName(60*1024), strings.Repeat("<p:x/>", 200_000))
	for name, xml := range map[string]string{
		"one name":   one,
		"attributes": nineLevels(60*1024) + strings.Repeat(`<e`+attributes.String()+`/>`, 3_000) + nineLevelsClose,
		"children":   nineLevels(60*1024) + strings.Repeat("<p0:x/><p1:x/><p2:x/><p3:x/><p4:x/><p5:x/><p6:x/><p7:x/><p8:x/>", 20_000) + nineLevelsClose,
	} {
		bestRead(func() time.Duration {
			start := time.Now()
			_, _ = feedparser.Parse([]byte(xml), feedparser.WithLimits(feedparser.DefaultLimits()))
			elapsed := time.Since(start)
			if elapsed >= 2*time.Second {
				t.Fatalf("%s: the feed took %v, the limit is 2s", name, elapsed)
			}
			return elapsed
		})
	}
}

func TestMalformedColonNamesAreRefused(t *testing.T) {
	for _, raw := range []string{
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><:entry><title>E1</title></:entry></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry:><title>E1</title></entry:></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s" xmlns:p="%s"><title>T</title><p:a:entry><title>E1</title></p:a:entry></feed>`, atomNs, atomNs),
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry :a="1"><title>E1</title></entry></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s"><title>T</title><entry a:="1"><title>E1</title></entry></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s" xmlns:p="urn:u"><title>T</title><entry p:a:b="1"><title>E1</title></entry></feed>`, atomNs),
		fmt.Sprintf(`<feed xmlns="%s" xmlns:="urn:u"><title>T</title></feed>`, atomNs),
	} {
		_, err := feedparser.Parse([]byte(raw))
		if err == nil {
			t.Errorf("expected ErrInvalidXML for %s, got nil", raw)
			continue
		}
		if !errors.Is(err, feedparser.ErrInvalidXML) {
			t.Errorf("expected ErrInvalidXML for %s, got %v", raw, err)
		}
	}
	// Duplicate namespaced attributes across two prefixes remain refused with ErrInvalidXML.
	dup := fmt.Sprintf(
		`<feed xmlns="%s"><title>T</title><entry xmlns:p="urn:u" xmlns:q="urn:u" p:a="1" q:a="2"><title>E1</title></entry></feed>`,
		atomNs,
	)
	if _, err := feedparser.Parse([]byte(dup)); !errors.Is(err, feedparser.ErrInvalidXML) {
		t.Errorf("expected ErrInvalidXML for duplicate namespaced attributes, got %v", err)
	}
}
