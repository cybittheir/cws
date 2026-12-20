DROP INDEX IF EXISTS idx_telegram_registration_codes_expires;
DROP TABLE telegram_registration_codes;
ALTER TABLE company_settings DROP COLUMN telegram_code_ttl_minutes;
ALTER TABLE company_settings DROP COLUMN telegram_bot_name;
