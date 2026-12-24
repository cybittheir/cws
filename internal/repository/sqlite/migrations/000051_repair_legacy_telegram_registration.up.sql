-- Existing manual chat IDs saved before bot registration was introduced must
-- remain connected after upgrading: mark them as registered once.
UPDATE users
SET telegram_registered_at = CURRENT_TIMESTAMP
WHERE trim(coalesce(telegram_chat_id, '')) <> ''
  AND trim(coalesce(telegram_registered_at, '')) = '';
