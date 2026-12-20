ALTER TABLE company_settings ADD COLUMN telegram_bot_name TEXT NOT NULL DEFAULT '';
ALTER TABLE company_settings ADD COLUMN telegram_code_ttl_minutes INTEGER NOT NULL DEFAULT 15;

CREATE TABLE telegram_registration_codes (
    user_id INTEGER PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    code_hash TEXT NOT NULL UNIQUE,
    expires_at INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_telegram_registration_codes_expires
    ON telegram_registration_codes (expires_at);
