ALTER TABLE users ADD COLUMN calendar_digest_birthdays INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN calendar_digest_holidays INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN calendar_digest_vacations INTEGER NOT NULL DEFAULT 0;
