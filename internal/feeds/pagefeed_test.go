package feeds

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSite answers from a map of addresses (no network); anything else is
// a 404. It records what was asked.
type fakeSite struct {
	pages map[string]string
	mu    sync.Mutex
	asked []string
}

func (s *fakeSite) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	s.asked = append(s.asked, r.URL.String())
	s.mu.Unlock()
	body, ok := s.pages[r.URL.String()]
	if !ok {
		return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	}
	ctype := "text/html; charset=utf-8"
	switch {
	case strings.HasSuffix(r.URL.Path, ".xml"):
		ctype = "application/xml"
	case strings.HasSuffix(r.URL.Path, ".txt"):
		ctype = "text/plain"
	}
	return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {ctype}},
		Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func (s *fakeSite) wasAsked(u string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.asked, u)
}

func siteFetcher(s *fakeSite) *Fetcher { return &Fetcher{client: &http.Client{Transport: s}} }

func TestGeneratedURL(t *testing.T) {
	g := GeneratedURL("https://example.com/blog/#top")
	if g != "https://example.com/blog/"+generatedMark || !IsGenerated(g) {
		t.Fatalf("got %q", g)
	}
	if IsGenerated("https://example.com/feed.xml") {
		t.Fatal("a plain feed is not generated")
	}
}

