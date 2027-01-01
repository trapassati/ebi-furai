// Package feeds polls RSS/Atom/JSON feeds, discovers feeds from web pages,
// fetches favicons and handles OPML.
package feeds

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mmcdole/gofeed"

	"github.com/trapassati/ebi-furai/internal/config"
	"github.com/trapassati/ebi-furai/internal/content"
	"github.com/trapassati/ebi-furai/internal/filter"
	"github.com/trapassati/ebi-furai/internal/i18n"
	"github.com/trapassati/ebi-furai/internal/netsafe"
	"github.com/trapassati/ebi-furai/internal/store"
	"github.com/trapassati/ebi-furai/internal/websub"
)

const (
	maxFeedSize  = 10 << 20
	maxBackoff   = 24 * time.Hour
	iconRecheck  = 7 * 24 * time.Hour
	fetchTimeout = 30 * time.Second
	// instantPoll: a feed whose hub sends WebSub notifications is still
	// fetched now and then, in case a notification gets lost.
	instantPoll = 3 * time.Hour
)

type Fetcher struct {
	store    *store.Store
	cfg      *config.Config
	client   *http.Client
	inflight sync.Map // feed id -> struct{}
	wake     chan struct{}
	fullWake chan struct{}   // new articles wait for their full text
	websub   *websub.Manager // nil with PUBLIC_URL=off
}

func New(st *store.Store, cfg *config.Config) *Fetcher {
	return &Fetcher{
		store:    st,
		cfg:      cfg,
		client:   netsafe.NewClient(fetchTimeout),
		wake:     make(chan struct{}, 1),
		fullWake: make(chan struct{}, 1),
	}
}

// SetWebSub turns on instant updates: the hubs that feeds name are noted
// after each download.
func (f *Fetcher) SetWebSub(m *websub.Manager) { f.websub = m }

// Client exposes the SSRF-safe HTTP client (used for pages and images).
func (f *Fetcher) Client() *http.Client { return f.client }

// Wake asks the scheduler to look for due feeds immediately.
func (f *Fetcher) Wake() {
	select {
	case f.wake <- struct{}{}:
	default:
	}
}

// WakeFullText asks the full-text downloader to look for new work.
func (f *Fetcher) WakeFullText() {
	select {
	case f.fullWake <- struct{}{}:
	default:
	}
}

// Run starts the scheduler, the workers and the periodic maintenance. It
// blocks until ctx is cancelled.
func (f *Fetcher) Run(ctx context.Context) {
	jobs := make(chan *store.FetchFeed)
	var wg sync.WaitGroup
	wg.Go(func() { f.runFullText(ctx) })
	wg.Go(func() { f.countOld(ctx) })
	for range f.cfg.FetchWorkers {
		wg.Go(func() {
			for feed := range jobs {
				f.fetchTracked(ctx, feed)
			}
		})
	}

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	lastMaintenance := time.Time{}
	for {
		if time.Since(lastMaintenance) > 6*time.Hour {
			f.maintenance()
			lastMaintenance = time.Now()
		}
		f.dispatch(ctx, jobs)
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case <-ticker.C:
		case <-f.wake:
		}
	}
}

func (f *Fetcher) dispatch(ctx context.Context, jobs chan<- *store.FetchFeed) {
	due, err := f.store.DueFeeds(500)
	if err != nil {
		slog.Error("due feeds", "err", err)
		return
	}
	for _, feed := range due {
		if _, busy := f.inflight.Load(feed.ID); busy {
			continue
		}
		select {
		case jobs <- feed:
		case <-ctx.Done():
			return
		}
	}
}

// cutoff is the publication time before which articles are not kept: the
// days chosen in the app, or RETENTION_DAYS until an administrator chooses.
// 0 keeps everything.
func (f *Fetcher) cutoff() int64 {
	return store.RetentionCutoff(f.store.RetentionDays(f.cfg.RetentionDays))
}

func (f *Fetcher) maintenance() {
	if cutoff := f.cutoff(); cutoff > 0 {
		if n, err := f.store.Cleanup(cutoff); err != nil {
			slog.Error("cleanup", "err", err)
		} else if n > 0 {
			slog.Info("cleanup", "deleted", n)
		}
	}
	if err := f.store.PurgeExpiredSessions(); err != nil {
		slog.Error("purge sessions", "err", err)
	}
	if err := f.store.PurgeSignInEvents(); err != nil {
		slog.Error("purge sign-in events", "err", err)
	}
	f.store.Optimize()
}

