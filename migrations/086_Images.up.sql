ALTER TABLE screenshots RENAME TO images;

-- Existing screenshots originate from osu
ALTER TABLE images ADD COLUMN source smallint NOT NULL DEFAULT 1;

CREATE VIEW screenshots AS
SELECT id, user_id, created_at, hidden
FROM images;
