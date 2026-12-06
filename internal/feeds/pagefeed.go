package feeds

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"
	xhtml "golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"github.com/trapassati/ebi-furai/internal/content"
	"github.com/trapassati/ebi-furai/internal/netsafe"
)

// A site with no feed can still be followed: its articles are taken from
// what it publishes for search engines, the structured data of the page
// (JSON-LD) and its sitemap. Such a feed keeps the page's address with
// generatedMark added: a fragment is never sent to the site, so the
// address works as it is everywhere else (OPML, the Google Reader API).
const generatedMark = "#ebi-furai-generated"

const (
	genMaxItems    = 15 // newest articles kept from a page or a sitemap
	genMinItems    = 3  // fewer from the page: the sitemap is read too
	genMaxSitemaps = 4  // sitemap files read per poll
	genWorkers     = 4  // article pages downloaded at once for their title
	genPageTimeout = 10 * time.Second
	// genOldAfter: after the first poll, a new article of a generated feed
	// older than this arrives read.
	genOldAfter = 30 * 24 * time.Hour
)

// customOld marks an old article of a generated feed: it arrives read.
const customOld = "ebi-furai-old"

// ErrNoArticles: a generated feed whose page no longer lists any article.
var ErrNoArticles = errors.New("no articles found on the page")

// IsGenerated tells whether a feed address is one Ebi Furai builds itself.
func IsGenerated(raw string) bool { return strings.HasSuffix(raw, generatedMark) }

// GeneratedURL is the address of the feed built from page.
func GeneratedURL(page string) string {
	u, err := url.Parse(page)
	if err != nil {
		return page
	}
	u.Fragment = ""
	return u.String() + generatedMark
}

type genItem struct {
	link, title, summary, image, author string
	date                                time.Time
	// lastmod: the date is when a sitemap says the page last changed,
	// not when the article came out.
	lastmod bool
}

// generate builds the feed of a page. known tells the articles already
// stored: they are left out, and only the new ones are downloaded to learn
// a missing title, at most pages of them (0: none, for discovery). New
// articles published before since arrive read: an old page that a sitemap
// marks as changed is not news. found counts the articles seen,
// new or not, with or without a title.
func (f *Fetcher) generate(ctx context.Context, page string, known func(link string) bool, pages int, since time.Time) (*gofeed.Feed, int, error) {
	body, final, ctype, err := f.get(ctx, page, nil)
	if err != nil {
		return nil, 0, err
	}
	if ctype != "" && !strings.Contains(ctype, "html") {
		return nil, 0, ErrNoFeed
	}
	return f.generateFrom(ctx, final, body, known, pages, since)
}

func (f *Fetcher) generateFrom(ctx context.Context, final *url.URL, body []byte, known func(string) bool, pages int, since time.Time) (*gofeed.Feed, int, error) {
	page := final.String()
	meta := readPage(body, final)
	keep := func(list []genItem, scoped bool) []genItem {
		scope := scopeOf(final)
		var out []genItem
		for _, it := range list {
			u, err := url.Parse(it.link)
			if err != nil || !content.IsHTTPURL(it.link) || !sameSite(u, final) {
				continue
			}
			u.Fragment = ""
			it.link = u.String()
			if it.link == page || strings.TrimSuffix(it.link, "/") == strings.TrimSuffix(page, "/") {
				continue
			}
			if scoped && !strings.HasPrefix(u.EscapedPath(), scope) {
				continue
			}
			out = append(out, it)
		}
		return out
	}
	items := keep(meta.articles, false)
	if len(items) < genMinItems {
		items = append(items, keep(f.sitemapItems(ctx, final), true)...)
	}
	items = newest(dedupItems(items), genMaxItems)
	found := len(items)

	var fresh []genItem
	for _, it := range items {
		if known == nil || !known(it.link) {
			fresh = append(fresh, it)
		}
	}
	f.completeItems(ctx, fresh, pages)

	feed := &gofeed.Feed{Title: meta.title, Link: page}
	if feed.Title == "" {
		feed.Title = meta.siteName
	}
	for _, it := range fresh {
		if it.title == "" {
			continue // its page could not be read now: next time
		}
		item := &gofeed.Item{
			Title:       it.title,
			Link:        it.link,
			GUID:        it.link,
			Description: html.EscapeString(it.summary),
		}
		if !since.IsZero() && !it.date.IsZero() && it.date.Before(since) {
			// Stored as read, so its page is not downloaded again.
			item.Custom = map[string]string{customOld: "1"}
		}
		if !it.date.IsZero() {
			d := it.date
			item.PublishedParsed = &d
		}
		if it.image != "" {
			item.Image = &gofeed.Image{URL: it.image}
		}
		if it.author != "" {
			item.Authors = []*gofeed.Person{{Name: it.author}}
		}
		feed.Items = append(feed.Items, item)
	}
	return feed, found, nil
}

