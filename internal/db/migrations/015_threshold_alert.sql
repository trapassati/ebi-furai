-- Alert when new articles pile up: sent when at least `threshold` articles
-- arrived since the user last opened the app (articles with id > new_after),
-- at most once every `threshold_gap` hours. Off by default.
ALTER TABLE notify_settings ADD COLUMN threshold_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE notify_settings ADD COLUMN threshold INTEGER NOT NULL DEFAULT 25;
ALTER TABLE notify_settings ADD COLUMN threshold_gap INTEGER NOT NULL DEFAULT 3;
ALTER TABLE notify_settings ADD COLUMN new_after INTEGER NOT NULL DEFAULT 0;
ALTER TABLE notify_settings ADD COLUMN threshold_last INTEGER NOT NULL DEFAULT 0;
