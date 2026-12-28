package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/trapassati/ebi-furai/internal/content"
	"github.com/trapassati/ebi-furai/internal/dedup"
	"github.com/trapassati/ebi-furai/internal/netsafe"
	"github.com/trapassati/ebi-furai/internal/store"
)

func (s *Server) selection(r *http.Request, source, search string) (store.Selection, error) {
	kind, id, err := store.ParseSource(source)
	if err != nil {
		return store.Selection{}, err
	}
	return store.Selection{UserID: userID(r), Kind: kind, ID: id, TodayStart: s.todayStart(), Search: strings.TrimSpace(search)}, nil
}

func (s *Server) decorate(a *store.ArticleSummary) {
	a.Thumbnail = s.images.URL(a.Thumbnail)
	// Previews stored before double-escaped markup was removed (YouTube
	// descriptions are plain text: their tags are the author's own).
	if !youTubeURL(a.URL) {
		a.Preview = content.StripEscapedTags(a.Preview)
	}
}

func youTubeURL(u string) bool {
	return strings.Contains(u, "youtube.com/") || strings.Contains(u, "youtu.be/")
}

// feedHTML is the text of an article as its feed sent it, ready to be shown.
func feedHTML(images *content.ImageSigner, stored, articleURL string) string {
	if !youTubeURL(articleURL) {
		stored = content.SanitizeStored(stored, content.ParseBase(articleURL))
	}
	return images.Rewrite(stored)
}

func (s *Server) handleListArticles(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sel, err := s.selection(r, q.Get("source"), q.Get("q"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	limit, _ := strconv.Atoi(q.Get("limit"))
	opt := store.ListOptions{
		UnreadOnly:  q.Get("filter") == "unread",
		StarredOnly: q.Get("filter") == "starred",
		Oldest:      q.Get("order") == "old",
		Cursor:      q.Get("cursor"),
		Limit:       limit,
	}
	maxID := s.store.MaxArticleID(sel.UserID)
	items, next, err := s.store.ListArticles(sel, opt)
	if errors.Is(err, store.ErrBadCursor) {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err != nil {
		// Search terms are quoted for FTS5, so this is the database itself.
		serverError(w, err)
		return
	}
	for _, a := range items {
		s.decorate(a)
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "next_cursor": next, "max_id": maxID})
}

func (s *Server) handleMarkAllRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source string `json:"source"`
		MaxID  int64  `json:"max_id"`
		Search string `json:"q"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	sel, err := s.selection(r, req.Source, req.Search)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.MaxID <= 0 {
		req.MaxID = s.store.MaxArticleID(sel.UserID)
	}
	ids, err := s.store.MarkAllRead(sel, req.MaxID)
	if err != nil {
		serverError(w, err)
		return
	}
	out := map[string]any{"marked": len(ids)}
	if len(ids) > 0 {
		out["undo"] = s.undo.put(sel.UserID, ids)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleMarkRange marks as read the articles of a list above or below
// one ("Segna come letti quelli sopra / sotto"), in the order and with the
// filter the list is shown with.
func (s *Server) handleMarkRange(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Source    string `json:"source"`
		Search    string `json:"q"`
		Filter    string `json:"filter"` // "starred" limits to the starred ones
		Order     string `json:"order"`  // "old" = oldest first
		ID        int64  `json:"id"`     // the article the menu was opened on
		Direction string `json:"direction"`
		MaxID     int64  `json:"max_id"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	sel, err := s.selection(r, req.Source, req.Search)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Direction != "above" && req.Direction != "below" {
		writeError(w, http.StatusBadRequest, "invalid direction")
		return
	}
	pivot, err := s.store.GetArticle(sel.UserID, req.ID)
	if err != nil {
		storeError(w, err)
		return
	}
	if req.MaxID <= 0 {
		req.MaxID = s.store.MaxArticleID(sel.UserID)
	}
	opt := store.ListOptions{StarredOnly: req.Filter == "starred", Oldest: req.Order == "old"}
	ids, err := s.store.MarkRange(sel, opt, pivot.PublishedAt, pivot.ID, req.Direction == "above", req.MaxID)
	if err != nil {
		serverError(w, err)
		return
	}
	out := map[string]any{"marked": len(ids)}
	if len(ids) > 0 {
		out["undo"] = s.undo.put(sel.UserID, ids)
	}
	writeJSON(w, http.StatusOK, out)
}

// handleUndoMarkAll brings back as unread what a "mark all as read" changed,
// within a couple of minutes of it.
func (s *Server) handleUndoMarkAll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	ids, ok := s.undo.take(userID(r), req.Token)
	if !ok {
		writeError(w, http.StatusGone, "it can no longer be undone")
		return
	}
	n, err := s.store.MarkUnread(userID(r), ids)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int64{"restored": n})
}

func (s *Server) articleJSON(a *store.Article) map[string]any {
	s.decorate(&a.ArticleSummary)
	out := map[string]any{
		"id": a.ID, "feed_id": a.FeedID, "feed_title": a.FeedTitle, "feed_has_icon": a.FeedHasIcon,
		"title": a.Title, "url": a.URL, "author": a.Author, "published_at": a.PublishedAt, "preview": a.Preview,
		"read": a.Read, "starred": a.Starred, "site_url": a.SiteURL, "thumbnail": a.Thumbnail,
		"content": feedHTML(s.images, a.Content, a.URL), "has_full": a.HasFull, "words": a.Words,
		"full_content": s.images.Rewrite(a.FullContent), "saved": a.Saved,
	}
	if a.SnoozedUntil > 0 {
		out["snoozed_until"] = a.SnoozedUntil
	}
	if a.PublishedOrig > 0 {
		out["published_orig"] = a.PublishedOrig
	}
	if a.AudioURL != "" {
		out["audio_url"] = a.AudioURL
		out["audio_type"] = a.AudioType
		out["audio_duration"] = a.AudioDuration
	}
	if a.Progress > 0 && len(a.Position) > 0 {
		out["progress"] = a.Progress
		out["position"] = a.Position
	}
	return out
}