// completeItems downloads the pages of the articles with no title (from a
// sitemap, mostly), at most limit of them, and fills what they tell.
func (f *Fetcher) completeItems(ctx context.Context, items []genItem, limit int) {
	sem := make(chan struct{}, genWorkers)
	var wg sync.WaitGroup
	for i := range items {
		if items[i].title != "" {
			continue
		}
		if limit <= 0 {
			break
		}
		limit--
		sem <- struct{}{}
		wg.Add(1)
		go func(it *genItem) {
			defer func() { <-sem; wg.Done() }()
			pctx, cancel := context.WithTimeout(ctx, genPageTimeout)
			defer cancel()
			body, final, ctype, err := f.get(pctx, it.link, nil)
			if err != nil || (ctype != "" && !strings.Contains(ctype, "html")) {
				return
			}
			m := readPage(body, final)
			it.title = m.title
			pub := m.published
			if own := m.own(final); own != nil {
				if !own.date.IsZero() {
					pub = own.date
				}
				if it.author == "" {
					it.author = own.author
				}
				if m.title == "" {
					it.title = own.title
				}
			}
			if !pub.IsZero() && (it.date.IsZero() || it.lastmod) {
				it.date, it.lastmod = pub, false
			}
			if it.summary == "" {
				it.summary = m.description
			}
			if it.image == "" {
				it.image = m.image
			}
		}(&items[i])
	}
	wg.Wait()
}

// pageInfo is what a page says about itself in its head and its JSON-LD.
type pageInfo struct {
	title, siteName, description, image string
	published                           time.Time
	articles                            []genItem // from JSON-LD
}

// own is the article of the page itself, among those of its JSON-LD.
func (p *pageInfo) own(final *url.URL) *genItem {
	page := strings.TrimSuffix(final.String(), "/")
	for i, a := range p.articles {
		if strings.TrimSuffix(a.link, "/") == page {
			return &p.articles[i]
		}
	}
	if len(p.articles) == 1 && p.articles[0].link == "" {
		return &p.articles[0]
	}
	return nil
}

func readPage(body []byte, base *url.URL) *pageInfo {
	p := &pageInfo{}
	doc, err := xhtml.Parse(bytes.NewReader(body))
	if err != nil {
		return p
	}
	metas := map[string]string{}
	var docTitle string
	var scripts []string
	var walk func(n *xhtml.Node)
	walk = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			switch n.DataAtom {
			case atom.Title:
				if docTitle == "" && n.FirstChild != nil {
					docTitle = n.FirstChild.Data
				}
			case atom.Meta:
				key, val := "", ""
				for _, a := range n.Attr {
					switch strings.ToLower(a.Key) {
					case "property", "name", "itemprop":
						if key == "" {
							key = strings.ToLower(strings.TrimSpace(a.Val))
						}
					case "content":
						val = strings.TrimSpace(a.Val)
					}
				}
				if key != "" && val != "" && metas[key] == "" {
					metas[key] = val
				}
			case atom.Script:
				for _, a := range n.Attr {
					if strings.EqualFold(a.Key, "type") && strings.EqualFold(strings.TrimSpace(a.Val), "application/ld+json") && n.FirstChild != nil {
						scripts = append(scripts, n.FirstChild.Data)
					}
				}
				return
			case atom.Svg, atom.Template:
				return
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)

	first := func(keys ...string) string {
		for _, k := range keys {
			if v := metas[k]; v != "" {
				return v
			}
		}
		return ""
	}
	p.title = cleanText(first("og:title", "twitter:title"))
	if p.title == "" {
		p.title = cleanText(docTitle)
	}
	p.siteName = cleanText(first("og:site_name", "application-name"))
	p.description = cleanText(first("og:description", "description", "twitter:description"))
	if img := content.ResolveURL(base, first("og:image", "og:image:url", "twitter:image")); content.IsHTTPURL(img) {
		p.image = img
	}
	p.published = parseDate(first("article:published_time", "datepublished", "date", "dc.date"))
	p.articles = ldArticles(scripts, base)
	return p
}

