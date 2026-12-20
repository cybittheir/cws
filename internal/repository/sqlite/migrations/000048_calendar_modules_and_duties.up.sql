ALTER TABLE company_settings ADD COLUMN car_booking_enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE company_settings ADD COLUMN meeting_room_booking_enabled INTEGER NOT NULL DEFAULT 1;
ALTER TABLE company_settings ADD COLUMN duties_enabled INTEGER NOT NULL DEFAULT 1;

CREATE TABLE duty_assignments (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    date_start TEXT NOT NULL
        CHECK (date_start GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    date_end TEXT NOT NULL
        CHECK (date_end GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    note TEXT NOT NULL DEFAULT '',
    created_by_user_id INTEGER REFERENCES users(id),
    updated_by_user_id INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (date_end >= date_start)
);

CREATE INDEX idx_duty_assignments_company_dates
    ON duty_assignments (company_id, date_start, date_end);

CREATE INDEX idx_duty_assignments_employee
    ON duty_assignments (company_id, employee_id);

CREATE TABLE duty_history (
    id INTEGER PRIMARY KEY,
    assignment_id INTEGER NOT NULL,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL,
    actor_user_id INTEGER REFERENCES users(id),
    action TEXT NOT NULL CHECK (action IN ('created', 'updated', 'deleted')),
    details TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_duty_history_company_id
    ON duty_history (company_id, id);
