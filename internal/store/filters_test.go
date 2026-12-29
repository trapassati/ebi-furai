package store

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/trapassati/ebi-furai/internal/db"
)

func newTestStore(t *testing.T) (*Store, int64, int64) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := New(conn)
	res, _ := conn.Exec(`INSERT INTO users(username, password_hash, is_admin, created_at) VALUES('u', 'x', 0, 0)`)
	uid, _ := res.LastInsertId()
	fid, err := st.CreateFeed(uid, "https://example.com/feed", "F", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	return st, uid, fid
}

// A filter hides articles from every list and the counters; deleting it
// brings them back as unread.
func TestFilterHideAndRestore(t *testing.T) {
	st, uid, fid := newTestStore(t)
	f := &FilterInfo{Terms: []string{"calcio"}, Action: "hide"}
	if err := st.CreateFilter(uid, f); err != nil {
		t.Fatal(err)
	}
	items := []NewArticle{
		{GUIDHash: "a", Title: "Calcio", PublishedAt: 1, URL: "https://e.com/a", HiddenBy: f.ID, Read: true},
		{GUIDHash: "b", Title: "Altro", PublishedAt: 2, URL: "https://e.com/b"},
		{GUIDHash: "c", Title: "Ancora calcio", PublishedAt: 3, URL: "https://e.com/c"},
	}
	if _, err := st.InsertArticles(fid, uid, true, items); err != nil {
		t.Fatal(err)
	}
	// Only the visible unread ones wait for the full text.
	pending, _ := st.PendingFullTexts(0, 10)
	if len(pending) != 2 {
		t.Fatalf("pending full texts %v", pending)
	}
	cands, err := st.FilterCandidates(uid, 0, 0, false)
	if err != nil || len(cands) != 2 {
		t.Fatalf("candidates %v %v", cands, err)
	}
	hidden, err := st.HideArticles(uid, f.ID, []int64{cands[0].ID}) // "Ancora calcio", the newest
	if err != nil || len(hidden) != 1 {
		t.Fatalf("hidden %v %v", hidden, err)
	}
	list, _, _ := st.ListArticles(Selection{UserID: uid, Kind: "all"}, ListOptions{})
	if len(list) != 1 || list[0].Title != "Altro" {
		t.Fatalf("list shows hidden articles: %v", list)
	}
	src, _ := st.Sources(uid, 0)
	if src.Unread != 1 || src.TodayTotal != 1 {
		t.Fatalf("counters %d %d", src.Unread, src.TodayTotal)
	}
	fs, _ := st.Filters(uid)
	if len(fs) != 1 || fs[0].Hidden != 2 {
		t.Fatalf("filters %+v", fs)
	}
	n, err := st.DeleteFilter(uid, f.ID)
	if err != nil || n != 2 {
		t.Fatalf("restored %d %v", n, err)
	}
	src, _ = st.Sources(uid, 0)
	if src.Unread != 3 {
		t.Fatalf("unread after delete %d", src.Unread)
	}
	if _, err := st.DeleteFilter(uid, f.ID); err != ErrNotFound {
		t.Fatalf("second delete: %v", err)
	}
}

