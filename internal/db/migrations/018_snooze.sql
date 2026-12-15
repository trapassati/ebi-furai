-- "Remind me later": a snoozed article counts as read and stays out of
-- the lists until snoozed_until (unix time), then comes back unread at the
-- top. published_orig keeps its real date once published_at is moved to
-- the time it came back (0 = never moved).
ALTER TABLE articles ADD COLUMN snoozed_until INTEGER NOT NULL DEFAULT 0;
ALTER TABLE articles ADD COLUMN published_orig INTEGER NOT NULL DEFAULT 0;
CREATE INDEX articles_snoozed ON articles(snoozed_until) WHERE snoozed_until > 0;
