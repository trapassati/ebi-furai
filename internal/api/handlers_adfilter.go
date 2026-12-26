package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/trapassati/ebi-furai/internal/adblock"
	"github.com/trapassati/ebi-furai/internal/i18n"
)

// adStatus is the filter's status with its last error in the language of
// the request: one "host: message" per list that failed, joined by "; ".
func adStatus(r *http.Request, st adblock.Status) adblock.Status {
	if st.Error == "" {
		return st
	}
	lang := i18n.FromRequest(r)
	parts := strings.Split(st.Error, "; ")
	for i, p := range parts {
		if host, msg, ok := strings.Cut(p, ": "); ok {
			parts[i] = host + ": " + i18n.T(lang, msg)
		}
	}
	st.Error = strings.Join(parts, "; ")
	return st
}

func (s *Server) handleAdFilterStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, adStatus(r, s.ads.Status()))
}

// handleAdFilterSet turns the filter on or off for every user (admin).
func (s *Server) handleAdFilterSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	v := "0"
	if req.Enabled {
		v = "1"
	}
	if err := s.store.SetSetting("ad_filter", v); err != nil {
		writeError(w, http.StatusInternalServerError, "setting not saved")
		return
	}
	s.adOn.Store(req.Enabled)
	writeJSON(w, http.StatusOK, adStatus(r, s.ads.Status()))
}

// handleAdFilterUpdate downloads the lists now (admin).
func (s *Server) handleAdFilterUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 80*time.Second)
	defer cancel()
	err := s.ads.Update(ctx)
	st := s.ads.Status()
	if err != nil && st.Rules == 0 {
		msg := err.Error()
		if st.Error != "" {
			msg = adStatus(r, st).Error
		}
		// Not 502: Cloudflare would replace the message with its own page.
		writeError(w, http.StatusUnprocessableEntity, "lists not downloaded: "+msg)
		return
	}
	writeJSON(w, http.StatusOK, adStatus(r, st))
}
