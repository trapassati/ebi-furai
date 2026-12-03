package api

import (
	"net/http"
	"os"

	"github.com/trapassati/ebi-furai/internal/store"
)

// storageInfo is what Settings → Backup shows about the stored articles.
type storageInfo struct {
	RetentionDays int   `json:"retention_days"` // 0 = forever
	DefaultDays   int   `json:"default_days"`   // RETENTION_DAYS, used until chosen here
	Chosen        bool  `json:"chosen"`
	DBBytes       int64 `json:"db_bytes"`
	Articles      int64 `json:"articles"`
	Kept          int64 `json:"kept"` // starred or saved for later: never deleted
	Deleted       int64 `json:"deleted,omitempty"`
}

func (s *Server) storageInfo() (storageInfo, error) {
	out := storageInfo{
		RetentionDays: s.store.RetentionDays(s.cfg.RetentionDays),
		DefaultDays:   s.cfg.RetentionDays,
		Chosen:        s.store.RetentionChosen(),
	}
	for _, p := range []string{s.cfg.DBPath(), s.cfg.DBPath() + "-wal"} {
		if fi, err := os.Stat(p); err == nil {
			out.DBBytes += fi.Size()
		}
	}
	var err error
	out.Articles, out.Kept, err = s.store.ArticleCounts()
	return out, err
}

func (s *Server) handleStorage(w http.ResponseWriter, r *http.Request) {
	out, err := s.storageInfo()
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// handleSetRetention changes how long articles are kept, for every user
// (admin). Articles older than that go at once, not at the next cleanup.
func (s *Server) handleSetRetention(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Days int `json:"retention_days"`
	}
	if !readJSON(w, r, &req) {
		return
	}
	if req.Days != 0 && (req.Days < 7 || req.Days > 3650) {
		writeError(w, http.StatusBadRequest, "articles are kept from 7 to 3650 days, or forever")
		return
	}
	if err := s.store.SetRetentionDays(req.Days); err != nil {
		serverError(w, err)
		return
	}
	var deleted int64
	if cutoff := store.RetentionCutoff(req.Days); cutoff > 0 {
		n, err := s.store.Cleanup(cutoff)
		if err != nil {
			serverError(w, err)
			return
		}
		deleted = n
	}
	out, err := s.storageInfo()
	if err != nil {
		serverError(w, err)
		return
	}
	out.Deleted = deleted
	writeJSON(w, http.StatusOK, out)
}