// fetchTracked fetches a feed unless another goroutine is already on it.
// It reports whether the fetch ran and its error.
func (f *Fetcher) fetchTracked(ctx context.Context, feed *store.FetchFeed) (bool, error) {
	if _, busy := f.inflight.LoadOrStore(feed.ID, struct{}{}); busy {
		return false, nil
	}
	defer f.inflight.Delete(feed.ID)
	err := f.FetchFeed(ctx, feed)
	if err != nil {
		slog.Warn("feed fetch failed", "feed", feed.ID, "url", feed.URL, "err", err)
	}
	return true, err
}

// FetchNow refreshes the given feeds concurrently and waits for them (or
// for ctx). It returns how many failed.
func (f *Fetcher) FetchNow(ctx context.Context, feeds []*store.FetchFeed) int {
	sem := make(chan struct{}, f.cfg.FetchWorkers)
	var wg sync.WaitGroup
	var mu sync.Mutex
	failed := 0
	for _, feed := range feeds {
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return failed
		}
		wg.Go(func() {
			defer func() { <-sem }()
			if _, err := f.fetchTracked(ctx, feed); err != nil {
				mu.Lock()
				failed++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	return failed
}

// Interval is the refresh interval for a user's choice in minutes: the
// server default (REFRESH_INTERVAL) when 0, never below the minimum.
func (f *Fetcher) Interval(minutes int) time.Duration {
	if minutes <= 0 {
		return f.cfg.RefreshInterval
	}
	return max(time.Duration(minutes)*time.Minute, config.MinRefresh)
}

func (f *Fetcher) nextFetch(feed *store.FetchFeed) int64 {
	d := f.Interval(feed.RefreshMinutes)
	if feed.Instant {
		d = max(d, instantPoll)
	}
	jitter := time.Duration(rand.Int64N(int64(d / 10)))
	return time.Now().Add(d + jitter).Unix()
}

func (f *Fetcher) backoff(feed *store.FetchFeed, errors int, retryAfter time.Duration) int64 {
	d := f.Interval(feed.RefreshMinutes)
	for i := 0; i < errors && d < maxBackoff; i++ {
		d *= 2
	}
	if retryAfter > d {
		d = retryAfter
	}
	if d > maxBackoff {
		d = maxBackoff
	}
	return time.Now().Add(d).Unix()
}

type httpError struct {
	status     int
	retryAfter time.Duration
}

func (e *httpError) Error() string {
	switch e.status {
	case http.StatusUnauthorized:
		return "HTTP 401: a username and password are needed (feed menu → Sign-in with password…)"
	case http.StatusForbidden:
		return "HTTP 403: access denied"
	}
	return fmt.Sprintf("HTTP %d", e.status)
}

// BasicAuth is the value of an HTTP Basic Authorization header.
func BasicAuth(user, pass string) string {
	return "Basic " + base64.StdEncoding.EncodeToString([]byte(user+":"+pass))
}

// FetchFeed polls a single feed and stores new articles.
func (f *Fetcher) FetchFeed(ctx context.Context, feed *store.FetchFeed) error {
	err := f.fetchFeed(ctx, feed)
	if err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err()) {
		// Stopped from outside (shutdown): not the feed's fault, so no error
		// is recorded and no backoff applies; it is fetched again soon.
		return err
	}
	if err != nil {
		retry := time.Duration(0)
		if he, ok := errors.AsType[*httpError](err); ok {
			retry = he.retryAfter
		}
		f.store.FeedFailed(feed.ID, friendlyError(err, feed.AuthUser != ""), f.backoff(feed, feed.ErrorCount+1, retry))
		return err
	}
	if !feed.HasIcon && time.Since(time.Unix(feed.IconCheckedAt, 0)) > iconRecheck {
		f.updateIcon(ctx, feed)
	}
	return nil
}

func (f *Fetcher) fetchFeed(ctx context.Context, feed *store.FetchFeed) error {
	if IsGenerated(feed.URL) {
		// More requests: the page, the sitemap, the new articles.
		ctx, cancel := context.WithTimeout(ctx, 2*fetchTimeout)
		defer cancel()
		return f.fetchGenerated(ctx, feed)
	}
	ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	headers := map[string]string{
		"Accept": "application/rss+xml, application/atom+xml, application/feed+json, application/xml;q=0.9, text/xml;q=0.8, */*;q=0.5",
	}
	// Validators are only useful once we already have the content.
	if feed.LastFetchedAt > 0 && feed.ErrorCount == 0 {
		headers["If-None-Match"] = feed.ETag
		headers["If-Modified-Since"] = feed.LastModified
	}
	if feed.AuthUser != "" {
		// net/http drops Authorization on redirects to another host.
		headers["Authorization"] = BasicAuth(feed.AuthUser, feed.AuthPass)
	}
	resp, err := netsafe.Get(ctx, f.client, feed.URL, headers)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return f.store.FeedNotModified(feed.ID, f.nextFetch(feed))
	}
	if resp.StatusCode != http.StatusOK {
		return &httpError{status: resp.StatusCode, retryAfter: parseRetryAfter(resp.Header.Get("Retry-After"))}
	}
	body, err := netsafe.ReadLimited(resp.Body, maxFeedSize)
	if err != nil {
		return err
	}
	parsed, err := gofeed.NewParser().Parse(bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("invalid feed: %w", err)
	}

	feedBase := resp.Request.URL
	siteURL, err := f.storeItems(feed, parsed, feedBase)
	if err != nil {
		return err
	}
	if f.websub != nil && feed.AuthUser == "" {
		f.websub.Seen(feed.URL, resp.Header, body, feedBase)
	}
	title := strings.TrimSpace(content.PlainText(parsed.Title))
	return f.store.FeedFetched(feed.ID, title, siteURL, resp.Header.Get("ETag"), resp.Header.Get("Last-Modified"), f.nextFetch(feed))
}

// fetchGenerated polls a feed built from a site with no feed of its own.
// There are no validators to send: the page and the sitemap are read each
// time, and only the new articles cost a download.
func (f *Fetcher) fetchGenerated(ctx context.Context, feed *store.FetchFeed) error {
	known, err := f.store.KnownGUIDs(feed.ID)
	if err != nil {
		return err
	}
	since := time.Time{}
	if len(known) > 0 {
		since = time.Now().Add(-genOldAfter)
	}
	parsed, found, err := f.generate(ctx, feed.URL, func(link string) bool { return known[hashGUID(link)] }, genMaxItems, since)
	if err != nil {
		return err
	}
	if found == 0 {
		return ErrNoArticles
	}
	base, err := url.Parse(parsed.Link)
	if err != nil {
		return err
	}
	siteURL, err := f.storeItems(feed, parsed, base)
	if err != nil {
		return err
	}
	title := strings.TrimSpace(content.PlainText(parsed.Title))
	return f.store.FeedFetched(feed.ID, title, siteURL, "", "", f.nextFetch(feed))
}

// storeItems stores the new articles of a parsed feed and returns the
// address of its site.
func (f *Fetcher) storeItems(feed *store.FetchFeed, parsed *gofeed.Feed, feedBase *url.URL) (string, error) {
	siteURL := ""
	if parsed.Link != "" {
		siteURL = content.ResolveURL(feedBase, parsed.Link)
		if !content.IsHTTPURL(siteURL) {
			siteURL = ""
		}
	}
	cutoff := f.cutoff()
	// Sanitizing and ad filtering are the expensive part: skip the items
	// already stored (most of them on every poll).
	known, err := f.store.KnownGUIDs(feed.ID)
	if err != nil {
		return "", err
	}
	rules, err := f.store.FilterRules(feed.UserID)
	if err != nil {
		return "", err
	}
	items := make([]store.NewArticle, 0, len(parsed.Items))
	lang := ""
	for _, it := range parsed.Items {
		if h := quickGUIDHash(it, feedBase, siteURL); h != "" && known[h] {
			continue
		}
		if a, ok := buildArticle(it, feedBase, siteURL, cutoff); ok {
			if a.Title == untitled {
				// Stored in the language of the person who follows the
				// feed: it is shown as is, in the app and in Reeder.
				if lang == "" {
					lang = f.store.UserLang(feed.UserID)
				}
				a.Title = i18n.T(lang, untitled)
			}
			a.HiddenBy, a.Read = filter.Decide(rules, feed.ID, feed.FolderID, a.Title, a.Text)
			if a.HiddenBy == 0 && feed.HideShorts && IsYouTubeShort(a.URL) {
				a.HiddenBy, a.Read = store.HiddenShort, true
			}
			if it.Custom[customOld] != "" {
				a.Read = true
			}
			items = append(items, a)
		}
	}
	added, err := f.store.InsertArticles(feed.ID, feed.UserID, feed.FullText, items)
	if err != nil {
		return "", err
	}
	if added > 0 && feed.FullText {
		f.WakeFullText()
	}
	if siteURL != "" {
		feed.SiteURL = siteURL
	}
	return siteURL, nil
}

// itemLink resolves the item link and the base URL for its content.
func itemLink(it *gofeed.Item, feedBase *url.URL, siteURL string) (link string, base *url.URL) {
	base = feedBase
	if siteURL != "" {
		if u := content.ParseBase(siteURL); u != nil {
			base = u
		}
	}
	if it.Link != "" {
		link = content.ResolveURL(base, it.Link)
		if !content.IsHTTPURL(link) {
			link = ""
		}
	}
	if link != "" {
		if u := content.ParseBase(link); u != nil {
			base = u
		}
	}
	return link, base
}

func hashGUID(guid string) string {
	sum := sha256.Sum256([]byte(guid))
	return hex.EncodeToString(sum[:16])
}

// quickGUIDHash is the GUID hash buildArticle would compute, when it does
// not depend on the content. Empty means "unknown, build the article".
func quickGUIDHash(it *gofeed.Item, feedBase *url.URL, siteURL string) string {
	if g := strings.TrimSpace(it.GUID); g != "" {
		return hashGUID(g)
	}
	if link, _ := itemLink(it, feedBase, siteURL); link != "" {
		return hashGUID(link)
	}
	return ""
}

// untitled is the title of an article that has none, nor any text.
const untitled = "(untitled)"

func buildArticle(it *gofeed.Item, feedBase *url.URL, siteURL string, cutoff int64) (store.NewArticle, bool) {
	link, base := itemLink(it, feedBase, siteURL)

	now := time.Now()
	pub := now
	if it.PublishedParsed != nil {
		pub = *it.PublishedParsed
	} else if it.UpdatedParsed != nil {
		pub = *it.UpdatedParsed
	}
	if pub.After(now.Add(time.Hour)) {
		pub = now
	}
	if pub.Unix() < cutoff {
		return store.NewArticle{}, false
	}

	raw := it.Content
	if strings.TrimSpace(raw) == "" {
		raw = it.Description
	}
	fromMedia := false
	if strings.TrimSpace(raw) == "" {
		// YouTube: only a media:group, with the thumbnail and the
		// description.
		raw = mediaHTML(it, link, thumbnail(it, "", base))
		fromMedia = true
	} else {
		raw = content.UnescapeTags(raw)
	}
	clean := content.Sanitize(raw, base)
	text := content.PlainText(clean)
	preview := text
	if !fromMedia {
		// A tag left open by a cut text: no "<strong>" in the preview.
		preview = content.StripEscapedTags(text)
	}

	title := strings.TrimSpace(it.Title)
	if strings.ContainsAny(title, "<&") {
		title = content.PlainText(title)
	}
	if title == "" {
		title = content.Truncate(text, 90)
	}
	if title == "" {
		title = untitled
	}

	guid := strings.TrimSpace(it.GUID)
	if guid == "" {
		guid = link
	}
	if guid == "" {
		guid = title + "|" + strconv.FormatInt(pub.Unix(), 10)
	}
	author := ""
	if len(it.Authors) > 0 && it.Authors[0] != nil {
		author = it.Authors[0].Name
	}
	a := store.NewArticle{
		GUIDHash:    hashGUID(guid),
		URL:         link,
		Title:       content.Truncate(title, 500),
		Author:      content.Truncate(author, 200),
		Content:     clean,
		Preview:     content.Truncate(preview, 280),
		Thumbnail:   thumbnail(it, clean, base),
		PublishedAt: pub.Unix(),
		Text:        text,
	}
	a.AudioURL, a.AudioType, a.AudioDuration = audioOf(it, base)
	return a, true
}

// audioOf finds the audio file of a podcast episode: the first enclosure
// (or media:content) that is audio, with its type and length in seconds
// from itunes:duration. Episodes served over http are asked over https,
// the only way a page served over https can play them.
func audioOf(it *gofeed.Item, base *url.URL) (string, string, int) {
	pick := func(u, typ string) (string, string, bool) {
		typ = strings.ToLower(strings.TrimSpace(typ))
		if typ != "" && !strings.HasPrefix(typ, "audio/") {
			return "", "", false
		}
		u = content.ResolveURL(base, strings.TrimSpace(u))
		if !content.IsHTTPURL(u) {
			return "", "", false
		}
		if typ == "" && !audioExt(u) {
			return "", "", false
		}
		if rest, ok := strings.CutPrefix(u, "http://"); ok {
			u = "https://" + rest
		}
		return content.Truncate(u, 2000), content.Truncate(typ, 100), true
	}
	var src, typ string
	for _, enc := range it.Enclosures {
		if enc == nil {
			continue
		}
		if u, t, ok := pick(enc.URL, enc.Type); ok {
			src, typ = u, t
			break
		}
	}
	if media, ok := it.Extensions["media"]; ok && src == "" {
		for _, e := range media["content"] {
			if e.Attrs["medium"] != "audio" && !strings.HasPrefix(e.Attrs["type"], "audio/") {
				continue
			}
			if u, t, ok := pick(e.Attrs["url"], e.Attrs["type"]); ok {
				src, typ = u, t
				break
			}
		}
	}
	if src == "" {
		return "", "", 0
	}
	secs := 0
	if it.ITunesExt != nil {
		secs = parseDuration(it.ITunesExt.Duration)
	}
	return src, typ, secs
}

// audioExt reports whether an address names an audio file by its extension.
func audioExt(u string) bool {
	p := strings.ToLower(u)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	for _, ext := range []string{".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".wav", ".flac"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

// parseDuration reads itunes:duration: seconds ("3725") or [[HH:]MM:]SS.
// 0 when missing or unreadable; at most a day.
func parseDuration(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i] // fractions of a second
	}
	total := 0
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0
	}
	for _, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 0 {
			return 0
		}
		total = total*60 + n
	}
	if total > 86400 {
		return 0
	}
	return total
}

