ALTER TABLE company_settings ADD COLUMN birthday_advance_enabled INTEGER NOT NULL DEFAULT 0;
ALTER TABLE company_settings ADD COLUMN birthday_advance_days INTEGER NOT NULL DEFAULT 1;
ALTER TABLE company_settings ADD COLUMN birthday_advance_every_day INTEGER NOT NULL DEFAULT 0;
ALTER TABLE company_settings ADD COLUMN vacation_reminder_days INTEGER NOT NULL DEFAULT 0;
ALTER TABLE company_settings ADD COLUMN vacation_reminder_every_day INTEGER NOT NULL DEFAULT 0;
ALTER TABLE company_settings ADD COLUMN last_vacation_digest_date TEXT NOT NULL DEFAULT '';
ALTER TABLE company_settings ADD COLUMN mattermost_url TEXT NOT NULL DEFAULT '';
ALTER TABLE company_settings ADD COLUMN mattermost_token_enc TEXT NOT NULL DEFAULT '';