// articleTypes are the schema.org types of an article.
var articleTypes = []string{"Article", "NewsArticle", "BlogPosting", "Report", "ScholarlyArticle", "TechArticle",
	"AnalysisNewsArticle", "OpinionNewsArticle", "ReviewNewsArticle", "BackgroundNewsArticle", "ReportageNewsArticle",
	"LiveBlogPosting", "SocialMediaPosting", "PodcastEpisode"}

// ldArticles reads the articles in JSON-LD blocks: single articles, lists
// of them (ItemList) and the ones nested in a graph, a blog or a page.
func ldArticles(scripts []string, base *url.URL) []genItem {
	var out []genItem
	var visit func(v any, depth int)
	visit = func(v any, depth int) {
		if depth > 8 || len(out) >= 200 {
			return
		}
		switch x := v.(type) {
		case []any:
			for _, e := range x {
				visit(e, depth+1)
			}
		case map[string]any:
			types := ldTypes(x["@type"])
			switch {
			case slices.ContainsFunc(types, func(t string) bool { return slices.Contains(articleTypes, t) }):
				out = append(out, ldArticle(x, base))
				return
			case slices.Contains(types, "ListItem"):
				if m, ok := x["item"].(map[string]any); ok && len(ldTypes(m["@type"])) > 0 {
					visit(m, depth+1)
					return
				}
				it := genItem{title: cleanText(ldString(x["name"]))}
				it.link = ldLink(x["url"], base)
				if it.link == "" {
					it.link = ldLink(x["item"], base)
				}
				if it.link != "" {
					out = append(out, it)
				}
				return
			}
			for _, k := range []string{"@graph", "mainEntity", "itemListElement", "hasPart", "blogPost", "blogPosts"} {
				if c, ok := x[k]; ok {
					visit(c, depth+1)
				}
			}
		}
	}
	for _, s := range scripts {
		s = strings.TrimSpace(s)
		s = strings.TrimSuffix(strings.TrimPrefix(s, "<!--"), "-->")
		var v any
		if json.Unmarshal([]byte(s), &v) == nil {
			visit(v, 0)
		}
	}
	return out
}

func ldArticle(x map[string]any, base *url.URL) genItem {
	it := genItem{
		title:   cleanText(ldString(x["headline"])),
		summary: cleanText(ldString(x["description"])),
		author:  cleanText(ldName(x["author"])),
		image:   ldImage(x["image"], base),
	}
	if it.title == "" {
		it.title = cleanText(ldString(x["name"]))
	}
	for _, k := range []string{"url", "mainEntityOfPage", "@id"} {
		if it.link = ldLink(x[k], base); it.link != "" {
			break
		}
	}
	for _, k := range []string{"datePublished", "dateCreated", "uploadDate", "dateModified"} {
		if it.date = parseDate(ldString(x[k])); !it.date.IsZero() {
			break
		}
	}
	return it
}

func ldTypes(v any) []string {
	switch t := v.(type) {
	case string:
		return []string{strings.TrimPrefix(strings.TrimPrefix(t, "https://schema.org/"), "http://schema.org/")}
	case []any:
		var out []string
		for _, e := range t {
			out = append(out, ldTypes(e)...)
		}
		return out
	}
	return nil
}

func ldString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []any:
		if len(t) > 0 {
			return ldString(t[0])
		}
	case map[string]any:
		if s, ok := t["@value"].(string); ok {
			return s
		}
	}
	return ""
}

func ldName(v any) string {
	switch t := v.(type) {
	case []any:
		if len(t) > 0 {
			return ldName(t[0])
		}
	case map[string]any:
		return ldString(t["name"])
	}
	return ldString(v)
}

