package feeds

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	"golang.org/x/net/html"

	"github.com/trapassati/ebi-furai/internal/content"
	"github.com/trapassati/ebi-furai/internal/netsafe"
)

type Candidate struct {
	URL   string `json:"url"`
	Title string `json:"title"`
	// Generated: the site has no feed, Ebi Furai builds one from its pages.
	Generated bool `json:"generated,omitempty"`
}

var (
	ErrNoFeed       = errors.New("no feed found at this address")
	ErrAuthRequired = errors.New("this feed needs a username and password")
	ErrAuthRejected = errors.New("username or password not accepted")
)

// Credentials for a feed behind HTTP Basic authentication.
type Credentials struct{ User, Pass string }

// NormalizeURL adds https:// when the scheme is missing.
func NormalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw != "" && !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	return raw
}

// Discover returns the feed(s) available at raw: the URL itself when it is
// a feed, otherwise the feeds advertised by the page, linked from it or
// found at common paths. A site with none gets a feed built from its pages
// (pagefeed.go), when they list any article.
func (f *Fetcher) Discover(ctx context.Context, raw string, cred *Credentials) ([]Candidate, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	raw = NormalizeURL(raw)
	if _, err := netsafe.ValidateURL(raw); err != nil {
		return nil, err
	}
	if cred == nil {
		// A channel, handle, playlist or video: the feed YouTube publishes
		// for it (its pages do not show it, and from the EU they are a
		// cookie banner).
		yt, err := f.youTubeFeed(ctx, raw)
		if err != nil {
			return nil, err
		}
		if yt != "" {
			raw = yt
		}
	}
	body, final, ctype, err := f.get(ctx, raw, cred)
	if he, ok := errors.AsType[*httpError](err); ok && he.status == http.StatusUnauthorized {
		if cred != nil {
			return nil, ErrAuthRejected
		}
		return nil, ErrAuthRequired
	}
	if err != nil {
		return nil, err
	}
	if feed, err := gofeed.NewParser().Parse(bytes.NewReader(body)); err == nil {
		return []Candidate{{URL: final.String(), Title: strings.TrimSpace(feed.Title)}}, nil
	}
	if !strings.Contains(ctype, "html") && ctype != "" {
		return nil, ErrNoFeed
	}

	cands := linkedFeeds(body, final)
	if len(cands) > 0 {
		return cands, nil
	}

	if c, ok := f.guessFeed(ctx, feedGuesses(body, final), cred); ok {
		return []Candidate{c}, nil
	}
	if cred == nil {
		gctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if g, found, err := f.generateFrom(gctx, final, body, nil, 0, time.Time{}); err == nil && found > 0 {
			title := strings.TrimSpace(g.Title)
			if title == "" {
				title = final.Host
			}
			return []Candidate{{URL: GeneratedURL(final.String()), Title: title, Generated: true}}, nil
		}
	}
	return nil, ErrNoFeed
}

// maxGuesses caps the addresses tried when a page advertises no feed.
const maxGuesses = 16

// feedGuesses lists the addresses where the feed of a page may be: the
// feed-like links in its body first, then the usual paths of the page's
// section and of the site (WordPress, Blogger, Ghost, Hugo, Jekyll…).
func feedGuesses(body []byte, final *url.URL) []string {
	seen := map[string]bool{}
	var out []string
	add := func(u string) {
		if !seen[u] && content.IsHTTPURL(u) && len(out) < maxGuesses {
			seen[u] = true
			out = append(out, u)
		}
	}
	for _, u := range anchorFeeds(body, final) {
		add(u)
	}
	origin := final.Scheme + "://" + final.Host
	if dir := scopeOf(final); dir != "/" {
		for _, p := range []string{"feed", "rss", "feed.xml", "rss.xml", "atom.xml", "index.xml"} {
			add(origin + dir + p)
		}
	}
	for _, p := range []string{"/feed", "/rss", "/feed.xml", "/rss.xml", "/atom.xml", "/index.xml", "/feed.json", "/?feed=rss2", "/feeds/posts/default", "/index.rss"} {
		add(origin + p)
	}
	return out
}

