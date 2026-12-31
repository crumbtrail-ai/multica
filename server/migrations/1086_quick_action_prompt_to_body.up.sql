-- What a quick action posts is a comment body, with or without an agent to read it.
ALTER TABLE quick_action RENAME COLUMN prompt TO body;
