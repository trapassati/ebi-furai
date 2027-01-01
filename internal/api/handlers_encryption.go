package api

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/trapassati/ebi-furai/internal/backup"
)

// Encryption of the copies on WebDAV. The phrase is sealed in the database
// like the other secrets (the server needs it every day), and shown again
// only to an administrator who confirms with the password.

const (
	settingCopiesPhrase   = "copies_phrase"
	settingCopiesPrevious = "copies_phrase_previous" // JSON list, until no copy uses them
	settingCopiesSince    = "copies_phrase_since"    // when encryption was last set or stopped
)

const minPhrase = 12

func (s *Server) previousPhrases() ([]string, error) {
	v, err := s.store.SecretSetting(settingCopiesPrevious)
	if err != nil || v == "" {
		return nil, err
	}
	var list []string
	err = json.Unmarshal([]byte(v), &list)
	return list, err
}

// copiesCrypt is the backup manager's provider of the encryption. An error
// stops the copies: they must never go out readable by mistake.
func (s *Server) copiesCrypt() (backup.Crypt, error) {
	s.cryptMu.Lock()
	defer s.cryptMu.Unlock()
	c := backup.Crypt{Done: s.forgetPreviousPhrases}
	var err error
	if c.Phrase, err = s.store.SecretSetting(settingCopiesPhrase); err != nil {
		return c, err
	}
	if c.Previous, err = s.previousPhrases(); err != nil {
		return c, err
	}
	if v, err := s.store.Setting(settingCopiesSince); err == nil {
		n, _ := strconv.ParseInt(v, 10, 64)
		c.Since = time.Unix(n, 0)
	}
	return c, nil
}

// forgetPreviousPhrases runs when every copy uses the phrase, unless it was
// changed again meanwhile.
func (s *Server) forgetPreviousPhrases(phrase string) {
	s.cryptMu.Lock()
	defer s.cryptMu.Unlock()
	if cur, err := s.store.SecretSetting(settingCopiesPhrase); err == nil && cur == phrase {
		s.store.DeleteSetting(settingCopiesPrevious)
	}
}

// setCopiesPhrase changes the phrase (empty: copies no longer encrypted),
// remembering the one before: copies there may still use it.
func (s *Server) setCopiesPhrase(phrase string) error {
	s.cryptMu.Lock()
	defer s.cryptMu.Unlock()
	cur, err := s.store.SecretSetting(settingCopiesPhrase)
	if err != nil {
		return err
	}
	previous, err := s.previousPhrases()
	if err != nil {
		return err
	}
	if cur != "" && cur != phrase && !slices.Contains(previous, cur) {
		list, err := json.Marshal(append(previous, cur))
		if err != nil {
			return err
		}
		if err := s.store.SetSecretSetting(settingCopiesPrevious, string(list)); err != nil {
			return err
		}
	}
	if err := s.store.SetSetting(settingCopiesSince, strconv.FormatInt(time.Now().Unix(), 10)); err != nil {
		return err
	}
	return s.store.SetSecretSetting(settingCopiesPhrase, phrase)
}

type encryptionRequest struct {
	Phrase  string `json:"phrase"`
	Current string `json:"current"` // the administrator's own password
}

// handleEncryptCopies sets or changes the phrase, then encrypts the copies,
// the ones already there too.
func (s *Server) handleEncryptCopies(w http.ResponseWriter, r *http.Request) {
	var req encryptionRequest
	if !readJSON(w, r, &req) {
		return
	}
	if s.backups == nil || !s.webdavInfo(r.Context()).Configured {
		writeError(w, http.StatusConflict, "no WebDAV folder is set")
		return
	}
	phrase := strings.TrimSpace(req.Phrase)
	if utf8.RuneCountInString(phrase) < minPhrase {
		writeError(w, http.StatusBadRequest, "the secret phrase needs at least 12 characters")
		return
	}
	if !s.checkPassword(w, r, req.Current) {
		return
	}
	if err := s.setCopiesPhrase(phrase); err != nil {
		serverError(w, err)
		return
	}
	s.backups.ResetRemote()
	s.syncBackupsSoon()
	writeJSON(w, http.StatusOK, s.webdavInfo(r.Context()))
}

// handleShowPhrase shows the phrase again.
func (s *Server) handleShowPhrase(w http.ResponseWriter, r *http.Request) {
	var req encryptionRequest
	if !readJSON(w, r, &req) {
		return
	}
	if !s.checkPassword(w, r, req.Current) {
		return
	}
	phrase, err := s.store.SecretSetting(settingCopiesPhrase)
	if err != nil {
		serverError(w, err)
		return
	}
	if phrase == "" {
		writeError(w, http.StatusConflict, "the copies are not encrypted")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"phrase": phrase})
}

// handleStopEncrypting: from now on the copies are readable. The encrypted
// ones stay as they are until the rotation removes them.
func (s *Server) handleStopEncrypting(w http.ResponseWriter, r *http.Request) {
	var req encryptionRequest
	if !readJSON(w, r, &req) {
		return
	}
	if !s.checkPassword(w, r, req.Current) {
		return
	}
	if err := s.setCopiesPhrase(""); err != nil {
		serverError(w, err)
		return
	}
	if s.backups != nil {
		s.backups.ResetRemote()
		if s.webdavInfo(r.Context()).Configured {
			s.syncBackupsSoon()
		}
	}
	writeJSON(w, http.StatusOK, s.webdavInfo(r.Context()))
}
