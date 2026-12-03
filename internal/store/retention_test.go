package store

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/trapassati/ebi-furai/internal/db"
)

// The days chosen in the app win over RETENTION_DAYS; 0 keeps everything;
// starred articles stay whatever their age.
func TestRetention(t *testing.T) {
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	st := New(conn)
	if got := st.RetentionDays(90); got != 90 || st.RetentionChosen() {
		t.Fatalf("not chosen yet: got %d, chosen %v", got, st.RetentionChosen())
	}
	if err := st.SetRetentionDays(0); err != nil {
		t.Fatal(err)
	}
	if got := st.RetentionDays(90); got != 0 || !st.RetentionChosen() {
		t.Fatalf("forever: got %d", got)
	}
	if RetentionCutoff(0) != 0 {
		t.Fatal("forever must not have a cutoff")
	}
	if err := st.SetRetentionDays(30); err != nil {
		t.Fatal(err)
	}
	if got := st.RetentionDays(90); got != 30 {
		t.Fatalf("got %d, want 30", got)
	}

	res, _ := conn.Exec(`INSERT INTO users(username, password_hash, is_admin, created_at, lang) VALUES('u', 'x', 0, 0, 'it')`)
	uid, _ := res.LastInsertId()
	fid, err := st.CreateFeed(uid, "https://example.com/feed", "F", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -60).Unix()
	var list []NewArticle
	for i := range 3 {
		list = append(list, NewArticle{GUIDHash: fmt.Sprint("g", i), Title: fmt.Sprint("News ", i), URL: fmt.Sprint("https://example.com/", i), PublishedAt: old})
	}
	list = append(list, NewArticle{GUIDHash: "new", Title: "Fresh", URL: "https://example.com/new", PublishedAt: now()})
	if _, err := st.InsertArticles(fid, uid, false, list); err != nil {
		t.Fatal(err)
	}
	conn.Exec(`UPDATE articles SET fetched_at = ? WHERE guid_hash != 'new'`, old)
	conn.Exec(`UPDATE articles SET starred = 1 WHERE guid_hash = 'g0'`)

	total, kept, err := st.ArticleCounts()
	if err != nil || total != 4 || kept != 1 {
		t.Fatalf("counts: %d %d %v", total, kept, err)
	}
	n, err := st.Cleanup(RetentionCutoff(st.RetentionDays(90)))
	if err != nil || n != 2 {
		t.Fatalf("deleted %d, want 2 (%v)", n, err)
	}
	if total, _, _ = st.ArticleCounts(); total != 2 {
		t.Fatalf("left %d, want 2", total)
	}
}