func thumbnail(it *gofeed.Item, clean string, base *url.URL) string {
	check := func(s string) string {
		s = content.ResolveURL(base, s)
		if content.IsHTTPURL(s) {
			return s
		}
		return ""
	}
	if it.Image != nil {
		if u := check(it.Image.URL); u != "" {
			return u
		}
	}
	if media, ok := it.Extensions["media"]; ok {
		for _, key := range []string{"thumbnail", "content", "group"} {
			for _, e := range media[key] {
				if key == "group" {
					for _, sub := range []string{"thumbnail", "content"} {
						for _, c := range e.Children[sub] {
							if isImageMedia(sub, c.Attrs) {
								if u := check(c.Attrs["url"]); u != "" {
									return u
								}
							}
						}
					}
					continue
				}
				if isImageMedia(key, e.Attrs) {
					if u := check(e.Attrs["url"]); u != "" {
						return u
					}
				}
			}
		}
	}
	for _, enc := range it.Enclosures {
		if enc != nil && strings.HasPrefix(enc.Type, "image/") {
			if u := check(enc.URL); u != "" {
				return u
			}
		}
	}
	return content.FirstImage(clean)
}

func isImageMedia(kind string, attrs map[string]string) bool {
	if kind == "thumbnail" {
		return true
	}
	return attrs["medium"] == "image" || strings.HasPrefix(attrs["type"], "image/")
}

func parseRetryAfter(v string) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := strconv.Atoi(v); err == nil {
		return time.Duration(s) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return time.Until(t)
	}
	return 0
}

// friendlyError is the message shown for a feed that failed; withAuth: a
// username and password are set for it.
func friendlyError(err error, withAuth bool) string {
	var he *httpError
	switch {
	case errors.As(err, &he):
		switch he.status {
		case 401:
			if withAuth {
				return "username or password not accepted (HTTP 401): check them in the feed menu → Sign-in with password…"
			}
			return "the site asks for a username and password (HTTP 401): set them in the feed menu → Sign-in with password…"
		case 403:
			return fmt.Sprintf("access denied (HTTP %d)", he.status)
		case 404, 410:
			return fmt.Sprintf("feed not found (HTTP %d)", he.status)
		case 429:
			return "too many requests (HTTP 429)"
		}
		return he.Error()
	case errors.Is(err, netsafe.ErrBlocked):
		return "address not allowed (private network)"
	case errors.Is(err, netsafe.ErrTooLarge):
		return "feed too large"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	}
	return netsafe.Describe(err)
}