func TestFilterScopeOwnership(t *testing.T) {
	st, uid, fid := newTestStore(t)
	res, _ := st.DB.Exec(`INSERT INTO users(username, password_hash, is_admin, created_at) VALUES('other', 'x', 0, 0)`)
	other, _ := res.LastInsertId()
	if err := st.CreateFilter(other, &FilterInfo{Terms: []string{"x"}, Action: "read", FeedID: fid}); err != ErrNotFound {
		t.Fatalf("another user's feed: %v", err)
	}
	for i := range MaxFilters {
		if err := st.CreateFilter(uid, &FilterInfo{Terms: []string{fmt.Sprint("w", i)}, Action: "read"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.CreateFilter(uid, &FilterInfo{Terms: []string{"x"}, Action: "read"}); err != ErrTooManyFilters {
		t.Fatalf("limit: %v", err)
	}
	// Deleting the feed removes its filters too.
	st.CreateFilter(other, &FilterInfo{Terms: []string{"x"}, Action: "read"})
	st.DeleteFeed(uid, fid)
}

func TestFeedFullTextQueue(t *testing.T) {
	st, uid, fid := newTestStore(t)
	items := []NewArticle{
		{GUIDHash: "a", Title: "A", PublishedAt: 1, URL: "https://e.com/a"},
		{GUIDHash: "b", Title: "B", PublishedAt: 2, URL: ""},
	}
	st.InsertArticles(fid, uid, false, items)
	if p, _ := st.PendingFullTexts(0, 10); len(p) != 0 {
		t.Fatal("nothing waits while the option is off")
	}
	if err := st.SetFeedFullText(uid, fid, true); err != nil {
		t.Fatal(err)
	}
	p, _ := st.PendingFullTexts(0, 10)
	if len(p) != 1 || p[0].URL != "https://e.com/a" {
		t.Fatalf("turning it on queues the unread ones with a link: %v", p)
	}
	st.FullTextDone(p[0], "<p>tutto il racconto del pellicano</p>", "tutto il racconto del pellicano", 5)
	a, _ := st.GetArticle(uid, p[0].ID)
	if !a.HasFull {
		t.Fatal("full text saved")
	}
	found, _, err := st.ListArticles(Selection{UserID: uid, Kind: "all", Search: "pellicano"}, ListOptions{Limit: 10})
	if err != nil || len(found) != 1 || found[0].ID != p[0].ID {
		t.Fatalf("the search finds words of the full text: %v %v", found, err)
	}
	found, _, _ = st.ListArticles(Selection{UserID: uid, Kind: "all", Search: "A"}, ListOptions{Limit: 10})
	if len(found) != 1 {
		t.Fatalf("and still the title: %d", len(found))
	}
	if p, _ := st.PendingFullTexts(0, 10); len(p) != 0 {
		t.Fatal("done articles leave the queue")
	}
	info, _ := st.FeedInfo(uid, fid)
	if !info.FullText || info.OpenWeb {
		t.Fatalf("feed info %+v", info)
	}
}

// The filters that search the text also see the full text, when it arrives.
func TestFullTextFilters(t *testing.T) {
	st, uid, fid := newTestStore(t)
	other, _ := st.CreateFeed(uid, "https://example.com/other", "O", "", 0)
	hide := &FilterInfo{Terms: []string{"offerte del giorno"}, Action: "hide", InBody: true}
	for _, f := range []*FilterInfo{
		hide,
		{Terms: []string{"oroscopo"}, Action: "read", InBody: true},
		{Terms: []string{"calcio"}, Action: "hide"},                             // title only
		{Terms: []string{"meteo"}, Action: "hide", InBody: true, FeedID: other}, // another feed
	} {
		if err := st.CreateFilter(uid, f); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		name, text   string
		before       string // what happens during the download
		hidden, read bool
	}{
		{"hide", "Ecco le Offerte del giorno.", "", true, true},
		{"read", "Il tuo oroscopo.", "", false, true},
		{"words apart", "Offerte, ma non del giorno.", "", false, false},
		{"title only", "Si parla di calcio.", "", false, false},
		{"other feed", "Il meteo.", "", false, false},
		{"starred", "Offerte del giorno.", "UPDATE articles SET starred = 1 WHERE id = ?", false, false},
		{"opened", "Offerte del giorno.", "UPDATE articles SET read = 1 WHERE id = ?", false, true},
		{"failed", "", "", false, false},
	}
	for i, c := range cases {
		if _, err := st.InsertArticles(fid, uid, true, []NewArticle{
			{GUIDHash: c.name, Title: c.name, PublishedAt: int64(i), URL: "https://e.com/" + fmt.Sprint(i)}}); err != nil {
			t.Fatal(err)
		}
		p, _ := st.PendingFullTexts(0, 10)
		if len(p) != 1 {
			t.Fatalf("%s: pending %v", c.name, p)
		}
		if c.before != "" {
			st.DB.Exec(c.before, p[0].ID)
		}
		if err := st.FullTextDone(p[0], c.text, c.text, 3); err != nil {
			t.Fatal(err)
		}
		var hidden, read bool
		st.DB.QueryRow(`SELECT hidden_by IS NOT NULL, read FROM articles WHERE id = ?`, p[0].ID).Scan(&hidden, &read)
		if hidden != c.hidden || read != c.read {
			t.Errorf("%s: hidden %v read %v, want %v %v", c.name, hidden, read, c.hidden, c.read)
		}
	}
	// A new filter gets the full text of the articles already here.
	cands, err := st.FilterCandidates(uid, 0, 0, true)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range cands {
		found = found || c.Full == "Si parla di calcio."
	}
	if !found {
		t.Errorf("candidates without the full text: %+v", cands)
	}
	if n, err := st.DeleteFilter(uid, hide.ID); err != nil || n != 1 {
		t.Errorf("deleting the filter brings the article back: %d %v", n, err)
	}
}
