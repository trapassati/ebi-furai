-- The order of the feeds inside their folder (or outside any), chosen by
-- hand. 0: no place chosen. Those come after the others, by name, so a
-- folder nobody has reordered stays in alphabetical order.
ALTER TABLE feeds ADD COLUMN position INTEGER NOT NULL DEFAULT 0;
