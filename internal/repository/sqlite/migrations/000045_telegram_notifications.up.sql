ALTER TABLE company_settings ADD COLUMN telegram_proxy_url TEXT NOT NULL DEFAULT '';
ALTER TABLE company_settings ADD COLUMN telegram_token_enc TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN telegram_chat_id TEXT NOT NULL DEFAULT '';
