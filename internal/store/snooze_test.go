package store

import (
	"path/filepath"
	"testing"

	"github.com/trapassati/ebi-furai/internal/db"
)

// A snoozed article is read and out of the lists until its time, then it
// comes back unread at the top, keeping its real date.
func TestSnooze(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	st := New(conn)
	res, _ := conn.Exec(`INSERT INTO users(username, password_hash, is_admin, created_at, lang) VALUES('u', 'x', 0, 0, 'it')`)
	uid, _ := res.LastInsertId()
	fid, err := st.CreateFeed(uid, "https://example.com/feed", "F", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	pub := now() - 3600
	if _, err := st.InsertArticles(fid, uid, false, []NewArticle{
		{GUIDHash: "g1", Title: "Later", URL: "https://example.com/a", PublishedAt: pub},
		{GUIDHash: "g2", Title: "Early", URL: "https://example.com/b", PublishedAt: pub},
	}); err != nil {
		t.Fatal(err)
	}
	var a1, a2 int64
	conn.QueryRow(`SELECT id FROM articles WHERE guid_hash = 'g1'`).Scan(&a1)
	conn.QueryRow(`SELECT id FROM articles WHERE guid_hash = 'g2'`).Scan(&a2)
	count := func(kind string) int {
		list, _, err := st.ListArticles(Selection{UserID: uid, Kind: kind}, ListOptions{Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return len(list)
	}
	until := now() + 3600
	for _, id := range []int64{a1, a2} {
		if err := st.Snooze(uid, id, until); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Snooze(uid+1, a1, until); err != ErrNotFound {
		t.Fatalf("someone else's article: %v", err)
	}
	if count("all") != 0 || count("unread") != 0 || count("snoozed") != 2 {
		t.Fatalf("all %d, unread %d, snoozed %d", count("all"), count("unread"), count("snoozed"))
	}
	src, _ := st.Sources(uid, 0)
	if src.Snoozed != 2 || src.Unread != 0 {
		t.Fatalf("sources: snoozed %d, unread %d", src.Snoozed, src.Unread)
	}
	// Marked unread elsewhere (Reeder): back early.
	st.SetRead(uid, a2, false)
	if count("all") != 1 {
		t.Fatalf("unread again: all %d", count("all"))
	}
	// Not yet time.
	if w, _ := st.WakeSnoozed(now()); len(w) != 0 {
		t.Fatalf("woken too early: %+v", w)
	}
	var s2 int64
	conn.QueryRow(`SELECT snoozed_until FROM articles WHERE id = ?`, a2).Scan(&s2)
	if s2 != 0 {
		t.Fatal("the one back early keeps its snooze")
	}
	// Old articles are cleaned up, not the snoozed one.
	if _, err := conn.Exec(`UPDATE articles SET published_at = 1, fetched_at = 1 WHERE id = ?`, a1); err != nil {
		t.Fatal(err)
	}
	st.Cleanup(now())
	if count("snoozed") != 1 {
		t.Fatal("the snoozed article was deleted by the cleanup")
	}
	w, err := st.WakeSnoozed(until)
	if err != nil || len(w) != 1 || w[0].ID != a1 || w[0].UserID != uid || w[0].Title != "Later" {
		t.Fatalf("woken: %v %+v", err, w)
	}
	a, _ := st.GetArticle(uid, a1)
	if a.Read || a.SnoozedUntil != 0 || a.PublishedAt != until || a.PublishedOrig != 1 {
		t.Fatalf("back: read %v, snoozed %d, published %d, orig %d", a.Read, a.SnoozedUntil, a.PublishedAt, a.PublishedOrig)
	}
	// Cancelled: back now, unread.
	st.Snooze(uid, a1, until+10)
	if err := st.Snooze(uid, a1, 0); err != nil {
		t.Fatal(err)
	}
	if a, _ = st.GetArticle(uid, a1); a.Read || a.SnoozedUntil != 0 {
		t.Fatalf("cancelled: read %v, snoozed %d", a.Read, a.SnoozedUntil)
	}
}