func (s *Server) handleGetArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	uid := userID(r)
	a, err := s.store.GetArticle(uid, id)
	if err != nil {
		storeError(w, err)
		return
	}
	// The app marks an article as read when it is opened (and its copies
	// from other feeds with it).
	var also []int64
	if r.URL.Query().Get("mark_read") == "1" && !a.Read {
		if _, err := s.store.OpenArticle(uid, id); err == nil {
			a.Read = true
			also, _ = s.store.ReadDuplicates(uid, id)
		} else {
			slog.Warn("opening an article", "err", err)
		}
	}
	out := s.articleJSON(a)
	if len(also) > 0 {
		out["also_read"] = also
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleUpdateArticle(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Read    *bool `json:"read"`
		Starred *bool `json:"starred"`
		Opened  bool  `json:"opened"` // read because it was opened (offline): counted for the statistics
	}
	if !readJSON(w, r, &req) {
		return
	}
	uid := userID(r)
	out := map[string]any{"ok": true}
	if req.Read != nil {
		var err error
		if *req.Read && req.Opened {
			_, err = s.store.OpenArticle(uid, id)
		} else {
			err = s.store.SetRead(uid, id, *req.Read)
		}
		if err != nil {
			storeError(w, err)
			return
		}
		if *req.Read {
			if also, _ := s.store.ReadDuplicates(uid, id); len(also) > 0 {
				out["also_read"] = also
			}
		}
	}
	if req.Starred != nil {
		if err := s.store.SetStarred(uid, id, *req.Starred); err != nil {
			storeError(w, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleArticlePosition keeps where the user left an article (see
// store.SetPosition). The app sends it when the reader leaves an article
// halfway, and position null with progress 0 once it was read to the end.
func (s *Server) handleArticlePosition(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Position *store.Position `json:"position"`
		Progress int             `json:"progress"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if p := req.Position; p != nil && (p.B < 0 || p.B > 100000 || !unit(p.O) || !unit(p.P) || p.T < 0 || p.T > 86400*7 || math.IsNaN(p.T)) {
		writeError(w, http.StatusBadRequest, "invalid position")
		return
	}
	if req.Progress < 0 || req.Progress > 100 {
		writeError(w, http.StatusBadRequest, "invalid progress")
		return
	}
	if req.Progress == 100 {
		req.Progress = 0 // read to the end
	}
	if err := s.store.SetPosition(userID(r), id, req.Position, req.Progress); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleSnooze puts an article off until a time ("Remind me later"), or
// brings it back now with until 0.
func (s *Server) handleSnooze(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req struct {
		Until int64 `json:"until"` // unix seconds
	}
	if !readJSON(w, r, &req) {
		return
	}
	now := time.Now().Unix()
	if req.Until != 0 && (req.Until <= now || req.Until > now+366*24*3600) {
		writeError(w, http.StatusBadRequest, "choose a time in the future, within a year")
		return
	}
	if err := s.store.Snooze(userID(r), id, req.Until); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// unit reports whether f is a number between 0 and 1.
func unit(f float64) bool { return f >= 0 && f <= 1 }

func (s *Server) handleFullText(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	uid := userID(r)
	a, err := s.store.GetArticle(uid, id)
	if err != nil {
		storeError(w, err)
		return
	}
	if a.FullContent == "" {
		if a.URL == "" {
			writeError(w, http.StatusUnprocessableEntity, "the article has no link")
			return
		}
		html, err := content.FetchFullText(r.Context(), s.fetcher.Client(), a.URL)
		if err != nil {
			msg := netsafe.Describe(err)
			if errors.Is(err, netsafe.ErrBlocked) {
				msg = "address not allowed"
			}
			// Not 502: Cloudflare replaces the body of a 502 with its own page,
			// so the reason is lost and the app believes the server is down.
			writeError(w, http.StatusUnprocessableEntity, "full text not available: "+msg)
			return
		}
		text := content.PlainText(html)
		words := dedup.Words(text)
		if err := s.store.SetFullContent(uid, id, html, text, words); err != nil {
			storeError(w, err)
			return
		}
		a.FullContent = html
		a.Words = max(a.Words, words)
	}
	writeJSON(w, http.StatusOK, map[string]any{"full_content": s.images.Rewrite(a.FullContent), "words": a.Words})
}

// ---- image proxy ----

const maxImageSize = 15 << 20

func (s *Server) handleImage(w http.ResponseWriter, r *http.Request) {
	raw := r.URL.Query().Get("u")
	if !s.images.Enabled || !s.images.Verify(raw, r.URL.Query().Get("s")) {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	resp, err := netsafe.Get(ctx, s.fetcher.Client(), raw, map[string]string{
		"Accept": "image/avif,image/webp,image/apng,image/*;q=0.8",
	})
	if err != nil {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	ct := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(ct), "image/") {
		w.WriteHeader(http.StatusUnsupportedMediaType)
		return
	}
	if resp.ContentLength > maxImageSize {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ct)
	if resp.ContentLength > 0 {
		h.Set("Content-Length", fmt.Sprint(resp.ContentLength))
	}
	// A proxied SVG opened directly must not run scripts on our origin.
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	h.Set("Cache-Control", "private, max-age=604800, immutable")
	io.Copy(w, io.LimitReader(resp.Body, maxImageSize))
}
