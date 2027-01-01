package push

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/trapassati/ebi-furai/internal/config"
	"github.com/trapassati/ebi-furai/internal/i18n"
	"github.com/trapassati/ebi-furai/internal/netsafe"
	"github.com/trapassati/ebi-furai/internal/store"
)

const (
	settingVAPIDKey  = "vapid_private_key"
	settingPublicURL = "public_url"
	catchUp          = 30 * time.Minute // a slot missed (e.g. restart) is still sent within this window
	maxFailures      = 20               // subscriptions failing this many times in a row are dropped
)

// Service sends digest notifications.
type Service struct {
	store  *store.Store
	cfg    *config.Config
	vapid  *VAPID
	client *http.Client
}

// NewService loads the VAPID keys, generating them on first start.
func NewService(st *store.Store, cfg *config.Config) (*Service, error) {
	var v *VAPID
	priv, err := st.Setting(settingVAPIDKey)
	switch {
	case err == nil:
		v, err = LoadVAPID(priv)
	case errors.Is(err, store.ErrNotFound):
		v, priv, err = GenerateVAPID()
		if err == nil {
			err = st.SetSetting(settingVAPIDKey, priv)
			slog.Info("VAPID keys generated")
		}
	}
	if err != nil {
		return nil, fmt.Errorf("VAPID: %w", err)
	}
	return &Service{store: st, cfg: cfg, vapid: v, client: netsafe.NewClient(30 * time.Second)}, nil
}

func (s *Service) PublicKey() string { return s.vapid.PublicKey }

// RememberOrigin stores the public https address of the app, used as the
// VAPID contact ("sub") unless VAPID_SUBJECT is set.
func (s *Service) RememberOrigin(origin string) {
	if !strings.HasPrefix(origin, "https://") {
		return
	}
	if cur, _ := s.store.Setting(settingPublicURL); cur != origin {
		s.store.SetSetting(settingPublicURL, origin)
	}
}

func (s *Service) subject() string {
	if s.cfg.VAPIDSubject != "" {
		return s.cfg.VAPIDSubject
	}
	if u, err := s.store.Setting(settingPublicURL); err == nil && u != "" {
		return u
	}
	return "mailto:admin@example.com"
}

