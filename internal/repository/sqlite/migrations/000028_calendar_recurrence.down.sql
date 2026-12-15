-- SQLite cannot drop columns in place; rebuild the table without recurrence
-- and reminder metadata. Recurring events keep only their anchor date.
CREATE TABLE calendar_events_old (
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

INSERT INTO calendar_events_old (
    id, company_id, user_id, title, description, date_start, date_end, kind,
    created_by_user_id, created_at, updated_at
)
SELECT
    id, company_id, user_id, title, description, date_start, date_end, kind,
    created_by_user_id, created_at, updated_at
FROM calendar_events;

DROP TABLE calendar_events;

ALTER TABLE calendar_events_old RENAME TO calendar_events;

CREATE INDEX idx_calendar_events_company_range
    ON calendar_events (company_id, date_start, date_end);

CREATE INDEX idx_calendar_events_user
    ON calendar_events (company_id, user_id, date_start);
