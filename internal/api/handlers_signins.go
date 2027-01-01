package api

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/trapassati/ebi-furai/internal/auth"
	"github.com/trapassati/ebi-furai/internal/store"
)

// What happens at the sign-in, told to the user: in the app when an address
// is stopped, and also with a notification when it is serious (somebody has
// the password, or a new device got in).

// wrongPassword records a failed password. The devices that signed in before
// are left out: that is the user mistyping.
func (s *Server) wrongPassword(r *http.Request, uid int64, limits []auth.Limit) {
	if _, ok := s.knownDevice(r, uid); ok {
		return
	}
	stopped := 0
	if wait := s.limiter.Wait(limits...); wait > time.Hour {
		stopped = 24 * 60
	} else if wait > 0 {
		stopped = 15
	}
	if err := s.store.AddWrongPassword(uid, auth.Network(s.clientIP(r)), stopped); err != nil {
		slog.Error("sign-in event", "err", err)
	}
}

// passwordOnly is called when a sign-in with the right password ended
// without the right code.
func (s *Server) passwordOnly(t ticket) {
	notify, err := s.store.AddRightPassword(t.userID, t.ip, t.agent, t.tries)
	if err != nil {
		slog.Error("sign-in event", "err", err)
		return
	}
	slog.Warn("right password without the two-step code", "user", t.userID, "ip", t.ip)
	if notify {
		s.notifySignIn(t.userID, "Someone used your password, but not the right two-step code. If it wasn't you, change it now.")
	}
}

// newDevice records a sign-in from a device never seen before. first: the
// account had never been used.
func (s *Server) newDevice(r *http.Request, uid int64, deviceID string, first bool) {
	err := s.store.AddSignInEvent(uid, store.SignInEvent{Kind: store.SignInDevice, IP: auth.Network(s.clientIP(r)),
		UserAgent: r.UserAgent(), DeviceID: deviceID, Count: 1, Alert: !first})
	if err != nil {
		slog.Error("sign-in event", "err", err)
		return
	}
	if !first {
		s.notifySignIn(uid, "A new device signed in to your account. If it wasn't you, change the password now.")
	}
}

func (s *Server) notifySignIn(uid int64, text string) {
	if s.push == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := s.push.NotifySignIn(ctx, uid, text); err != nil {
			slog.Warn("sign-in notification", "user", uid, "err", err)
		}
	}()
}

func (s *Server) handleSignIns(w http.ResponseWriter, r *http.Request) {
	u := sessionFrom(r).User
	device, _ := s.knownDevice(r, u.ID)
	list, err := s.store.SignInEvents(u.ID, u.IsAdmin, device)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": list})
}

func (s *Server) handleSignInsSeen(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UpTo int64 `json:"up_to"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	u := sessionFrom(r).User
	device, _ := s.knownDevice(r, u.ID)
	if err := s.store.SeeSignInEvents(u.ID, u.IsAdmin, device, req.UpTo); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleSignInsMine: "It was me", about a sign-in left at the code.
func (s *Server) handleSignInsMine(w http.ResponseWriter, r *http.Request) {
	if err := s.store.HandleSignInCodes(userID(r)); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
