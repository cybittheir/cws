CREATE TABLE calendar_bookings (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    resource TEXT NOT NULL
        CHECK (resource IN ('car', 'meeting_room')),
    booking_date TEXT NOT NULL
        CHECK (booking_date GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    start_time TEXT NOT NULL
        CHECK (start_time GLOB '[0-2][0-9]:[0-3][0-9]'),
    end_time TEXT NOT NULL
        CHECK (end_time GLOB '[0-2][0-9]:[0-3][0-9]'),
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    with_companion INTEGER NOT NULL DEFAULT 0
        CHECK (with_companion IN (0, 1)),
    route TEXT NOT NULL CHECK (length(trim(route)) > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_time > start_time)
);

CREATE INDEX idx_calendar_bookings_company_date
    ON calendar_bookings (company_id, booking_date);

CREATE INDEX idx_calendar_bookings_user
    ON calendar_bookings (company_id, user_id);
