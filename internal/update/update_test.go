package update

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.2.0", "1.1.0", true},
		{"1.10.0", "1.9.3", true},
		{"2.0.0", "1.99.99", true},
		{"1.1.0", "1.1.0", false},
		{"1.0.9", "1.1.0", false},
		{"1.2.0", "dev", false},
		{"garbage", "1.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestCheck(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); ua != "Ebi-Furai/1.1.0" && ua != "Ebi-Furai/dev" {
			t.Errorf("user agent %q", r.Header.Get("User-Agent"))
		}
		w.Write([]byte(`{"tag_name":"v1.2.0","html_url":"https://example.org/r","published_at":"2026-11-21T10:00:00Z",
			"body":"- New thing\r\n- Fixed thing\r\n\r\n### Install\r\nDocker: ..."}`))
	}))
	defer srv.Close()
	c := New("1.1.0", srv.URL)
	if err := c.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	st := c.Status()
	if !st.Available || st.Latest != "1.2.0" || st.Notes != "- New thing\n- Fixed thing" || st.URL != "https://example.org/r" {
		t.Fatalf("status %+v", st)
	}
	tagged := New("v1.1.0", srv.URL) // built with the name of the tag
	tagged.Check(context.Background())
	if st := tagged.Status(); !st.Available || st.Current != "1.1.0" {
		t.Fatalf("status %+v", st)
	}
	dev := New("dev", srv.URL)
	dev.Check(context.Background())
	if dev.Status().Available {
		t.Fatal("a build from source is told about updates")
	}
}

// Opening the app asks GitHub at most every 5 minutes, also when it fails.
func TestRefresh(t *testing.T) {
	asked, code := 0, http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		w.WriteHeader(code)
		w.Write([]byte(`{"tag_name":"v1.2.0"}`))
	}))
	defer srv.Close()
	c := New("1.1.0", srv.URL)
	closed, cancel := context.WithCancel(context.Background())
	cancel() // the app was closed meanwhile: the check goes on
	for range 3 {
		if st := c.Refresh(closed); !st.Available || st.Latest != "1.2.0" {
			t.Fatalf("status %+v", st)
		}
	}
	if asked != 1 {
		t.Fatalf("asked %d times", asked)
	}
	code = http.StatusForbidden
	c.asked = time.Now().Add(-6 * time.Minute)
	for range 2 {
		if st := c.Refresh(context.Background()); !st.Available {
			t.Fatal("a failed check forgot the new release")
		}
	}
	if asked != 2 {
		t.Fatalf("asked %d times after a failure", asked)
	}
}
