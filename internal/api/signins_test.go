package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/trapassati/ebi-furai/internal/auth"
	"github.com/trapassati/ebi-furai/internal/store"
)

// signIns is what the app sees with the cookies given.
func signIns(t *testing.T, s *Server, u *store.User, cookies ...*http.Cookie) []store.SignInEvent {
	t.Helper()
	r := httptest.NewRequest("GET", "/api/me/signins", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	r = r.WithContext(context.WithValue(r.Context(), ctxSession, &store.Session{User: u}))
	w := httptest.NewRecorder()
	s.handleSignIns(w, r)
	var out struct{ Events []store.SignInEvent }
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	return out.Events
}

func TestSignInEventsPasswords(t *testing.T) {
	s, h, u := signInServer(t)
	const ip = "203.0.113.77"
	for range 9 {
		signIn(h, ip, "ann", "wrong")
	}
	l := signIns(t, s, u)
	if len(l) != 1 || l[0].Count != 9 || l[0].New || l[0].IP != ip {
		t.Fatalf("before the limit: %+v", l)
	}
	signIn(h, ip, "ann", "wrong")
	signIn(h, ip, "ann", "wrong") // refused, not counted
	if l = signIns(t, s, u); len(l) != 1 || l[0].Count != 10 || !l[0].New || l[0].Stopped != 15 {
		t.Fatalf("at the limit: %+v", l)
	}
	// Unknown usernames: administrators see them, the others do not.
	signIn(h, "203.0.113.78", "root", "wrong")
	if n := len(signIns(t, s, u)); n != 2 {
		t.Fatalf("an administrator sees %d events", n)
	}
	other := *u
	other.IsAdmin = false
	if n := len(signIns(t, s, &other)); n != 1 {
		t.Fatalf("a user sees %d events", n)
	}
	// Once seen, what comes next is another event.
	if err := s.store.SeeSignInEvents(u.ID, true, "", 100); err != nil {
		t.Fatal(err)
	}
	s.limiter = auth.NewLoginLimiter()
	signIn(h, ip, "ann", "wrong")
	if l = signIns(t, s, u); len(l) != 3 || l[0].Count != 1 || l[0].New {
		t.Fatalf("after it was seen: %+v", l)
	}
}

func TestSignInEventsDevices(t *testing.T) {
	s, h, u := signInServer(t)
	first := deviceOf(signIn(h, "192.0.2.1", "ann", testPassword))
	if l := signIns(t, s, u, first); len(l) != 1 || l[0].Alert {
		t.Fatalf("the first device of an account is not an alert: %+v", l)
	}
	signIn(h, "192.0.2.1", "ann", "wrong", first)
	if n := len(signIns(t, s, u, first)); n != 1 {
		t.Fatal("the user mistyping was recorded")
	}
	second := deviceOf(signIn(h, "192.0.2.2", "ann", testPassword))
	if l := signIns(t, s, u, first); len(l) != 2 || !l[0].New || l[0].Kind != store.SignInDevice {
		t.Fatalf("the first device is not told about the second: %+v", l)
	}
	if l := signIns(t, s, u, second); l[0].New {
		t.Fatal("the second device is told about itself")
	}
	// The new device cannot hide its arrival.
	id, _ := s.knownDevice(withCookie(second), u.ID)
	s.store.SeeSignInEvents(u.ID, true, id, 100)
	if l := signIns(t, s, u, first); !l[0].New {
		t.Fatal("the second device hid its own arrival")
	}
	if w := signIn(h, "192.0.2.9", "ann", testPassword, second); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if n := len(signIns(t, s, u, first)); n != 2 {
		t.Fatal("a known device counts as new")
	}
}

func withCookie(c *http.Cookie) *http.Request {
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.AddCookie(c)
	return r
}

func TestSignInEventsCode(t *testing.T) {
	s, _, u := signInServer(t)
	ticketOf := func(ip string) ticket { return ticket{userID: u.ID, ip: ip} }

	// Mistyped, then right: nothing to tell, not even for a page left open.
	s.tickets.put(ticketOf("192.0.2.1"), time.Minute, s.passwordOnly)
	tok := s.tickets.put(ticketOf("192.0.2.1"), time.Minute, s.passwordOnly)
	s.tickets.fail(tok, s.passwordOnly)
	s.tickets.done(tok)
	if len(s.tickets.entries) != 0 || len(signIns(t, s, u)) != 0 {
		t.Fatal("the user mistyping the code is an alert")
	}

	// Five wrong codes: told at once.
	tok = s.tickets.put(ticketOf("192.0.2.2"), time.Minute, s.passwordOnly)
	for range 5 {
		s.tickets.fail(tok, s.passwordOnly)
	}
	l := signIns(t, s, u)
	if len(l) != 1 || l[0].Kind != store.SignInCode || l[0].Count != 5 || !l[0].New {
		t.Fatalf("five wrong codes: %+v", l)
	}

	// No code at all: told when the ticket expires, in the same row.
	s.tickets.put(ticketOf("192.0.2.2"), time.Millisecond, s.passwordOnly)
	s.tickets.put(ticket{userID: u.ID, ip: "192.0.2.3", known: true}, time.Millisecond, s.passwordOnly)
	time.Sleep(200 * time.Millisecond)
	if l = signIns(t, s, u); len(l) != 1 || l[0].Count != 5 {
		t.Fatalf("no code: %+v", l)
	}

	// One notification, not one for every try.
	if notify, err := s.store.AddRightPassword(u.ID, "192.0.2.4", "", 0); err != nil || notify {
		t.Fatalf("notified again within the hour (%v)", err)
	}

	// A new password closes them.
	s.tickets.put(ticketOf("192.0.2.5"), 50*time.Millisecond, s.passwordOnly)
	s.tickets.forget(u.ID)
	if err := s.store.SetPassword(u.ID, "x"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	for _, e := range signIns(t, s, u) {
		if !e.Handled || e.New {
			t.Fatalf("still open after the password changed: %+v", e)
		}
	}
}
