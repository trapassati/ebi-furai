package api

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/trapassati/ebi-furai/internal/auth"
)

// checkPassword asks the current password again before a sensitive change
// (rate limited like the login, so a stolen session cannot guess it, but
// apart from it: strangers cannot use up the attempts). It writes the error
// response itself and returns false on failure.
func (s *Server) checkPassword(w http.ResponseWriter, r *http.Request, password string) bool {
	uid := userID(r)
	hash, err := s.store.PasswordHash(uid)
	if err != nil {
		storeError(w, err)
		return false
	}
	attempt := s.try(w, auth.Limit{Key: "password:" + strconv.FormatInt(uid, 10), Max: 10})
	if attempt == nil {
		return false
	}
	if ok, _ := auth.VerifyPassword(password, hash); !ok {
		s.logFailure(r, "password again", sessionFrom(r).User.Username)
		writeError(w, http.StatusBadRequest, "the current password is not correct")
		return false
	}
	attempt.Release()
	return true
}

// ---- login, second step ----

// ticketStore holds the logins waiting for the code: a ticket lasts five
// minutes and allows five wrong codes. One that ends without the right code,
// from a device not seen before, is told to the user (see passwordOnly): not
// at the first wrong code, which may be the user mistyping.
type ticketStore struct {
	mu      sync.Mutex
	entries map[string]*ticket
}

type ticket struct {
	userID int64
	tries  int
	ip     string
	agent  string
	known  bool // a device that signed in before
	timer  *time.Timer
}

const ticketTTL = 5 * time.Minute

func (s *Server) newTicket(r *http.Request, uid int64) string {
	_, known := s.knownDevice(r, uid)
	return s.tickets.put(ticket{userID: uid, ip: auth.Network(s.clientIP(r)), agent: r.UserAgent(), known: known}, ticketTTL, s.passwordOnly)
}

// put stores a login; lost is called if it ends without the right code.
func (t *ticketStore) put(e ticket, ttl time.Duration, lost func(ticket)) string {
	tok := auth.RandomToken(24)
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.entries == nil {
		t.entries = map[string]*ticket{}
	}
	e.timer = time.AfterFunc(ttl, func() { t.end(tok, lost) })
	t.entries[tok] = &e
	return tok
}

func (t *ticketStore) user(tok string) (int64, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	e, ok := t.entries[tok]
	if !ok {
		return 0, false
	}
	return e.userID, true
}

// end removes a login that did not get the right code.
func (t *ticketStore) end(tok string, lost func(ticket)) {
	t.mu.Lock()
	e, ok := t.entries[tok]
	if ok {
		e.timer.Stop()
		delete(t.entries, tok)
	}
	t.mu.Unlock()
	if ok && !e.known {
		lost(*e)
	}
}

// fail counts a wrong code; after five the ticket is gone.
func (t *ticketStore) fail(tok string, lost func(ticket)) {
	t.mu.Lock()
	over := false
	if e, ok := t.entries[tok]; ok {
		e.tries++
		over = e.tries >= 5
	}
	t.mu.Unlock()
	if over {
		t.end(tok, lost)
	}
}

// done closes a login that succeeded, and the ones left halfway by the same
// user from the same address (the page reloaded, the password typed again).
func (t *ticketStore) done(tok string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	d, ok := t.entries[tok]
	if !ok {
		return
	}
	for k, e := range t.entries {
		if e.userID == d.userID && e.ip == d.ip {
			e.timer.Stop()
			delete(t.entries, k)
		}
	}
}

// forget drops the logins of a user halfway: the password has changed.
func (t *ticketStore) forget(userID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, e := range t.entries {
		if e.userID == userID {
			e.timer.Stop()
			delete(t.entries, k)
		}
	}
}

