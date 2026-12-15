package store

import (
	"errors"
	"strconv"
	"time"
)

// settingRetention holds how many days articles are kept, as chosen by an
// administrator in the app ("0" = forever). When it is not set, the
// RETENTION_DAYS of the environment applies.
const settingRetention = "retention_days"

// RetentionDays returns the days articles are kept (0 = forever), or
// fallback when no administrator has chosen yet.
func (s *Store) RetentionDays(fallback int) int {
	v, err := s.Setting(settingRetention)
	if err != nil {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// RetentionChosen reports whether an administrator chose the days in the app.
func (s *Store) RetentionChosen() bool {
	_, err := s.Setting(settingRetention)
	return err == nil
}

func (s *Store) SetRetentionDays(days int) error {
	if days < 0 {
		return errors.New("negative retention")
	}
	return s.SetSetting(settingRetention, strconv.Itoa(days))
}

// RetentionCutoff is the time before which articles are dropped: 0 (keep
// everything) when days is 0.
func RetentionCutoff(days int) int64 {
	if days <= 0 {
		return 0
	}
	return time.Now().AddDate(0, 0, -days).Unix()
}

// ArticleCounts tells how many articles are stored and how many of them are
// kept whatever their age (starred, saved for later and not read yet, or
// snoozed).
func (s *Store) ArticleCounts() (total, kept int64, err error) {
	err = s.DB.QueryRow(`SELECT COUNT(*), COALESCE(SUM(starred = 1 OR (saved = 1 AND read = 0) OR snoozed_until > 0), 0) FROM articles`).Scan(&total, &kept)
	return total, kept, err
}
