DROP TABLE IF EXISTS user_settings;

ALTER TABLE users ADD COLUMN calendar_digest INTEGER NOT NULL DEFAULT 0;

UPDATE users
SET theme = 'light'
WHERE theme NOT IN ('light', 'dark', 'mono', 'cyan', 'olive', 'peach');