// payload is what the service worker receives.
type payload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Badge int    `json:"badge"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// digest builds the summary for a user; ok is false when nothing is unread.
func (s *Service) digest(userID int64) (payload, bool, error) {
	n, err := s.store.UnreadCount(userID)
	if err != nil || n == 0 {
		return payload{}, false, err
	}
	lang := s.store.UserLang(userID)
	body := i18n.T(lang, fmt.Sprintf("%d articles to read", n))
	if n == 1 {
		body = i18n.T(lang, "1 article to read")
	}
	top, err := s.store.TopUnreadFeeds(userID, 4)
	if err != nil {
		return payload{}, false, err
	}
	if len(top) > 0 {
		parts := []string{}
		for i, f := range top {
			if i == 3 {
				parts = append(parts, i18n.T(lang, "and more"))
				break
			}
			parts = append(parts, fmt.Sprintf("%s (%d)", f.Title, f.Unread))
		}
		body += "\n" + strings.Join(parts, ", ")
	}
	return payload{Title: s.cfg.AppName, Body: body, Badge: n, URL: "/#/list/unread", Tag: "digest"}, true, nil
}

// SendResult summarizes a delivery to all devices of a user.
type SendResult struct {
	Sent   int `json:"sent"`
	Failed int `json:"failed"`
	Unread int `json:"unread"`
}

// SendDigest sends the current digest to every device of the user. With
// force, a notification is sent even when nothing is unread (test).
func (s *Service) SendDigest(ctx context.Context, userID int64, force bool) (SendResult, error) {
	p, ok, err := s.digest(userID)
	if err != nil {
		return SendResult{}, err
	}
	if !ok {
		if !force {
			return SendResult{}, nil
		}
		p = payload{Title: s.cfg.AppName, Body: i18n.T(s.store.UserLang(userID), "You've read everything, no articles waiting"), Badge: 0, URL: "/", Tag: "digest"}
	}
	res := SendResult{Unread: p.Badge}
	body, _ := json.Marshal(p)
	sent, failed, err := s.send(ctx, userID, body, "digest", 6*time.Hour)
	res.Sent, res.Failed = sent, failed
	return res, err
}

// send delivers a payload to every device of a user, dropping the
// subscriptions that are gone or keep failing.
func (s *Service) send(ctx context.Context, userID int64, body []byte, topic string, ttl time.Duration) (sent, failed int, err error) {
	subs, err := s.store.PushSubscriptions(userID)
	if err != nil {
		return 0, 0, err
	}
	msg := Message{Payload: body, TTL: ttl, Topic: topic, Urgency: "normal"}
	for _, sub := range subs {
		err := s.vapid.Send(ctx, s.client, Subscription{Endpoint: sub.Endpoint, P256dh: sub.P256dh, Auth: sub.Auth}, s.subject(), msg)
		var se *SendError
		switch {
		case err == nil:
			sent++
			s.store.PushResult(sub.ID, "")
		case errors.As(err, &se) && se.Gone():
			failed++
			s.store.DeletePushByID(sub.ID)
			slog.Info("push subscription gone, removed", "user", userID, "device", sub.Device)
		default:
			failed++
			s.store.PushResult(sub.ID, friendlyError(err))
			if sub.FailCount+1 >= maxFailures {
				s.store.DeletePushByID(sub.ID)
			}
			slog.Warn("push failed", "user", userID, "device", sub.Device, "err", err)
		}
	}
	return sent, failed, nil
}

const settingUpdateNotified = "update_notified"

// NotifyUpdate tells the administrators, on the devices where they turned
// notifications on, that a new version is out: once per version, also
// across restarts. It leaves the badge of the app icon alone. It returns
// how many devices got it.
func (s *Service) NotifyUpdate(ctx context.Context, version string) (int, error) {
	if done, _ := s.store.Setting(settingUpdateNotified); done == version {
		return 0, nil
	}
	// Marked first: a failing device must not get it again and again.
	if err := s.store.SetSetting(settingUpdateNotified, version); err != nil {
		return 0, err
	}
	users, err := s.store.ListUsers()
	if err != nil {
		return 0, err
	}
	total := 0
	for _, u := range users {
		if !u.IsAdmin || u.Disabled {
			continue
		}
		lang := s.store.UserLang(u.ID)
		body, _ := json.Marshal(map[string]string{
			"title": s.cfg.AppName,
			"body":  i18n.T(lang, fmt.Sprintf("Ebi Furai %s is available: tap to see what's new and how to update.", version)),
			"url":   "/#/update",
			"tag":   "update",
		})
		n, _, err := s.send(ctx, u.ID, body, "update", 72*time.Hour)
		if err != nil {
			slog.Warn("update notification", "user", u.ID, "err", err)
			continue
		}
		total += n
	}
	slog.Info("new version notified", "version", version, "devices", total)
	return total, nil
}

// NotifySignIn tells a user about a sign-in that may not be theirs (text in
// English), on the devices where notifications are on. It leaves the badge
// of the app icon alone.
func (s *Service) NotifySignIn(ctx context.Context, userID int64, text string) error {
	body, _ := json.Marshal(map[string]string{
		"title": s.cfg.AppName,
		"body":  i18n.T(s.store.UserLang(userID), text),
		"url":   "/#/signins",
		"tag":   "signin",
	})
	_, _, err := s.send(ctx, userID, body, "signin", 72*time.Hour)
	return err
}

// Run checks the digest schedules every minute until ctx is cancelled.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		s.tick(ctx, time.Now().In(s.cfg.Location))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) tick(ctx context.Context, now time.Time) {
	woken, werr := s.store.WakeSnoozed(now.Unix())
	if werr != nil {
		slog.Error("snoozed articles", "err", werr)
	}
	users, err := s.store.DigestUsers()
	if err != nil {
		slog.Error("digest users", "err", err)
		return
	}
	s.snoozedBack(ctx, woken, users, now)
	for _, u := range users {
		if !u.Settings.Enabled {
			continue
		}
		key, hhmm := DueSlot(u.Settings.Times, u.Settings.LastSlot, now)
		if key == "" {
			continue
		}
		// Mark first: a slot is handled once, even if it is skipped.
		if err := s.store.MarkSlot(u.UserID, key); err != nil {
			slog.Error("mark slot", "err", err)
			continue
		}
		if u.Settings.QuietEnabled && InQuiet(hhmm, u.Settings.QuietStart, u.Settings.QuietEnd) {
			continue
		}
		sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		res, err := s.SendDigest(sctx, u.UserID, false)
		cancel()
		if err != nil {
			slog.Error("digest", "user", u.UserID, "err", err)
		} else if res.Sent+res.Failed > 0 {
			slog.Info("digest sent", "user", u.UserID, "slot", hhmm, "unread", res.Unread, "sent", res.Sent, "failed", res.Failed)
			// The digest told about everything waiting: the alert starts
			// counting again and waits its gap.
			if u.Settings.ThresholdEnabled {
				s.store.MarkAlerted(u.UserID, now.Unix())
				u.Settings.ThresholdLast = now.Unix()
			}
		}
	}
	for _, u := range users {
		if u.Settings.ThresholdEnabled {
			s.checkThreshold(ctx, u, now)
		}
	}
}

// snoozedBack tells each user, with one notification, that articles they
// snoozed are back. Not during their quiet hours: the articles are back in
// the lists all the same.
func (s *Service) snoozedBack(ctx context.Context, woken []store.Woken, users []store.DigestUser, now time.Time) {
	if len(woken) == 0 {
		return
	}
	byUser := map[int64][]string{}
	var order []int64
	for _, w := range woken {
		if _, ok := byUser[w.UserID]; !ok {
			order = append(order, w.UserID)
		}
		byUser[w.UserID] = append(byUser[w.UserID], w.Title)
	}
	settings := map[int64]*store.NotifySettings{}
	for _, u := range users {
		settings[u.UserID] = u.Settings
	}
	hhmm := now.Format("15:04")
	for _, uid := range order {
		if st := settings[uid]; st != nil && st.QuietEnabled && InQuiet(hhmm, st.QuietStart, st.QuietEnd) {
			continue
		}
		titles := byUser[uid]
		lang := s.store.UserLang(uid)
		title := i18n.T(lang, "A snoozed article is back")
		if len(titles) > 1 {
			title = i18n.T(lang, "Snoozed articles are back")
		}
		lines := titles
		if len(lines) > 3 {
			lines = append(append([]string{}, titles[:3]...), i18n.T(lang, "and more"))
		}
		unread, err := s.store.UnreadCount(uid)
		if err != nil {
			slog.Error("unread count", "err", err)
			continue
		}
		body, _ := json.Marshal(payload{Title: title, Body: strings.Join(lines, "\n"), Badge: unread, URL: "/#/list/unread", Tag: "snoozed"})
		sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		sent, failed, err := s.send(sctx, uid, body, "snoozed", 12*time.Hour)
		cancel()
		if err != nil {
			slog.Error("snoozed back", "user", uid, "err", err)
			continue
		}
		if sent+failed > 0 {
			slog.Info("snoozed articles back", "user", uid, "n", len(titles), "sent", sent, "failed", failed)
		}
	}
}

// digestSoon is how close a digest must be for the alert to leave the
// news to it, instead of sending two notifications in a row.
const digestSoon = 30 * time.Minute

// AlertDue reports whether the alert may go out now, apart from the count:
// the gap since the last one has passed, it is not quiet time and no digest
// is coming within digestSoon.
func AlertDue(st *store.NotifySettings, now time.Time) bool {
	gap := time.Duration(max(st.ThresholdGap, 1)) * time.Hour
	if st.ThresholdLast > 0 && now.Sub(time.Unix(st.ThresholdLast, 0)) < gap {
		return false
	}
	hhmm := now.Format("15:04")
	if st.QuietEnabled && InQuiet(hhmm, st.QuietStart, st.QuietEnd) {
		return false
	}
	if st.Enabled {
		cur := now.Hour()*60 + now.Minute()
		for _, t := range st.Times {
			m, ok := ParseHHMM(t)
			if !ok || (st.QuietEnabled && InQuiet(t, st.QuietStart, st.QuietEnd)) {
				continue
			}
			if d := (m - cur + 24*60) % (24 * 60); d > 0 && time.Duration(d)*time.Minute <= digestSoon {
				return false
			}
		}
	}
	return true
}

// checkThreshold sends the alert when enough new articles are waiting.
func (s *Service) checkThreshold(ctx context.Context, u store.DigestUser, now time.Time) {
	st := u.Settings
	if !AlertDue(st, now) {
		return
	}
	n, err := s.store.NewArticlesCount(u.UserID, st.NewAfter)
	if err != nil {
		slog.Error("new articles", "user", u.UserID, "err", err)
		return
	}
	if n < max(st.Threshold, 1) {
		return
	}
	p, err := s.alert(u.UserID, st.NewAfter, n)
	if err != nil {
		slog.Error("alert", "user", u.UserID, "err", err)
		return
	}
	// Marked first: a failing device must not get it every minute.
	if err := s.store.MarkAlerted(u.UserID, now.Unix()); err != nil {
		slog.Error("mark alerted", "err", err)
		return
	}
	body, _ := json.Marshal(p)
	sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	sent, failed, err := s.send(sctx, u.UserID, body, "digest", 6*time.Hour)
	cancel()
	if err != nil {
		slog.Error("alert", "user", u.UserID, "err", err)
		return
	}
	slog.Info("new articles alert sent", "user", u.UserID, "new", n, "sent", sent, "failed", failed)
}

// alert builds the notification for n new articles. The badge is the
// whole unread count, like the digest's; the tag is the digest's too, so
// one notification replaces the other.
func (s *Service) alert(userID, afterID int64, n int) (payload, error) {
	lang := s.store.UserLang(userID)
	body := i18n.T(lang, fmt.Sprintf("%d new articles since you last opened the app", n))
	top, err := s.store.TopNewFeeds(userID, afterID, 4)
	if err != nil {
		return payload{}, err
	}
	if len(top) > 0 {
		parts := []string{}
		for i, f := range top {
			if i == 3 {
				parts = append(parts, i18n.T(lang, "and more"))
				break
			}
			parts = append(parts, fmt.Sprintf("%s (%d)", f.Title, f.Unread))
		}
		body += "\n" + strings.Join(parts, ", ")
	}
	unread, err := s.store.UnreadCount(userID)
	if err != nil {
		return payload{}, err
	}
	return payload{Title: s.cfg.AppName, Body: body, Badge: unread, URL: "/#/list/unread", Tag: "digest"}, nil
}

// ---- schedule helpers ----

// ParseHHMM returns the minutes after midnight of "HH:MM".
func ParseHHMM(s string) (int, bool) {
	h, m, ok := strings.Cut(s, ":")
	if !ok || len(h) != 2 || len(m) != 2 {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, false
	}
	return hh*60 + mm, true
}

// DueSlot returns the latest slot of today that is due (its time passed
// less than catchUp ago) and differs from lastSlot. key is "YYYY-MM-DD HH:MM".
func DueSlot(times []string, lastSlot string, now time.Time) (key, hhmm string) {
	cur := now.Hour()*60 + now.Minute()
	sorted := slices.Clone(times)
	slices.Sort(sorted)
	for _, t := range slices.Backward(sorted) {
		m, ok := ParseHHMM(t)
		if !ok || m > cur || time.Duration(cur-m)*time.Minute >= catchUp {
			continue
		}
		k := now.Format("2006-01-02") + " " + t
		if k == lastSlot {
			return "", ""
		}
		return k, t
	}
	return "", ""
}

// InQuiet reports whether hhmm falls in the quiet window [start, end),
// which may cross midnight.
func InQuiet(hhmm, start, end string) bool {
	t, ok1 := ParseHHMM(hhmm)
	s, ok2 := ParseHHMM(start)
	e, ok3 := ParseHHMM(end)
	if !ok1 || !ok2 || !ok3 || s == e {
		return false
	}
	if s < e {
		return t >= s && t < e
	}
	return t >= s || t < e
}

// friendlyError is the message shown in the device list.
func friendlyError(err error) string {
	var se *SendError
	if errors.As(err, &se) {
		switch se.Status {
		case http.StatusForbidden, http.StatusUnauthorized:
			return fmt.Sprintf("the push service refused the message (HTTP %d %s)", se.Status, se.Body)
		case http.StatusTooManyRequests:
			return "too many notifications, try again later"
		}
		return fmt.Sprintf("the push service answered HTTP %d %s", se.Status, se.Body)
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "the push service did not respond in time"
	}
	return "push service unreachable"
}