func TestScopeOf(t *testing.T) {
	for in, want := range map[string]string{
		"https://a.example":                   "/",
		"https://a.example/":                  "/",
		"https://a.example/blog":              "/blog/",
		"https://a.example/blog/":             "/blog/",
		"https://a.example/news/index.html":   "/news/",
		"https://a.example/it/notizie?page=2": "/it/notizie/",
	} {
		u, _ := url.Parse(in)
		if got := scopeOf(u); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
}

// A listing page with its articles in JSON-LD: they become the items,
// newest first, and the page's own entry is left out.
func TestGenerateFromJSONLD(t *testing.T) {
	page := `<html><head><title>Notizie – Comune di Esempio</title>
<meta property="og:site_name" content="Comune di Esempio">
<script type="application/ld+json">{"@context":"https://schema.org","@graph":[
 {"@type":"CollectionPage","@id":"https://comune.example/notizie/","url":"https://comune.example/notizie/"},
 {"@type":"ItemList","itemListElement":[
  {"@type":"ListItem","position":1,"item":{"@type":"NewsArticle","headline":"Chiusura strada &amp; lavori","url":"/notizie/strada","datePublished":"2026-12-01T09:00:00+01:00","image":{"@type":"ImageObject","url":"/img/strada.jpg"},"author":{"@type":"Person","name":"Ufficio stampa"},"description":"Dal 3 dicembre."}},
  {"@type":"ListItem","position":2,"item":{"@type":"NewsArticle","headline":"Mercatini di Natale","url":"https://www.comune.example/notizie/mercatini","datePublished":"2026-12-04"}},
  {"@type":"ListItem","position":3,"url":"https://comune.example/notizie/bando","name":"Bando contributi"},
  {"@type":"ListItem","position":4,"url":"https://altro.example/x","name":"Altro sito"}
 ]}]}</script></head><body><p>…</p></body></html>`
	site := &fakeSite{pages: map[string]string{"https://comune.example/notizie/": page}}
	feed, found, err := siteFetcher(site).generate(context.Background(), "https://comune.example/notizie/", nil, 0, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if found != 3 {
		t.Fatalf("found %d, want 3", found)
	}
	if feed.Title != "Notizie – Comune di Esempio" || feed.Link != "https://comune.example/notizie/" {
		t.Errorf("feed: %q %q", feed.Title, feed.Link)
	}
	var titles []string
	for _, it := range feed.Items {
		titles = append(titles, it.Title)
	}
	if want := []string{"Mercatini di Natale", "Chiusura strada & lavori", "Bando contributi"}; !slices.Equal(titles, want) {
		t.Fatalf("titles %q, want %q", titles, want)
	}
	first := feed.Items[1]
	if first.Link != "https://comune.example/notizie/strada" || first.GUID != first.Link || first.Image == nil ||
		first.Image.URL != "https://comune.example/img/strada.jpg" || first.Authors[0].Name != "Ufficio stampa" ||
		first.Description != "Dal 3 dicembre." || first.PublishedParsed == nil {
		t.Errorf("item: %+v", first)
	}
	if site.wasAsked("https://comune.example/robots.txt") {
		t.Error("enough articles on the page: the sitemap is not needed")
	}
}

// A page with no structured data: the articles come from the sitemap,
// within the page's section, and their pages give the titles. Known
// articles are not downloaded again; an old one arrives read.
func TestGenerateFromSitemap(t *testing.T) {
	article := func(title, date string) string {
		return `<html><head><meta property="og:title" content="` + title + `">
<meta property="article:published_time" content="` + date + `">
<meta property="og:image" content="/i.jpg"><meta name="description" content="Testo."></head></html>`
	}
	site := &fakeSite{pages: map[string]string{
		"https://shop.example/blog/":      `<html><head><title>Il blog</title></head><body><a href="/blog/a">A</a></body></html>`,
		"https://shop.example/robots.txt": "User-agent: *\nDisallow: /cart\nSitemap: https://shop.example/sitemap_index.xml\n",
		"https://shop.example/sitemap_index.xml": `<?xml version="1.0"?><sitemapindex xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
<sitemap><loc>https://shop.example/product-sitemap.xml</loc></sitemap>
<sitemap><loc>https://shop.example/post-sitemap.xml</loc><lastmod>2026-12-05</lastmod></sitemap></sitemapindex>`,
		"https://shop.example/post-sitemap.xml": `<?xml version="1.0"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:image="http://www.google.com/schemas/sitemap-image/1.1">
<url><loc>https://shop.example/blog/</loc><lastmod>2026-12-05</lastmod></url>
<url><loc>https://shop.example/blog/a</loc><lastmod>2026-12-05T10:00:00+00:00</lastmod></url>
<url><loc>https://shop.example/blog/b</loc><lastmod>2026-12-04</lastmod><image:image><image:loc>https://shop.example/b.jpg</image:loc></image:image></url>
<url><loc>https://shop.example/blog/vecchio</loc><lastmod>2026-12-03</lastmod></url>
<url><loc>https://shop.example/blog/fisso</loc></url>
<url><loc>https://shop.example/chi-siamo</loc><lastmod>2026-12-06</lastmod></url></urlset>`,
		"https://shop.example/blog/a":       article("Articolo A", "2026-12-05T10:00:00Z"),
		"https://shop.example/blog/b":       article("Articolo B", "2026-12-04T08:00:00Z"),
		"https://shop.example/blog/vecchio": article("Riscritto", "2020-01-10T08:00:00Z"),
	}}
	known := func(link string) bool { return link == "https://shop.example/blog/a" }
	since := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	feed, found, err := siteFetcher(site).generate(context.Background(), "https://shop.example/blog/", known, genMaxItems, since)
	if err != nil {
		t.Fatal(err)
	}
	if found != 3 {
		t.Fatalf("found %d, want 3 (a, b, vecchio)", found)
	}
	if site.wasAsked("https://shop.example/product-sitemap.xml") {
		t.Error("the product sitemap is not read")
	}
	if site.wasAsked("https://shop.example/blog/a") {
		t.Error("a known article is downloaded again")
	}
	if len(feed.Items) != 2 {
		t.Fatalf("%d items", len(feed.Items))
	}
	b, old := feed.Items[0], feed.Items[1]
	if b.Title != "Articolo B" || b.Image.URL != "https://shop.example/b.jpg" || b.Description != "Testo." || b.Custom[customOld] != "" {
		t.Errorf("b: %+v", b)
	}
	if old.Title != "Riscritto" || old.PublishedParsed.Year() != 2020 || old.Custom[customOld] == "" {
		t.Errorf("old: %+v", old)
	}

	// Discovery only counts: no article page is downloaded.
	site.asked = nil
	if _, found, _ := siteFetcher(site).generate(context.Background(), "https://shop.example/blog/", nil, 0, time.Time{}); found != 3 {
		t.Errorf("discovery found %d", found)
	}
	if site.wasAsked("https://shop.example/blog/b") {
		t.Error("discovery downloads articles")
	}
}

func TestFeedGuesses(t *testing.T) {
	body := []byte(`<html><body><a href="/it/blog/comments/feed">c</a><a href="https://feeds.feedburner.example/Blog/rss">r</a>
<a href="/rss/">rss</a><a href="/blog/post">post</a></body></html>`)
	u, _ := url.Parse("https://site.example/it/blog")
	got := feedGuesses(body, u)
	want := []string{"https://feeds.feedburner.example/Blog/rss", "https://site.example/rss/",
		"https://site.example/it/blog/feed", "https://site.example/it/blog/rss"}
	if len(got) > maxGuesses || !slices.Equal(got[:4], want) || !slices.Contains(got, "https://site.example/?feed=rss2") {
		t.Fatalf("got %q", got)
	}
}
