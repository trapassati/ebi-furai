-- Where the user left an article, to take them back there on any device.
-- position: JSON written by the app (paragraph, offset in it, whether the
-- full text was shown); progress: how much of it was read, 1-99 (0 = no
-- place kept: never left halfway, or read to the end).
ALTER TABLE articles ADD COLUMN position TEXT NOT NULL DEFAULT '';
ALTER TABLE articles ADD COLUMN progress INTEGER NOT NULL DEFAULT 0;
