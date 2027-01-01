package update

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"time"
)

// SettingAuto is the setting that turns nightly updates on ("1").
const SettingAuto = "auto_update"

const (
	nightFrom = 3 // updates by themselves happen from 3:00…
	nightTo   = 5 // …to 5:00, in the server's time zone
	lookEvery = 10 * time.Minute
)

// Self updates this server when it runs as a Linux service. The server has
// no rights over its own program: it leaves an empty file, systemd sees it
// (packaging/ebi-furai-update.path) and runs the installer, which writes how
// it went in a file of its own.
type Self struct {
	checker *Checker
	auto    func() bool
	loc     *time.Location
	request string // the file to leave
	result  string // the file to read
}

// Result is how the last update went, as written by scripts/install.sh.
type Result struct {
	Status  string `json:"status"` // running, ok, failed (nothing changed) or rolledback
	Step    string `json:"step"`   // where it stopped: download, signature, checksum, older, copy, install, start
	Version string `json:"version"`
	From    string `json:"from"`
	At      int64  `json:"at"`
}

// NewSelf returns nil when the service was not installed with the updater:
// Docker, a build from source, or an installer older than 1.25.0.
func NewSelf(c *Checker, auto func() bool, loc *time.Location) *Self {
	s := &Self{checker: c, auto: auto, loc: loc, request: os.Getenv("UPDATE_REQUEST"), result: os.Getenv("UPDATE_RESULT")}
	if s.request == "" || s.result == "" {
		return nil
	}
	return s
}

// Request asks for the update. The file says nothing: the installer always
// takes the latest release.
func (s *Self) Request() error {
	f, err := os.OpenFile(s.request, os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// Requested tells whether a request still waits to be picked up.
func (s *Self) Requested() bool {
	_, err := os.Stat(s.request)
	return err == nil
}

// Result returns how the last update went (empty when there was none).
func (s *Self) Result() Result {
	var r Result
	f, err := os.Open(s.result)
	if err != nil {
		return r
	}
	defer f.Close()
	if err := json.NewDecoder(io.LimitReader(f, 4096)).Decode(&r); err != nil {
		return Result{}
	}
	return r
}

// Auto tells whether the server updates by itself.
func (s *Self) Auto() bool { return s.auto() }

// WillInstall tells whether that version is going to be installed at night:
// then nobody needs to be told that it is out. A version that did not start
// is not tried again.
func (s *Self) WillInstall(version string) bool {
	if s == nil || !s.auto() {
		return false
	}
	r := s.Result()
	return r.Status != "rolledback" || r.Version != version
}

// due tells whether to ask for the update now.
func (s *Self) due(now time.Time) bool {
	if h := now.In(s.loc).Hour(); h < nightFrom || h >= nightTo {
		return false
	}
	if !s.auto() || s.Requested() {
		return false
	}
	// One attempt a night: also a failed one restarts the server.
	if now.Sub(time.Unix(s.Result().At, 0)) < 12*time.Hour {
		return false
	}
	st := s.checker.Status()
	return st.Available && s.WillInstall(st.Latest)
}

// Run installs new versions at night, when that is on.
func (s *Self) Run(ctx context.Context) {
	if s == nil {
		return
	}
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if !s.due(time.Now()) {
			continue
		}
		// The last check may be hours old: the installer takes the latest.
		if st := s.checker.Refresh(ctx); !st.Available || !s.WillInstall(st.Latest) {
			continue
		}
		slog.Info("installing the new version", "version", s.checker.Status().Latest)
		if err := s.Request(); err != nil {
			slog.Error("update request failed", "err", err)
		}
	}
}
