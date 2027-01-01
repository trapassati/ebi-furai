package store

// The kinds of sign-in events.
const (
	SignInPassword = "password" // wrong passwords
	SignInCode     = "code"     // the right password, without the right two-step code
	SignInDevice   = "device"   // a new device signed in
)

const (
	signInKeep  = 30 * 86400
	signInGroup = 86400 // wrong passwords of one address within a day go together
	signInMax   = 300   // rows of wrong passwords kept for an account
)

// SignInEvent is something that happened at the sign-in of an account.
type SignInEvent struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	DeviceID  string `json:"-"`
	// Wrong passwords, or wrong codes (0 when none was typed).
	Count int `json:"count"`
	// Minutes the address was kept out for.
	Stopped int   `json:"stopped"`
	Alert   bool  `json:"alert"`
	New     bool  `json:"new"` // an alert this user has not seen yet
	Handled bool  `json:"handled"`
	FirstAt int64 `json:"first_at"`
	LastAt  int64 `json:"last_at"`
}

// account is how user_id is stored: NULL for a username that does not exist.
func account(userID int64) any {
	if userID == 0 {
		return nil
	}
	return userID
}

// AddWrongPassword counts a wrong password from ip on an account (0 = no
// such user). When stopped is not zero the address (or the account) has just
// reached its limit: everything that address tried becomes an alert.
func (s *Store) AddWrongPassword(userID int64, ip string, stopped int) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := now()
	res, err := tx.Exec(`UPDATE signin_events SET count = count + 1, last_at = ? WHERE id = (
		SELECT id FROM signin_events WHERE user_id IS ? AND kind = 'password' AND ip = ? AND seen = 0 AND last_at > ?
		ORDER BY id DESC LIMIT 1)`, t, account(userID), ip, t-signInGroup)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := tx.Exec(`INSERT INTO signin_events(user_id, kind, ip, first_at, last_at) VALUES(?, 'password', ?, ?, ?)`,
			account(userID), ip, t, t); err != nil {
			return err
		}
		// Many addresses cannot fill the database.
		if _, err := tx.Exec(`DELETE FROM signin_events WHERE id IN (SELECT id FROM signin_events
			WHERE user_id IS ? AND kind = 'password' ORDER BY id DESC LIMIT -1 OFFSET ?)`, account(userID), signInMax); err != nil {
			return err
		}
	}
	if stopped > 0 {
		if _, err := tx.Exec(`UPDATE signin_events SET alert = 1, stopped = max(stopped, ?)
			WHERE ip = ? AND kind = 'password' AND seen = 0 AND last_at > ?`, stopped, ip, t-signInGroup); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// AddRightPassword records a sign-in with the right password that ended
// without the right code, after tries wrong ones. It returns whether to
// notify the user: once a day for an address, and once an hour in all.
func (s *Store) AddRightPassword(userID int64, ip, ua string, tries int) (bool, error) {
	t := now()
	var recent int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM signin_events WHERE user_id = ? AND kind = 'code' AND handled = 0 AND last_at > ?`,
		userID, t-3600).Scan(&recent); err != nil {
		return false, err
	}
	res, err := s.DB.Exec(`UPDATE signin_events SET count = count + ?, last_at = ? WHERE id = (
		SELECT id FROM signin_events WHERE user_id = ? AND kind = 'code' AND ip = ? AND seen = 0 AND handled = 0 AND last_at > ?
		ORDER BY id DESC LIMIT 1)`, tries, t, userID, ip, t-signInGroup)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		return false, nil
	}
	err = s.AddSignInEvent(userID, SignInEvent{Kind: SignInCode, IP: ip, UserAgent: ua, Count: tries, Alert: true})
	return recent == 0, err
}

// AddSignInEvent records an event of another kind.
func (s *Store) AddSignInEvent(userID int64, e SignInEvent) error {
	t := now()
	_, err := s.DB.Exec(`INSERT INTO signin_events(user_id, kind, ip, user_agent, device_id, count, alert, first_at, last_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, userID, e.Kind, e.IP, truncate(e.UserAgent, 200), e.DeviceID, e.Count, e.Alert, t, t)
	return err
}

// SignInEvents lists the last 30 days of an account, the latest first; with
// unknown, also the attempts on usernames that do not exist. What the device
// asking did itself is never new to it.
func (s *Store) SignInEvents(userID int64, unknown bool, deviceID string) ([]SignInEvent, error) {
	rows, err := s.DB.Query(`SELECT id, kind, ip, user_agent, count, stopped, alert,
		alert = 1 AND seen = 0 AND (device_id = '' OR device_id <> ?), handled, first_at, last_at
		FROM signin_events WHERE (user_id = ? OR (? AND user_id IS NULL)) AND last_at > ?
		ORDER BY last_at DESC, id DESC LIMIT 200`, deviceID, userID, unknown, now()-signInKeep)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []SignInEvent{}
	for rows.Next() {
		var e SignInEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.IP, &e.UserAgent, &e.Count, &e.Stopped, &e.Alert, &e.New, &e.Handled, &e.FirstAt, &e.LastAt); err != nil {
			return nil, err
		}
		list = append(list, e)
	}
	return list, rows.Err()
}

// SeeSignInEvents marks the events up to an id as seen. Not the arrival of the
// device asking: a stranger who gets in cannot hide it from the others.
func (s *Store) SeeSignInEvents(userID int64, unknown bool, deviceID string, upTo int64) error {
	_, err := s.DB.Exec(`UPDATE signin_events SET seen = 1
		WHERE id <= ? AND seen = 0 AND (user_id = ? OR (? AND user_id IS NULL))
		AND (device_id = '' OR device_id <> ?)`, upTo, userID, unknown, deviceID)
	return err
}

// HandleSignInCodes closes the warnings that somebody knows the password:
// it was changed, or it was the user.
func (s *Store) HandleSignInCodes(userID int64) error {
	_, err := s.DB.Exec(`UPDATE signin_events SET handled = 1, seen = 1 WHERE user_id = ? AND kind = 'code' AND handled = 0`, userID)
	return err
}

// FirstSignIn tells whether the account was never used: nobody to alert
// about its first device.
func (s *Store) FirstSignIn(userID int64) bool {
	var n int
	err := s.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM sessions WHERE user_id = ?1)
		+ (SELECT COUNT(*) FROM signin_events WHERE user_id = ?1 AND kind = 'device')`, userID).Scan(&n)
	return err == nil && n == 0
}

// PurgeSignInEvents forgets what is older than 30 days.
func (s *Store) PurgeSignInEvents() error {
	_, err := s.DB.Exec(`DELETE FROM signin_events WHERE last_at <= ?`, now()-signInKeep)
	return err
}
