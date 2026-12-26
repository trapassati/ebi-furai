package api

import (
	"net/http"

	"github.com/trapassati/ebi-furai/internal/update"
)

// SetUpdates gives the server the update checker (nil = turned off).
func (s *Server) SetUpdates(c *update.Checker) { s.updates = c }

// handleUpdate tells the administrators whether a newer release is out.
// The app asks when it opens: the checker looks again if the last answer is old.
func (s *Server) handleUpdate(w http.ResponseWriter, r *http.Request) {
	if s.updates == nil {
		writeJSON(w, http.StatusOK, map[string]any{"enabled": false, "available": false, "current": Release})
		return
	}
	st := s.updates.Refresh(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"enabled": true, "update": st, "available": st.Available})
}
