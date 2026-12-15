-- Podcasts: the audio file of an episode (the feed's enclosure), its type
-- and length in seconds (0 = unknown), to play it in the reader.
ALTER TABLE articles ADD COLUMN audio_url TEXT NOT NULL DEFAULT '';
ALTER TABLE articles ADD COLUMN audio_type TEXT NOT NULL DEFAULT '';
ALTER TABLE articles ADD COLUMN audio_duration INTEGER NOT NULL DEFAULT 0;