// ldLink is the absolute http(s) address in v: a string, or an object
// with url or @id. An @id that is a fragment ("#article") is no address.
func ldLink(v any, base *url.URL) string {
	var s string
	switch t := v.(type) {
	case string:
		s = t
	case map[string]any:
		s = ldString(t["url"])
		if s == "" {
			s = ldString(t["@id"])
		}
	}
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "#") {
		return ""
	}
	if u := content.ResolveURL(base, s); content.IsHTTPURL(u) {
		return u
	}
	return ""
}

func ldImage(v any, base *url.URL) string {
	switch t := v.(type) {
	case []any:
		if len(t) > 0 {
			return ldImage(t[0], base)
		}
		return ""
	case map[string]any:
		if s := ldLink(ldString(t["url"]), base); s != "" {
			return s
		}
		return ldLink(ldString(t["contentUrl"]), base)
	}
	return ldLink(v, base)
}

// ---- sitemaps ----

type sitemapDoc struct {
	URLs []struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
		News    struct {
			Date  string `xml:"publication_date"`
			Title string `xml:"title"`
		} `xml:"news"`
		Images []struct {
			Loc string `xml:"loc"`
		} `xml:"image"`
	} `xml:"url"`
	Maps []struct {
		Loc     string `xml:"loc"`
		LastMod string `xml:"lastmod"`
	} `xml:"sitemap"`
}

// sitemapItems reads the site's sitemaps (named in robots.txt, or at the
// usual addresses) and returns the dated pages they list. A sitemap index
// is followed toward the files most likely to list articles.
func (f *Fetcher) sitemapItems(ctx context.Context, page *url.URL) []genItem {
	origin := &url.URL{Scheme: page.Scheme, Host: page.Host}
	queue := f.robotsSitemaps(ctx, origin, page)
	if len(queue) == 0 {
		queue = []string{origin.String() + "/sitemap.xml", origin.String() + "/sitemap_index.xml"}
	}
	scope := scopeOf(page)
	seen := map[string]bool{}
	var out []genItem
	for read := 0; len(queue) > 0 && read < genMaxSitemaps; {
		loc := queue[0]
		queue = queue[1:]
		if seen[loc] {
			continue
		}
		seen[loc] = true
		read++
		body, _, _, err := f.get(ctx, loc, nil)
		if err != nil {
			continue
		}
		if len(body) > 2 && body[0] == 0x1f && body[1] == 0x8b {
			zr, err := gzip.NewReader(bytes.NewReader(body))
			if err != nil {
				continue
			}
			body, err = netsafe.ReadLimited(zr, maxFeedSize)
			if err != nil {
				continue
			}
		}
		var doc sitemapDoc
		dec := xml.NewDecoder(bytes.NewReader(body))
		dec.Strict = false
		dec.CharsetReader = func(_ string, r io.Reader) (io.Reader, error) { return r, nil }
		if dec.Decode(&doc) != nil {
			continue
		}
		if len(doc.Maps) > 0 {
			type child struct {
				loc   string
				score int
				date  time.Time
			}
			var kids []child
			for _, m := range doc.Maps {
				u := content.ResolveURL(origin, strings.TrimSpace(m.Loc))
				pu, err := url.Parse(u)
				if err != nil || !content.IsHTTPURL(u) || !sameSite(pu, page) || seen[u] {
					continue
				}
				kids = append(kids, child{u, sitemapScore(u, scope), parseDate(m.LastMod)})
			}
			slices.SortStableFunc(kids, func(a, b child) int {
				if a.score != b.score {
					return b.score - a.score
				}
				return b.date.Compare(a.date)
			})
			var next []string
			for _, k := range kids {
				if k.score >= 0 {
					next = append(next, k.loc)
				}
			}
			queue = append(next, queue...)
			continue
		}
		for _, u := range doc.URLs {
			it := genItem{
				link:  content.ResolveURL(origin, strings.TrimSpace(u.Loc)),
				title: cleanText(u.News.Title),
				date:  parseDate(u.News.Date),
			}
			if it.date.IsZero() {
				it.date, it.lastmod = parseDate(u.LastMod), true
			}
			if it.date.IsZero() {
				continue // undated: a fixed page, not an article
			}
			if len(u.Images) > 0 {
				if img := content.ResolveURL(origin, strings.TrimSpace(u.Images[0].Loc)); content.IsHTTPURL(img) {
					it.image = img
				}
			}
			out = append(out, it)
		}
	}
	return out
}

