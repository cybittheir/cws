-- Down migration is approximate and keeps the data required by the previous
-- schema. The old route column required a non-empty value.
ALTER TABLE company_settings DROP COLUMN car_booking_start_time;
ALTER TABLE company_settings DROP COLUMN car_booking_end_time;
ALTER TABLE company_settings DROP COLUMN car_booking_step_minutes;
ALTER TABLE company_settings DROP COLUMN car_booking_default_duration_minutes;
ALTER TABLE company_settings DROP COLUMN meeting_room_booking_start_time;
ALTER TABLE company_settings DROP COLUMN meeting_room_booking_end_time;
ALTER TABLE company_settings DROP COLUMN meeting_room_booking_step_minutes;
ALTER TABLE company_settings DROP COLUMN meeting_room_booking_default_duration_minutes;

CREATE TABLE calendar_bookings_old (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    resource TEXT NOT NULL CHECK (resource IN ('car', 'meeting_room')),
    booking_date TEXT NOT NULL
        CHECK (booking_date GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    start_time TEXT NOT NULL CHECK (start_time GLOB '[0-2][0-9]:[0-3][0-9]'),
    end_time TEXT NOT NULL CHECK (end_time GLOB '[0-2][0-9]:[0-3][0-9]'),
    user_id INTEGER NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    with_companion INTEGER NOT NULL DEFAULT 0 CHECK (with_companion IN (0, 1)),
    route TEXT NOT NULL CHECK (length(trim(route)) > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_time > start_time)
);

INSERT INTO calendar_bookings_old (
    id, company_id, resource, booking_date, start_time, end_time, user_id,
    with_companion, route, created_at, updated_at
)
SELECT
    id, company_id, resource, booking_date, start_time, end_time, user_id,
    with_companion, CASE WHEN trim(goal) = '' THEN '—' ELSE goal END,
    created_at, updated_at
FROM calendar_bookings;

DROP TABLE calendar_bookings;
ALTER TABLE calendar_bookings_old RENAME TO calendar_bookings;

CREATE INDEX idx_calendar_bookings_company_date
    ON calendar_bookings (company_id, booking_date);

CREATE INDEX idx_calendar_bookings_user
    ON calendar_bookings (company_id, user_id);
