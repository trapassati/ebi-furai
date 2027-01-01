package api

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/trapassati/ebi-furai/internal/auth"
)

// Protection of the sign-in against guessing. Strangers are held to a limit
// for their address and one for the account they try. A browser that signed
// in before keeps a "known device" cookie and has a count of its own: who
// tries passwords from elsewhere cannot lock the owner out.

const (
	deviceCookie = "rd_device"
	deviceTTL    = 400 * 24 * time.Hour // the longest browsers accept
)

func (s *Server) deviceMAC(payload string) (string, error) {
	key, err := s.deviceKey()
	if err != nil {
		return "", err
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte("device:" + payload))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)), nil
}

// knownDevice returns the id of the device if it signed in as uid before.
func (s *Server) knownDevice(r *http.Request, uid int64) (string, bool) {
	c, err := r.Cookie(deviceCookie)
	if err != nil || uid == 0 {
		return "", false
	}
	// user id "." random id "." signature
	i := strings.LastIndexByte(c.Value, '.')
	if i < 0 || !strings.HasPrefix(c.Value, strconv.FormatInt(uid, 10)+".") {
		return "", false
	}
	want, err := s.deviceMAC(c.Value[:i])
	if err != nil || !hmac.Equal([]byte(want), []byte(c.Value[i+1:])) {
		return "", false
	}
	return c.Value[:i], true
}

// rememberDevice marks the browser as known to uid, if it is not yet: then it
// returns the new id.
func (s *Server) rememberDevice(w http.ResponseWriter, r *http.Request, uid int64) string {
	if _, ok := s.knownDevice(r, uid); ok {
		return ""
	}
	payload := strconv.FormatInt(uid, 10) + "." + auth.RandomToken(16)
	mac, err := s.deviceMAC(payload)
	if err != nil {
		slog.Error("device key", "err", err)
		return ""
	}
	http.SetCookie(w, &http.Cookie{
		Name: deviceCookie, Value: payload + "." + mac, Path: "/api", MaxAge: int(deviceTTL.Seconds()),
		HttpOnly: true, Secure: s.secure(r), SameSite: http.SameSiteLaxMode,
	})
	return payload
}

// signInLimits are the limits for an attempt on account (a username or
// another key); uid is 0 when there is no such user.
func (s *Server) signInLimits(r *http.Request, uid int64, account string) []auth.Limit {
	if id, ok := s.knownDevice(r, uid); ok {
		return []auth.Limit{{Key: "device:" + id, Max: 10}}
	}
	return []auth.Limit{auth.ByIP("web", s.clientIP(r)), auth.ByUser(account)}
}

// try starts an attempt. When there were too many it writes the answer
// itself and returns nil.
func (s *Server) try(w http.ResponseWriter, limits ...auth.Limit) *auth.Attempt {
	a, wait := s.limiter.Try(limits...)
	if a == nil {
		setRetryAfter(w, wait)
		msg := "too many attempts, try again in a few minutes"
		if wait > time.Hour {
			msg = "too many attempts from this address, try again tomorrow"
		}
		writeError(w, http.StatusTooManyRequests, msg)
	}
	return a
}

func setRetryAfter(w http.ResponseWriter, wait time.Duration) {
	w.Header().Set("Retry-After", strconv.Itoa(int(wait/time.Second)+1))
}

// logFailure leaves a trace in the server log. The username is there only
// if it exists: people type passwords in the wrong field.
func (s *Server) logFailure(r *http.Request, what, user string) {
	slog.Warn("sign-in failed", "what", what, "user", user, "ip", s.clientIP(r))
}