func (f *Fetcher) robotsSitemaps(ctx context.Context, origin, page *url.URL) []string {
	body, _, _, err := f.get(ctx, origin.String()+"/robots.txt", nil)
	if err != nil {
		return nil
	}
	var out []string
	for line := range strings.Lines(string(body)) {
		k, v, ok := strings.Cut(line, ":")
		if !ok || !strings.EqualFold(strings.TrimSpace(k), "sitemap") {
			continue
		}
		v = strings.TrimSpace(v)
		if u, err := url.Parse(v); err == nil && content.IsHTTPURL(v) && sameSite(u, page) && !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return sitemapScore(b, scopeOf(page)) - sitemapScore(a, scopeOf(page)) })
	return out
}

// sitemapScore ranks a sitemap by how likely it lists the articles of
// scope; a negative score is never read.
func sitemapScore(loc, scope string) int {
	l := strings.ToLower(loc)
	score := 0
	for _, w := range []string{"news", "post", "article", "blog", "notizie", "articoli"} {
		if strings.Contains(l, w) {
			score += 3
			break
		}
	}
	for _, w := range []string{"categor", "tag", "author", "product", "image", "video", "page-sitemap", "pages", "attachment", "user", "taxonom"} {
		if strings.Contains(l, w) {
			score -= 5
			break
		}
	}
	if s := strings.Trim(strings.ToLower(scope), "/"); s != "" && strings.Contains(l, strings.ReplaceAll(s, "/", "-")) {
		score += 2
	}
	return score
}

// ---- helpers ----

// scopeOf is the section of the site a page stands for: the articles of
// a sitemap are kept only under it ("/blog" and "/blog/index.html" both
// mean "/blog/").
func scopeOf(u *url.URL) string {
	p := u.EscapedPath()
	if p == "" || p == "/" {
		return "/"
	}
	if !strings.HasSuffix(p, "/") {
		i := strings.LastIndex(p, "/")
		if strings.Contains(p[i:], ".") {
			p = p[:i+1]
		} else {
			p += "/"
		}
	}
	return p
}

func sameSite(a, b *url.URL) bool {
	h := func(u *url.URL) string { return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.") }
	return h(a) == h(b)
}

func dedupItems(list []genItem) []genItem {
	seen := map[string]int{}
	var out []genItem
	for _, it := range list {
		if i, ok := seen[it.link]; ok {
			// The same article twice (page and sitemap): fill the gaps.
			o := &out[i]
			if o.title == "" {
				o.title = it.title
			}
			if o.date.IsZero() || (o.lastmod && !it.lastmod && !it.date.IsZero()) {
				o.date, o.lastmod = it.date, it.lastmod
			}
			if o.image == "" {
				o.image = it.image
			}
			if o.summary == "" {
				o.summary = it.summary
			}
			continue
		}
		seen[it.link] = len(out)
		out = append(out, it)
	}
	return out
}

// newest keeps the n most recent articles; undated ones keep the page's
// order, after the dated.
func newest(list []genItem, n int) []genItem {
	slices.SortStableFunc(list, func(a, b genItem) int {
		switch {
		case a.date.IsZero() && b.date.IsZero():
			return 0
		case a.date.IsZero():
			return 1
		case b.date.IsZero():
			return -1
		}
		return b.date.Compare(a.date)
	})
	if len(list) > n {
		list = list[:n]
	}
	return list
}

var dateLayouts = []string{
	time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z0700", "2006-01-02T15:04Z07:00", "2006-01-02T15:04:05",
	"2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05", "2006-01-02T15:04", "2006-01-02", time.RFC1123Z, time.RFC1123,
}

func parseDate(s string) time.Time {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}
	}
	for _, l := range dateLayouts {
		if t, err := time.Parse(l, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

func cleanText(s string) string {
	s = strings.TrimSpace(html.UnescapeString(s))
	return strings.Join(strings.Fields(s), " ")
}
