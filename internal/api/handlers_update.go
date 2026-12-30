package api

import (
	"log/slog"
	"net/http"

	"github.com/trapassati/ebi-furai/internal/update"
)

// SetUpdates gives the server the update checker (nil = turned off) and
// the way to install updates (nil = only by hand).
func (s *Server) SetUpdates(c *update.Checker, self *update.Self) { s.updates, s.selfUpdate = c, self }

// selfInfo is what the app shows about updating from there.
type selfInfo struct {
	Auto      bool          `json:"auto"`
	Requested bool          `json:"requested"` // the installer has not started yet
	Result    update.Result `json:"result"`
}

// handleUpdate tells the administrators whether a newer release is out.
// The app asks when it opens: the checker looks again if the last answer is old.
func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "available": false, "current": Release})
		return
	}
	st := s.updates.Refresh(r.Context())
	out := map[string]any{"enabled": true, "update": st, "available": st.Available}
	if u := s.selfUpdate; u != nil {
		out["self"] = selfInfo{Auto: u.Auto(), Requested: u.Requested(), Result: u.Result()}
	}
	writeJSON(w, http.StatusOK, out)
}

// handleInstallUpdate asks the installer for the latest release: the server
// restarts in a while, and the app follows with handleUpdate.
func (s *Server) handleInstallUpdate(w http.ResponseWriter, r *http.Request) {
	if s.selfUpdate == nil {
		writeError(w, http.StatusConflict, "this server cannot be updated from the app")
		return
	}
	if !s.updates.Status().Available {
		writeError(w, http.StatusConflict, "there is no new version to install")
		return
	}
	if err := s.selfUpdate.Request(); err != nil {
		serverError(w, err)
		return
	}
	slog.Info("update asked from the app", "by", userID(r), "version", s.updates.Status().Latest)
	writeJSON(w, http.StatusAccepted, map[string]any{"requested": true})
}

// handleSetAutoUpdate turns nightly updates on or off.
func (s *Server) handleSetAutoUpdate(w http.ResponseWriter, r *http.Request) {
	if s.selfUpdate == nil {
		writeError(w, http.StatusConflict, "this server cannot be updated from the app")
		return
	}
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
	if err := s.store.SetSetting(update.SettingAuto, v); err != nil {
		writeError(w, http.StatusInternalServerError, "setting not saved")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"auto": req.Enabled})
}