// verifyCode accepts a code of the authenticator app (once: the same code
// cannot be used twice) or a recovery code (consumed).
func (s *Server) verifyCode(uid int64, code string) (ok, recovery bool) {
	st, err := s.store.TOTP(uid)
	if err != nil || st.Secret == nil {
		return false, false
	}
	if step, ok := auth.VerifyTOTP(st.Secret, code, time.Now()); ok {
		return s.store.UseTOTPStep(uid, step), false
	}
	if rc := auth.NormalizeRecoveryCode(code); rc != "" && st.Enabled && s.store.UseRecoveryCode(uid, rc) {
		return true, true
	}
	return false, false
}

func (s *Server) handleLoginTOTP(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Ticket string `json:"ticket"`
		Code   string `json:"code"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	uid, ok := s.tickets.user(req.Ticket)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "sign-in expired: enter the password again", "restart": true})
		return
	}
	attempt := s.try(w, s.signInLimits(r, uid, "#totp:"+strconv.FormatInt(uid, 10))...)
	if attempt == nil {
		return
	}
	user, err := s.store.UserByID(uid)
	if err != nil || user.Disabled {
		writeError(w, http.StatusBadRequest, "invalid credentials")
		return
	}
	ok, _ = s.verifyCode(uid, req.Code)
	if !ok {
		s.logFailure(r, "two-step code", user.Username)
		s.tickets.fail(req.Ticket, s.passwordOnly)
		writeError(w, http.StatusBadRequest, "invalid code")
		return
	}
	s.tickets.done(req.Ticket)
	attempt.Release()
	s.startSession(w, r, user)
}

// ---- settings: two-step verification ----

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) || !s.checkPassword(w, r, req.Password) {
		return
	}
	uid := userID(r)
	if st, err := s.store.TOTP(uid); err != nil {
		serverError(w, err)
		return
	} else if st.Enabled {
		writeError(w, http.StatusConflict, "two-step verification is already on")
		return
	}
	secret := auth.NewTOTPSecret()
	if err := s.store.SetTOTPPending(uid, secret); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"secret": auth.TOTPSecretText(secret),
		"uri":    auth.TOTPURI(s.cfg.AppName, sessionFrom(r).User.Username, secret),
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Code string `json:"code"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	uid := userID(r)
	st, err := s.store.TOTP(uid)
	if err != nil {
		serverError(w, err)
		return
	}
	if st.Enabled || st.Secret == nil {
		writeError(w, http.StatusConflict, "start the setup again")
		return
	}
	attempt := s.try(w, auth.Limit{Key: "totp-setup:" + strconv.FormatInt(uid, 10), Max: 10})
	if attempt == nil {
		return
	}
	step, ok := auth.VerifyTOTP(st.Secret, req.Code, time.Now())
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid code: check the phone's clock and try again")
		return
	}
	attempt.Release()
	codes := auth.NewRecoveryCodes(10)
	if err := s.store.EnableTOTP(uid, step, codes); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) || !s.checkPassword(w, r, req.Password) {
		return
	}
	if err := s.store.DisableTOTP(userID(r)); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleRecoveryCodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if !readJSON(w, r, &req) || !s.checkPassword(w, r, req.Password) {
		return
	}
	uid := userID(r)
	if st, err := s.store.TOTP(uid); err != nil || !st.Enabled {
		writeError(w, http.StatusConflict, "two-step verification is not on")
		return
	}
	codes := auth.NewRecoveryCodes(10)
	if err := s.store.SetRecoveryCodes(uid, codes); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"recovery_codes": codes})
}

// handleAdminDisableTOTP is for a user who lost the phone and the codes.
func (s *Server) handleAdminDisableTOTP(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DisableTOTP(id); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- connected devices ----

func (s *Server) handleSessions(w http.ResponseWriter, r *http.Request) {
	current, _ := r.Context().Value(ctxToken).(string)
	list, err := s.store.Sessions(userID(r), current)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sessions": list})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteSessionByID(userID(r), id); err != nil {
		storeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleLogoutOthers(w http.ResponseWriter, r *http.Request) {
	current, _ := r.Context().Value(ctxToken).(string)
	if err := s.store.DeleteUserSessions(userID(r), current); err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
