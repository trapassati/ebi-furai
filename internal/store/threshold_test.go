package store

import (
	"fmt"
	"path/filepath"
	"testing"

	"github.com/trapassati/ebi-furai/internal/db"
)

// The alert counts only the articles that arrived after the user last had
// the app open, and turning it on does not count those already waiting.
func TestNewArticlesForAlert(t *testing.T) {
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
	n := 0
	add := func(k int) {
		var list []NewArticle
		for range k {
			n++
			list = append(list, NewArticle{GUIDHash: fmt.Sprint("g", n), Title: fmt.Sprint("News ", n), URL: fmt.Sprint("https://example.com/", n), PublishedAt: now()})
		}
		if _, err := st.InsertArticles(fid, uid, false, list); err != nil {
			t.Fatal(err)
		}
	}
	settings := func() *NotifySettings {
		s, err := st.NotifySettings(uid)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	count := func() int {
		c, err := st.NewArticlesCount(uid, settings().NewAfter)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}

	add(5)
	s := settings()
	if s.ThresholdEnabled || s.Threshold != 25 || s.ThresholdGap != 3 {
		t.Fatalf("defaults %+v", s)
	}
	s.ThresholdEnabled, s.Threshold = true, 10
	if err := st.SaveNotifySettings(uid, s); err != nil {
		t.Fatal(err)
	}
	if c := count(); c != 0 {
		t.Fatalf("turning it on counts %d articles already waiting", c)
	}
	add(3)
	if c := count(); c != 3 {
		t.Fatalf("count %d, want 3", c)
	}
	// Saving again (another setting changed) keeps the count.
	s = settings()
	s.ThresholdGap = 6
	st.SaveNotifySettings(uid, s)
	if c := count(); c != 3 {
		t.Fatalf("count after saving %d, want 3", c)
	}
	top, err := st.TopNewFeeds(uid, settings().NewAfter, 4)
	if err != nil || len(top) != 1 || top[0].Unread != 3 {
		t.Fatalf("top %v %v", top, err)
	}
	// Read ones do not count.
	conn.Exec(`UPDATE articles SET read = 1 WHERE id = (SELECT MAX(id) FROM articles)`)
	if c := count(); c != 2 {
		t.Fatalf("count with one read %d, want 2", c)
	}
	// Opening the app starts again.
	if err := st.MarkSeen(uid); err != nil {
		t.Fatal(err)
	}
	if c := count(); c != 0 {
		t.Fatalf("count after opening %d", c)
	}
	add(2)
	if err := st.MarkAlerted(uid, 1234); err != nil {
		t.Fatal(err)
	}
	if s := settings(); s.ThresholdLast != 1234 || count() != 0 {
		t.Fatalf("after the alert %+v, count %d", s, count())
	}
	users, err := st.DigestUsers()
	if err != nil || len(users) != 0 {
		t.Fatalf("users without devices: %v %v", users, err)
	}
}
