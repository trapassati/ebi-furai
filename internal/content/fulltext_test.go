package content

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// pageClient answers every request with the page. The tests use a made-up host
// name: the address checks refuse loopback literals.
func pageClient(t *testing.T, page string) *http.Client {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(page))
	}))
	t.Cleanup(srv.Close)
	addr := srv.Listener.Addr().String()
	return &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}}
}

// FetchPage reads the title, author, picture and text of a page.
func TestFetchPage(t *testing.T) {
	body := `<!doctype html><html><head><title>A long walk | The Site</title>
<meta property="og:title" content="A long walk">
<meta property="og:image" content="/pics/walk.jpg">
<meta name="author" content="Ada Rossi">
<meta property="og:site_name" content="The Site"></head>
<body><nav>Home · About</nav><article><h1>A long walk</h1>` +
		strings.Repeat(`<p>We walked along the river for hours, talking about everything and nothing, until the light went down behind the hills.</p>`, 6) +
		`</article><footer>© The Site</footer></body></html>`
	client := pageClient(t, body)
	p, err := FetchPage(context.Background(), client, "http://example.test/walk")
	if err != nil {
		t.Fatal(err)
	}
	if p.Title != "A long walk" || p.Byline != "Ada Rossi" || p.SiteName != "The Site" {
		t.Fatalf("title %q, byline %q, site %q", p.Title, p.Byline, p.SiteName)
	}
	if p.Image != "http://example.test/pics/walk.jpg" {
		t.Fatalf("image %q", p.Image)
	}
	if !strings.Contains(p.HTML, "walked along the river") || strings.Contains(p.HTML, "Home · About") {
		t.Fatalf("html %q", p.HTML)
	}
	full, err := FetchFullText(context.Background(), client, "http://example.test/walk")
	if err != nil || full != p.HTML {
		t.Fatalf("full text: %v", err)
	}
}

// A short article whose footer looks more like an article than its text: the
// text declared in the structured data says which block is the right one.
func TestFetchFullTextDeclared(t *testing.T) {
	const first = "Thieves targeted the village cemetery, where two statues kept inside private chapels were stolen in the last few days."
	const last = "The loss was discovered in the past hours and reported to the local police station, whose officers are now investigating."
	page := func(shown string) string {
		return `<!doctype html><html><head><title>Two statues stolen</title>
<script type="application/ld+json">[{"@type":"NewsArticle","articleBody":"` + first + ` ` + last + ` It&#39;s the second theft. [related id=\"7\" link=\"http://example.test/7\"]"}]</script></head>
<body><textarea>` + first + ` ` + last + ` It's the second theft.</textarea>
<div class="sidebar"><div class="comment">` + shown + `</div></div>
<div class="content"><p>The Site, 42 Trento Road, Vigevano, telephone, office, newsroom, advertising, subscriptions</p>
<p>All rights reserved, no reproduction allowed, without permission, of any part, of this site</p></div></body></html>`
	}
	shown := `<p>` + first + `</p><p><strong>` + last + `</strong> It’s the second theft.</p>`
	full, err := FetchFullText(context.Background(), pageClient(t, page(shown)), "http://example.test/statues")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(full, "Thieves targeted") || !strings.Contains(full, "<strong>") || strings.Contains(full, "rights reserved") {
		t.Fatalf("html %q", full)
	}
	// Declared but not shown by the page (paywall): not used.
	if full, err := FetchFullText(context.Background(), pageClient(t, page(`<p>Subscribe to read.</p>`)), "http://example.test/statues"); err == nil {
		t.Fatalf("hidden text used: %q", full)
	}
}

// A site that declares the summary of the article as its text: the summary,
// shown under the title, must not replace the article.
func TestFetchFullTextSummaryDeclared(t *testing.T) {
	const summary = "The company asks the High Court to cancel the rights on the design of its rival, while its own car stays out of the European market."
	page := `<!doctype html><html><head><title>The design case</title><meta name="description" content="` + summary + `">
<script type="application/ld+json">{"@type":"NewsArticle","description":"` + summary + `","articleBody":"` + summary + `"}</script></head>
<body><main><div><h1>The design case</h1><p>` + summary + `</p></div><section>` +
		strings.Repeat(`<p>The judges will hear both sides, and the ruling, whatever it says, will not apply on the other side of the Channel.</p>`, 8) +
		`</section></main></body></html>`
	full, err := FetchFullText(context.Background(), pageClient(t, page), "http://example.test/design")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(full, "The judges will hear both sides") {
		t.Fatalf("html %q", full)
	}
}

// The page is converted to UTF-8 once, from the charset it declares: nothing
// guesses it again. Soft hyphens go away and accents are composed, so the
// search and the filters find the words.
func TestFetchPageEncoding(t *testing.T) {
	filler := strings.Repeat("<p>We walked along the river for hours, talking about everything and nothing, until the light went down behind the hills.</p>", 6)
	for name, c := range map[string]struct{ text, want string }{
		"one accent":       {"The caf\u00e9 was closed.", "The caf\u00e9 was closed."},
		"curly quotes":     {"She said \u201cno\u201d, then left \u2014 at once.", "\u201cno\u201d, then left \u2014 at once."},
		"soft hyphens":     {"An extra\u00adordinary place.", "An extraordinary place."},
		"combining accent": {"The cafe\u0301 was closed.", "The caf\u00e9 was closed."},
		"japanese":         {"\u30a8\u30d3\u30d5\u30e9\u30a4\u3092\u98df\u3079\u307e\u3057\u305f\u3002", "\u30a8\u30d3\u30d5\u30e9\u30a4\u3092\u98df\u3079\u307e\u3057\u305f\u3002"},
	} {
		page := "<!doctype html><html><head><title>A long walk</title></head><body><article><p>" + c.text + "</p>" + filler + "</article></body></html>"
		p, err := FetchPage(context.Background(), pageClient(t, page), "http://example.test/walk")
		if err != nil {
			t.Fatal(name, err)
		}
		if !strings.Contains(PlainText(p.HTML), c.want) {
			t.Errorf("%s: %q not in %q", name, c.want, PlainText(p.HTML)[:120])
		}
	}
}
