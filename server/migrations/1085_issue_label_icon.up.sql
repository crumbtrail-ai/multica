-- An icon in front of a label. Empty means none.
ALTER TABLE issue_label ADD COLUMN IF NOT EXISTS icon TEXT NOT NULL DEFAULT '';
