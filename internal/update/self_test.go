package update

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSelf(t *testing.T) {
	dir := t.TempDir()
	c := New("1.1.0", "")
	auto := true
	on := func() bool { return auto }
	if NewSelf(c, on, time.UTC) != nil {
		t.Fatal("a server without the updater offers to update itself")
	}
	if (*Self)(nil).WillInstall("1.2.0") {
		t.Fatal("a server without the updater installs by itself")
	}
	t.Setenv("UPDATE_REQUEST", filepath.Join(dir, "request"))
	t.Setenv("UPDATE_RESULT", filepath.Join(dir, "result.json"))
	s := NewSelf(c, on, time.UTC)
	night := time.Date(2026, 12, 30, 3, 30, 0, 0, time.UTC)
	if s.due(night) {
		t.Fatal("due without a new version")
	}
	c.status.Latest, c.status.Available = "1.2.0", true
	if !s.due(night) {
		t.Fatal("not due at night")
	}
	if s.due(night.Add(6 * time.Hour)) {
		t.Fatal("due during the day")
	}
	auto = false
	if s.due(night) || s.WillInstall("1.2.0") {
		t.Fatal("due while it is off")
	}
	auto = true

	write := func(status, version string, at time.Time) {
		os.WriteFile(s.result, fmt.Appendf(nil, `{"status":%q,"step":"start","version":%q,"from":"1.1.0","at":%d}`, status, version, at.Unix()), 0o600)
	}
	write("failed", "", night.Add(-time.Hour))
	if s.due(night) {
		t.Fatal("tried twice in a night")
	}
	write("failed", "", night.Add(-24*time.Hour))
	if !s.due(night) {
		t.Fatal("a failed download is not tried again the night after")
	}
	write("rolledback", "1.2.0", night.Add(-24*time.Hour))
	if s.due(night) || s.WillInstall("1.2.0") {
		t.Fatal("a version that did not start is tried again")
	}
	if !s.WillInstall("1.2.1") {
		t.Fatal("the version after a bad one is skipped")
	}
	write("ok", "1.1.0", night.Add(-24*time.Hour))
	if err := s.Request(); err != nil || !s.Requested() {
		t.Fatal("no request", err)
	}
	if s.due(night) {
		t.Fatal("asked twice")
	}
}
