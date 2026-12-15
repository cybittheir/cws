ALTER TABLE company_settings
ADD COLUMN birthday_digest_weekends INTEGER NOT NULL DEFAULT 0;

ALTER TABLE company_settings
ADD COLUMN daily_digest_time TEXT NOT NULL DEFAULT '09:00';

ALTER TABLE company_settings
ADD COLUMN last_birthday_digest_date TEXT NOT NULL DEFAULT '';
