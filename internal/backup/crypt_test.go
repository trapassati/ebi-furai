package backup

import (
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	xwebdav "golang.org/x/net/webdav"

	"github.com/trapassati/ebi-furai/internal/db"
	"github.com/trapassati/ebi-furai/internal/webdav"
)

func gz(text string) []byte {
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	zw.Write([]byte(text))
	zw.Close()
	return b.Bytes()
}

// cryptSetup is a manager with two backups (1 and 2 March) and a WebDAV
// folder with readable copies: the one of 1 March, one of 28 February that
// is only there, and one that is damaged.
type cryptSetup struct {
	t     *testing.T
	m     *Manager
	fs    xwebdav.FileSystem
	c     *webdav.Client
	crypt Crypt
	done  []string
}

const (
	day1    = "ebi-furai-2026-03-01-120000.db.gz"
	day2    = "ebi-furai-2026-03-02-120000.db.gz"
	only    = "ebi-furai-2026-02-28-120000.db.gz"
	damaged = "ebi-furai-2026-02-27-120000.db.gz"
)

func newCryptSetup(t *testing.T) *cryptSetup {
	old := workFactor
	workFactor = 10
	t.Cleanup(func() { workFactor = old })
	srv, fs := davServer(t)
	dir := t.TempDir()
	conn, err := db.Open(filepath.Join(dir, "reader.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	s := &cryptSetup{t: t, fs: fs, m: NewManager(conn, filepath.Join(dir, "backups"), 7, 4, time.UTC)}
	os.MkdirAll(s.m.Dir(), 0o700)
	os.WriteFile(filepath.Join(s.m.Dir(), day1), gz("one"), 0o600)
	os.WriteFile(filepath.Join(s.m.Dir(), day2), gz("two"), 0o600)
	s.c, _ = webdav.New(srv.URL+"/dav/bk/", "ebi", "secret")
	if err := s.c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.put(day1, gz("one"))
	s.put(only, gz("zero"))
	s.put(damaged, []byte("not gzip"))
	s.put("notes.txt", []byte("mine"))
	s.m.SetRemote(func() (Remote, error) { return s.c, nil })
	s.m.SetCrypt(func() (Crypt, error) {
		c := s.crypt
		c.Done = func(p string) { s.done = append(s.done, p) }
		return c, nil
	})
	return s
}

func (s *cryptSetup) put(name string, data []byte) {
	f, err := s.fs.OpenFile(context.Background(), "/dav/bk/"+name, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		s.t.Fatal(err)
	}
	f.Write(data)
	f.Close()
}

func (s *cryptSetup) names() []string {
	n, err := s.c.List(context.Background())
	if err != nil {
		s.t.Fatal(err)
	}
	slices.Sort(n)
	return n
}

// text opens a copy of the folder with the phrase.
func (s *cryptSetup) text(name, phrase string) (string, error) {
	body, err := s.c.Download(context.Background(), name)
	if err != nil {
		return "", err
	}
	defer body.Close()
	r, err := Open(body, phrase)
	if err != nil {
		return "", err
	}
	zr, err := gzip.NewReader(r)
	if err != nil {
		return "", err
	}
	b, err := io.ReadAll(zr)
	return string(b), err
}

func (s *cryptSetup) want(names ...string) {
	s.t.Helper()
	if got := s.names(); !slices.Equal(got, names) {
		s.t.Fatalf("folder:\n got %v\nwant %v", got, names)
	}
}

func (s *cryptSetup) opensWith(phrase string, texts map[string]string) {
	s.t.Helper()
	for n, want := range texts {
		if got, err := s.text(n+".age", phrase); err != nil || got != want {
			s.t.Fatalf("%s: %q %v, want %q", n, got, err, want)
		}
	}
}

// Turning encryption on replaces the readable copies too, also those that
// are only there; one that is damaged is left alone.
func TestEncryptCopies(t *testing.T) {
	s := newCryptSetup(t)
	ctx := context.Background()
	s.crypt = Crypt{Phrase: "first phrase", Since: time.Now()}
	if err := s.m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	s.want(damaged, only+".age", day1+".age", day2+".age", "notes.txt")
	all := map[string]string{only: "zero", day1: "one", day2: "two"}
	s.opensWith("first phrase", all)
	if _, err := s.text(day1+".age", "another phrase"); !errors.Is(err, ErrWrongPhrase) {
		t.Fatalf("wrong phrase: %v", err)
	}
	if _, err := s.text(day1+".age", ""); !errors.Is(err, ErrPhraseNeeded) {
		t.Fatalf("no phrase: %v", err)
	}
	if st := s.m.RemoteStatus(); st.Count != 4 || st.LastError != "" {
		t.Fatalf("status %+v", st)
	}

	// Another phrase: everything is encrypted again with it.
	s.crypt = Crypt{Phrase: "second phrase", Previous: []string{"first phrase"}, Since: time.Now()}
	if err := s.m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	s.opensWith("second phrase", all)
	if !slices.Equal(s.done, []string{"second phrase"}) {
		t.Fatalf("done %v", s.done)
	}

	// Stopping: the encrypted ones stay, a new backup goes readable.
	s.crypt = Crypt{Previous: []string{"second phrase"}, Since: time.Now()}
	day3 := "ebi-furai-2026-03-03-120000.db.gz"
	os.WriteFile(filepath.Join(s.m.Dir(), day3), gz("three"), 0o600)
	if err := s.m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	s.want(damaged, only+".age", day1+".age", day2+".age", day3, "notes.txt")
	if left, _ := os.ReadDir(s.m.Dir()); len(left) != 3 {
		t.Fatalf("temporary files left: %v", left)
	}
}

// After restoring a backup from before the phrase was set (or changed), the
// copies stop instead of going out readable or with the old phrase.
func TestEncryptionNotUndoneByRestore(t *testing.T) {
	s := newCryptSetup(t)
	ctx := context.Background()
	s.crypt = Crypt{Phrase: "first phrase", Since: time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}
	if err := s.m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	before := s.names()
	day3 := "ebi-furai-2026-03-03-120000.db.gz"
	os.WriteFile(filepath.Join(s.m.Dir(), day3), gz("three"), 0o600)

	s.crypt = Crypt{}
	if err := s.m.Sync(ctx); !errors.Is(err, ErrCopiesSealed) {
		t.Fatalf("no phrase: %v", err)
	}
	s.crypt = Crypt{Phrase: "older phrase", Since: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	if err := s.m.Sync(ctx); !errors.Is(err, ErrCopiesOtherPhrase) {
		t.Fatalf("older phrase: %v", err)
	}
	s.want(before...)

	// Entering the phrase again goes on.
	s.crypt = Crypt{Phrase: "first phrase", Previous: []string{"older phrase"}, Since: time.Now()}
	if err := s.m.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	s.opensWith("first phrase", map[string]string{day3: "three", day1: "one"})
}

// A readable copy is not deleted when its encrypted one cannot be sent, and
// settings that cannot be read never mean "not encrypted".
func TestEncryptionFailures(t *testing.T) {
	s := newCryptSetup(t)
	ctx := context.Background()
	before := s.names()
	s.m.SetCrypt(func() (Crypt, error) { return Crypt{}, errors.New("unreadable secret") })
	if err := s.m.Sync(ctx); err == nil || !strings.Contains(s.m.RemoteStatus().LastError, "unreadable") {
		t.Fatalf("unreadable phrase: %v", err)
	}
	s.want(before...)
	s.m.SetRemote(func() (Remote, error) { return noUpload{s.c}, nil })
	s.m.SetCrypt(func() (Crypt, error) { return Crypt{Phrase: "first phrase"}, nil })
	if err := s.m.Sync(ctx); err == nil {
		t.Fatal("a failed upload is not reported")
	}
	s.want(before...)
}

type noUpload struct{ *webdav.Client }

func (noUpload) Upload(context.Context, string, string) error {
	return errors.New("the server is full")
}

// A cut or altered encrypted file is damaged, not a crash or a good backup.
func TestOpenDamaged(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.age")
	old := workFactor
	workFactor = 10
	defer func() { workFactor = old }()
	if err := seal(file, bytes.NewReader(bytes.Repeat([]byte("data"), 50000)), "a phrase"); err != nil {
		t.Fatal(err)
	}
	whole, _ := os.ReadFile(file)
	flipped := bytes.Clone(whole)
	flipped[len(flipped)-100] ^= 1
	for what, data := range map[string][]byte{"cut": whole[:len(whole)/2], "altered": flipped} {
		r, err := Open(bytes.NewReader(data), "a phrase")
		if err == nil {
			_, err = io.ReadAll(r)
		}
		if !errors.Is(err, db.ErrDamaged) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
