ALTER TABLE users ADD COLUMN telegram_registered_at TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN calendar_digest_email INTEGER NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN calendar_digest_telegram INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN calendar_digest_mattermost INTEGER NOT NULL DEFAULT 1;
