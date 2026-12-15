package store

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/trapassati/ebi-furai/internal/db"
)

// The place left in an article comes back with it, only to its owner, and
// goes away once it is forgotten.
func TestPosition(t *testing.T) {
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
	if _, err := st.InsertArticles(fid, uid, false, []NewArticle{{GUIDHash: "g1", Title: "Long", URL: "https://example.com/a", PublishedAt: now()}}); err != nil {
		t.Fatal(err)
	}
	var aid int64
	conn.QueryRow(`SELECT id FROM articles WHERE feed_id = ?`, fid).Scan(&aid)

	if err := st.SetPosition(uid, aid, &Position{B: 7, O: 0.25, P: 0.4, Full: true}, 40); err != nil {
		t.Fatal(err)
	}
	a, err := st.GetArticle(uid, aid)
	if err != nil {
		t.Fatal(err)
	}
	if a.Progress != 40 || !strings.Contains(string(a.Position), `"b":7`) || !strings.Contains(string(a.Position), `"full":true`) {
		t.Fatalf("progress %d, position %s", a.Progress, a.Position)
	}
	list, _, err := st.ListArticles(Selection{UserID: uid, Kind: "all"}, ListOptions{Limit: 10})
	if err != nil || len(list) != 1 || list[0].Progress != 40 {
		t.Fatalf("list: %v %+v", err, list)
	}
	offline, err := st.GetArticles(uid, []int64{aid})
	if err != nil || len(offline) != 1 || len(offline[0].Position) == 0 {
		t.Fatalf("offline copy: %v %+v", err, offline)
	}
	if err := st.SetPosition(uid+1, aid, &Position{B: 1}, 10); err != ErrNotFound {
		t.Fatalf("someone else's article: %v", err)
	}
	// Above 99 it is capped: 100 would mean read to the end.
	st.SetPosition(uid, aid, &Position{B: 9}, 250)
	if a, _ = st.GetArticle(uid, aid); a.Progress != 99 {
		t.Fatalf("capped progress %d", a.Progress)
	}
	// Read to the end: forgotten.
	if err := st.SetPosition(uid, aid, &Position{B: 9}, 0); err != nil {
		t.Fatal(err)
	}
	if a, _ = st.GetArticle(uid, aid); a.Progress != 0 || a.Position != nil {
		t.Fatalf("forgotten: progress %d, position %s", a.Progress, a.Position)
	}
}
