CREATE TABLE calendar_settings (
    company_id INTEGER PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    week_start INTEGER NOT NULL DEFAULT 1 CHECK (week_start IN (0, 1)),
    show_weekends INTEGER NOT NULL DEFAULT 1,
    show_holidays INTEGER NOT NULL DEFAULT 1,
    show_birthdays INTEGER NOT NULL DEFAULT 1,
    show_events INTEGER NOT NULL DEFAULT 1,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by_user_id INTEGER REFERENCES users(id)
);

CREATE TABLE calendar_days (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    date TEXT NOT NULL
        CHECK (date GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    kind TEXT NOT NULL
        CHECK (kind IN ('public_holiday', 'mandatory_off', 'working_day')),
    name TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, date)
);

CREATE INDEX idx_calendar_days_company_date
    ON calendar_days (company_id, date);

CREATE TABLE calendar_events (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL CHECK (length(trim(title)) > 0),
    description TEXT NOT NULL DEFAULT '',
    date_start TEXT NOT NULL
        CHECK (date_start GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    date_end TEXT NOT NULL
        CHECK (date_end GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    kind TEXT NOT NULL DEFAULT 'personal'
        CHECK (kind IN ('personal', 'company', 'professional', 'memorable')),
    created_by_user_id INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (date_end >= date_start),
    CHECK (
        (kind = 'personal' AND user_id IS NOT NULL)
        OR (kind <> 'personal' AND user_id IS NULL)
    )
);

CREATE INDEX idx_calendar_events_company_range
    ON calendar_events (company_id, date_start, date_end);

CREATE INDEX idx_calendar_events_user
    ON calendar_events (company_id, user_id, date_start);
