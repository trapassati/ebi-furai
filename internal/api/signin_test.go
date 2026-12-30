package api

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/trapassati/ebi-furai/internal/auth"
	"github.com/trapassati/ebi-furai/internal/config"
	"github.com/trapassati/ebi-furai/internal/db"
	"github.com/trapassati/ebi-furai/internal/store"
)

const testPassword = "a-good-password"

func signInServer(t *testing.T) (*Server, http.Handler, *store.User) {
	t.Helper()
	conn, err := db.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	st := store.New(conn)
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("ann", hash, true)
	if err != nil {
		t.Fatal(err)
	}
	s := New(&config.Config{AppName: "Test"}, st, nil, nil, &Static{}, nil, nil, nil)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/login", s.handleLogin)
	mux.HandleFunc("/accounts/ClientLogin", s.grClientLogin)
	return s, mux, u
}

func signIn(h http.Handler, ip, user, pass string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"`+user+`","password":"`+pass+`"}`))
	r.Header.Set("Content-Type", "application/json")
	r.RemoteAddr = ip + ":1234"
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func deviceOf(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == deviceCookie {
			return c
		}
	}
	return nil
}

// Passwords tried from elsewhere stop there, and do not lock the owner out.
func TestSignInKnownDevice(t *testing.T) {
	_, h, _ := signInServer(t)
	const ip = "172.17.0.1" // everybody comes through the same proxy
	w := signIn(h, ip, "ann", testPassword)
	dev := deviceOf(w)
	if w.Code != 200 || dev == nil {
		t.Fatalf("sign-in: %d, device cookie %v", w.Code, dev)
	}
	for i := range 10 {
		if c := signIn(h, ip, "ann", "wrong").Code; c != 401 {
			t.Fatalf("wrong password %d: %d", i+1, c)
		}
	}
	w = signIn(h, ip, "ann", testPassword)
	if w.Code != 429 || w.Header().Get("Retry-After") == "" {
		t.Fatalf("a stranger after 10 failures: %d %v", w.Code, w.Header())
	}
	if c := signIn(h, ip, "ann", testPassword, dev).Code; c != 200 {
		t.Fatalf("the known device: %d", c)
	}

	forged := *dev
	forged.Value = dev.Value[:len(dev.Value)-2] + "xx"
	if c := signIn(h, ip, "ann", testPassword, &forged).Code; c != 429 {
		t.Fatalf("a forged device cookie: %d", c)
	}
	// The known device has a limit too.
	for range 10 {
		signIn(h, ip, "ann", "wrong", dev)
	}
	if c := signIn(h, ip, "ann", testPassword, dev).Code; c != 429 {
		t.Fatalf("the known device after 10 failures: %d", c)
	}
}

// The device of one user is a stranger for the others.
func TestSignInOtherUsersDevice(t *testing.T) {
	s, h, _ := signInServer(t)
	hash, _ := auth.HashPassword("another-password")
	if _, err := s.store.CreateUser("bob", hash, false); err != nil {
		t.Fatal(err)
	}
	dev := deviceOf(signIn(h, "10.0.0.1", "bob", "another-password"))
	for range 10 {
		signIn(h, "10.0.0.1", "ann", "wrong", dev)
	}
	if c := signIn(h, "10.0.0.1", "ann", testPassword, dev).Code; c != 429 {
		t.Fatalf("got %d", c)
	}
}

// Many addresses on one account are stopped, also when they all come at once.
func TestSignInManyAddresses(t *testing.T) {
	_, h, _ := signInServer(t)
	codes := make([]int, 40)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Go(func() { codes[i] = signIn(h, "198.51.100."+string(rune('1'+i%9)), "ann", "wrong").Code })
	}
	wg.Wait()
	tried := 0
	for _, c := range codes {
		if c == 401 {
			tried++
		}
	}
	if tried != 20 {
		t.Fatalf("%d passwords were checked, want 20", tried)
	}
}

// An app with a wrong password does not block the sign-in, and the right
// app password works whatever happened before.
func TestAppSignInApart(t *testing.T) {
	s, h, u := signInServer(t)
	secret := newAppPassword()
	if _, err := s.store.CreateAppPassword(u.ID, "Reeder", appPasswordHash(secret)); err != nil {
		t.Fatal(err)
	}
	app := func(pass string) int {
		r := httptest.NewRequest("POST", "/accounts/ClientLogin", strings.NewReader("Email=ann&Passwd="+pass))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.RemoteAddr = "10.0.0.1:1"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	for range 10 {
		if c := app("old"); c != 401 {
			t.Fatalf("wrong app password: %d", c)
		}
	}
	if c := app("old"); c != 429 {
		t.Fatalf("11th wrong app password: %d", c)
	}
	if c := app(secret); c != 200 {
		t.Fatalf("right app password: %d", c)
	}
	if c := signIn(h, "10.0.0.1", "ann", testPassword).Code; c != 200 {
		t.Fatalf("sign-in: %d", c)
	}
}
