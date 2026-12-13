DROP VIEW screenshots;
ALTER TABLE images DROP COLUMN source;
ALTER TABLE images RENAME TO screenshots;
