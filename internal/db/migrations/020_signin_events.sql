-- What happened at the sign-in, kept 30 days and shown in Settings. Wrong
-- passwords from one address are counted in one row until its user has seen
-- it. user_id is NULL when the username tried does not exist.
--   kind     'password' wrong passwords; 'code' the right password, without
--            the right two-step code; 'device' a new device signed in
--   stopped  minutes the address was kept out for (0 = it was not)
--   alert    worth telling the user
--   handled  the user changed the password or said it was them ('code')
CREATE TABLE signin_events (
    id         INTEGER PRIMARY KEY,
    user_id    INTEGER REFERENCES users(id) ON DELETE CASCADE,
    kind       TEXT    NOT NULL,
    ip         TEXT    NOT NULL,
    user_agent TEXT    NOT NULL DEFAULT '',
    device_id  TEXT    NOT NULL DEFAULT '',
    count      INTEGER NOT NULL DEFAULT 1,
    stopped    INTEGER NOT NULL DEFAULT 0,
    alert      INTEGER NOT NULL DEFAULT 0,
    seen       INTEGER NOT NULL DEFAULT 0,
    handled    INTEGER NOT NULL DEFAULT 0,
    first_at   INTEGER NOT NULL,
    last_at    INTEGER NOT NULL
);
CREATE INDEX signin_events_user ON signin_events(user_id, last_at);
CREATE INDEX signin_events_ip ON signin_events(ip, last_at);
