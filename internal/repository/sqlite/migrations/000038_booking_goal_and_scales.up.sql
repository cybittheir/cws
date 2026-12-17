-- Bookings now use an optional goal instead of a required route. A meeting
-- room booking can never have companions.
CREATE TABLE calendar_bookings_new (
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
    goal TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (end_time > start_time),
    CHECK (resource <> 'meeting_room' OR with_companion = 0)
);

INSERT INTO calendar_bookings_new (
    id, company_id, resource, booking_date, start_time, end_time, user_id,
    with_companion, goal, created_at, updated_at
)
SELECT
    id, company_id, resource, booking_date, start_time, end_time, user_id,
    CASE WHEN resource = 'meeting_room' THEN 0 ELSE with_companion END,
    trim(route), created_at, updated_at
FROM calendar_bookings;

DROP TABLE calendar_bookings;
ALTER TABLE calendar_bookings_new RENAME TO calendar_bookings;

CREATE INDEX idx_calendar_bookings_company_date
    ON calendar_bookings (company_id, booking_date);

CREATE INDEX idx_calendar_bookings_user
    ON calendar_bookings (company_id, user_id);

-- Each bookable resource has its own time scale. The defaults are 08:00–20:00,
-- a 30-minute step and a one-hour default booking length.
ALTER TABLE company_settings
ADD COLUMN car_booking_start_time TEXT NOT NULL DEFAULT '08:00';

ALTER TABLE company_settings
ADD COLUMN car_booking_end_time TEXT NOT NULL DEFAULT '20:00';

ALTER TABLE company_settings
ADD COLUMN car_booking_step_minutes INTEGER NOT NULL DEFAULT 30;

ALTER TABLE company_settings
ADD COLUMN car_booking_default_duration_minutes INTEGER NOT NULL DEFAULT 60;

ALTER TABLE company_settings
ADD COLUMN meeting_room_booking_start_time TEXT NOT NULL DEFAULT '08:00';

ALTER TABLE company_settings
ADD COLUMN meeting_room_booking_end_time TEXT NOT NULL DEFAULT '20:00';

ALTER TABLE company_settings
ADD COLUMN meeting_room_booking_step_minutes INTEGER NOT NULL DEFAULT 30;

ALTER TABLE company_settings
ADD COLUMN meeting_room_booking_default_duration_minutes INTEGER NOT NULL DEFAULT 60;
