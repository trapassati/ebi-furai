package push

import (
	"testing"
	"time"

	"github.com/trapassati/ebi-furai/internal/store"
)

func TestDueSlot(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Rome")
	at := func(h, m int) time.Time { return time.Date(2026, 11, 14, h, m, 0, 0, loc) }
	times := []string{"20:00", "08:00", "13:00"}
	cases := []struct {
		now  time.Time
		last string
		want string
	}{
		{at(7, 59), "", ""},
		{at(8, 0), "", "2026-11-14 08:00"},
		{at(8, 10), "2026-11-14 08:00", ""},
		{at(8, 29), "2026-11-13 20:00", "2026-11-14 08:00"},
		{at(8, 30), "", ""}, // missed for more than the catch-up window
		{at(13, 5), "2026-11-14 08:00", "2026-11-14 13:00"},
		{at(23, 0), "", ""},
	}
	for _, c := range cases {
		if got, _ := DueSlot(times, c.last, c.now); got != c.want {
			t.Errorf("DueSlot(%s, %q) = %q, want %q", c.now.Format("15:04"), c.last, got, c.want)
		}
	}
}

func TestInQuiet(t *testing.T) {
	cases := []struct {
		t, s, e string
		want    bool
	}{
		{"23:00", "22:00", "07:00", true},
		{"06:59", "22:00", "07:00", true},
		{"07:00", "22:00", "07:00", false},
		{"13:00", "22:00", "07:00", false},
		{"13:30", "13:00", "14:00", true},
		{"14:00", "13:00", "14:00", false},
		{"10:00", "10:00", "10:00", false},
	}
	for _, c := range cases {
		if got := InQuiet(c.t, c.s, c.e); got != c.want {
			t.Errorf("InQuiet(%s, %s-%s) = %v", c.t, c.s, c.e, got)
		}
	}
}

func TestAlertDue(t *testing.T) {
	at := func(hhmm string) time.Time {
		v, _ := time.Parse("2006-01-02 15:04", "2026-11-28 "+hhmm)
		return v
	}
	base := func() *store.NotifySettings {
		return &store.NotifySettings{ThresholdEnabled: true, Threshold: 25, ThresholdGap: 3,
			Times: []string{"08:00", "20:00"}, QuietStart: "22:00", QuietEnd: "07:00"}
	}
	cases := []struct {
		name string
		edit func(*store.NotifySettings)
		now  string
		want bool
	}{
		{"free", nil, "15:00", true},
		{"digest in 20 minutes", func(s *store.NotifySettings) { s.Enabled = true }, "19:40", false},
		{"digest in 40 minutes", func(s *store.NotifySettings) { s.Enabled = true }, "19:20", true},
		{"digest off", nil, "19:40", true},
		{"digest just passed", func(s *store.NotifySettings) { s.Enabled = true }, "20:05", true},
		{"quiet", func(s *store.NotifySettings) { s.QuietEnabled = true }, "23:00", false},
		{"digest in quiet hours does not count", func(s *store.NotifySettings) {
			s.Enabled, s.QuietEnabled, s.Times = true, true, []string{"22:10"}
		}, "21:45", true},
		{"gap not passed", func(s *store.NotifySettings) { s.ThresholdLast = at("13:00").Unix() }, "15:00", false},
		{"gap passed", func(s *store.NotifySettings) { s.ThresholdLast = at("12:00").Unix() }, "15:00", true},
		{"digest just after midnight", func(s *store.NotifySettings) { s.Enabled, s.Times = true, []string{"00:10"} }, "23:50", false},
	}
	for _, c := range cases {
		s := base()
		if c.edit != nil {
			c.edit(s)
		}
		if got := AlertDue(s, at(c.now)); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}