// feedHref: an address that looks like a feed. Comment feeds are left out.
var feedHref = regexp.MustCompile(`(?i)(/feed/?|/rss/?|\.rss|/atom\.xml|/rss\.xml|/feed\.xml|/index\.xml|/feed\.json|[?&]feed=(rss2?|atom)|/feeds/posts/default)$`)

// anchorFeeds returns the feed-like links in the body of a page (an RSS
// icon in the footer, say), up to 4.
func anchorFeeds(body []byte, base *url.URL) []string {
	z := html.NewTokenizer(bytes.NewReader(body))
	var out []string
	for len(out) < 4 {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		if tt != html.StartTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		if string(name) != "a" || !hasAttr {
			continue
		}
		for {
			k, v, more := z.TagAttr()
			if string(k) == "href" {
				u := content.ResolveURL(base, string(v))
				if content.IsHTTPURL(u) && feedHref.MatchString(u) && !strings.Contains(strings.ToLower(u), "comments/feed") && !slices.Contains(out, u) {
					out = append(out, u)
				}
			}
			if !more {
				break
			}
		}
	}
	return out
}

// guessFeed tries the addresses, a few at a time, and returns the first
// one in the list that is a feed.
func (f *Fetcher) guessFeed(ctx context.Context, guesses []string, cred *Credentials) (Candidate, bool) {
	found := make([]*Candidate, len(guesses))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i, u := range guesses {
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			b, fu, _, err := f.get(ctx, u, cred)
			if err != nil {
				return
			}
			if feed, err := gofeed.NewParser().Parse(bytes.NewReader(b)); err == nil {
				found[i] = &Candidate{URL: fu.String(), Title: strings.TrimSpace(feed.Title)}
			}
		}()
	}
	wg.Wait()
	for _, c := range found {
		if c != nil {
			return *c, true
		}
	}
	return Candidate{}, false
}

func (f *Fetcher) get(ctx context.Context, raw string, cred *Credentials) ([]byte, *url.URL, string, error) {
	headers := map[string]string{
		// Browser-like Accept: some CDNs challenge unusual values on HTML pages.
		"Accept": "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8",
	}
	if cred != nil {
		headers["Authorization"] = BasicAuth(cred.User, cred.Pass)
	}
	resp, err := netsafe.Get(ctx, f.client, raw, headers)
	if err != nil {
		return nil, nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, nil, "", &httpError{status: resp.StatusCode}
	}
	body, err := netsafe.ReadLimited(resp.Body, maxFeedSize)
	if err != nil {
		return nil, nil, "", err
	}
	return body, resp.Request.URL, strings.ToLower(resp.Header.Get("Content-Type")), nil
}

var feedTypes = map[string]bool{
	"application/rss+xml":   true,
	"application/atom+xml":  true,
	"application/feed+json": true,
	"application/json":      true,
	"application/rdf+xml":   true,
	"text/xml":              true,
	"application/xml":       true,
}

// linkedFeeds extracts <link rel="alternate" type="..."> feeds from HTML.
func linkedFeeds(body []byte, base *url.URL) []Candidate {
	z := html.NewTokenizer(bytes.NewReader(body))
	seen := map[string]bool{}
	var out []Candidate
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			return out
		}
		if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
			continue
		}
		name, hasAttr := z.TagName()
		if string(name) == "body" {
			return out
		}
		if string(name) != "link" || !hasAttr {
			continue
		}
		attrs := map[string]string{}
		for {
			k, v, more := z.TagAttr()
			attrs[strings.ToLower(string(k))] = string(v)
			if !more {
				break
			}
		}
		rel := strings.ToLower(attrs["rel"])
		typ := strings.ToLower(strings.TrimSpace(attrs["type"]))
		if !strings.Contains(rel, "alternate") || !feedTypes[typ] || attrs["href"] == "" {
			continue
		}
		u := content.ResolveURL(base, attrs["href"])
		if !content.IsHTTPURL(u) || seen[u] {
			continue
		}
		seen[u] = true
		title := strings.TrimSpace(attrs["title"])
		if title == "" {
			title = u
		}
		out = append(out, Candidate{URL: u, Title: title})
		if len(out) >= 10 {
			return out
		}
	}
}
