-- Department-specific duty shift time and independent sidebar widgets.
--
-- Calendar digest channels are off by default now. Rebuilding users changes
-- the column defaults; for existing users the old automatic defaults (1) are
-- reset to 0 unless the user already enabled a digest layer.

ALTER TABLE departments ADD COLUMN duty_shift_start TEXT NOT NULL DEFAULT '';
ALTER TABLE departments ADD COLUMN duty_shift_end TEXT NOT NULL DEFAULT '';

CREATE TABLE users_new (
    id INTEGER PRIMARY KEY,
    email TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    full_name TEXT NOT NULL,
    theme TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'active',
    first_name TEXT NOT NULL DEFAULT '',
    last_name TEXT NOT NULL DEFAULT '',
    middle_name TEXT NOT NULL DEFAULT '',
    city TEXT NOT NULL DEFAULT '',
    mobile_phone TEXT NOT NULL DEFAULT '',
    personal_email TEXT NOT NULL DEFAULT '',
    telegram_username TEXT NOT NULL DEFAULT '',
    birthday TEXT,
    show_birthday INTEGER NOT NULL DEFAULT 0,
    calendar_digest INTEGER NOT NULL DEFAULT 0,
    calendar_hidden_layers TEXT NOT NULL DEFAULT '',
    calendar_digest_birthdays INTEGER NOT NULL DEFAULT 0,
    calendar_digest_holidays INTEGER NOT NULL DEFAULT 0,
    calendar_digest_vacations INTEGER NOT NULL DEFAULT 0,
    telegram_chat_id TEXT NOT NULL DEFAULT '',
    telegram_registered_at TEXT NOT NULL DEFAULT '',
    calendar_digest_email INTEGER NOT NULL DEFAULT 0,
    calendar_digest_telegram INTEGER NOT NULL DEFAULT 0,
    calendar_digest_mattermost INTEGER NOT NULL DEFAULT 0,
    avatar_image TEXT NOT NULL DEFAULT '',
    sidebar_widgets_enabled INTEGER NOT NULL DEFAULT 1
);

INSERT INTO users_new (
    id,
    email,
    password_hash,
    full_name,
    theme,
    status,
    first_name,
    last_name,
    middle_name,
    city,
    mobile_phone,
    personal_email,
    telegram_username,
    birthday,
    show_birthday,
    calendar_digest,
    calendar_hidden_layers,
    calendar_digest_birthdays,
    calendar_digest_holidays,
    calendar_digest_vacations,
    telegram_chat_id,
    telegram_registered_at,
    calendar_digest_email,
    calendar_digest_telegram,
    calendar_digest_mattermost,
    avatar_image,
    sidebar_widgets_enabled
)
SELECT
    id,
    email,
    password_hash,
    full_name,
    theme,
    status,
    first_name,
    last_name,
    middle_name,
    city,
    mobile_phone,
    personal_email,
    telegram_username,
    birthday,
    show_birthday,
    calendar_digest,
    calendar_hidden_layers,
    calendar_digest_birthdays,
    calendar_digest_holidays,
    calendar_digest_vacations,
    telegram_chat_id,
    telegram_registered_at,
    CASE
        WHEN calendar_digest_birthdays = 1
          OR calendar_digest_holidays = 1
          OR calendar_digest_vacations = 1
        THEN calendar_digest_email
        ELSE 0
    END,
    calendar_digest_telegram,
    CASE
        WHEN calendar_digest_birthdays = 1
          OR calendar_digest_holidays = 1
          OR calendar_digest_vacations = 1
        THEN calendar_digest_mattermost
        ELSE 0
    END,
    avatar_image,
    1
FROM users;

DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
