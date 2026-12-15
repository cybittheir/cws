CREATE TABLE vacation_settings (
    company_id INTEGER PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
    planning_open_month INTEGER NOT NULL DEFAULT 11
        CHECK (planning_open_month BETWEEN 1 AND 12),
    planning_deadline_month INTEGER NOT NULL DEFAULT 12
        CHECK (planning_deadline_month BETWEEN 1 AND 12),
    planning_deadline_day INTEGER NOT NULL DEFAULT 31
        CHECK (planning_deadline_day BETWEEN 1 AND 31),
    max_shift_days INTEGER NOT NULL DEFAULT 7
        CHECK (max_shift_days BETWEEN 0 AND 60),
    confirm_days_before INTEGER NOT NULL DEFAULT 7
        CHECK (confirm_days_before BETWEEN 0 AND 60),
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_by_user_id INTEGER REFERENCES users(id)
);

CREATE TABLE vacation_periods (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL REFERENCES employees(id) ON DELETE CASCADE,
    year INTEGER NOT NULL CHECK (year BETWEEN 1900 AND 2200),
    planned_start TEXT NOT NULL
        CHECK (planned_start GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    planned_end TEXT NOT NULL
        CHECK (planned_end GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    actual_start TEXT
        CHECK (actual_start IS NULL OR actual_start GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    actual_end TEXT
        CHECK (actual_end IS NULL OR actual_end GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    requested_start TEXT
        CHECK (requested_start IS NULL OR requested_start GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    requested_end TEXT
        CHECK (requested_end IS NULL OR requested_end GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    status TEXT NOT NULL DEFAULT 'planning'
        CHECK (status IN (
            'planning', 'locked', 'approved', 'needs_clarification',
            'change_requested', 'cancel_requested', 'cancelled'
        )),
    comment TEXT NOT NULL DEFAULT '',
    request_comment TEXT NOT NULL DEFAULT '',
    manager_comment TEXT NOT NULL DEFAULT '',
    requested_at TEXT,
    confirmed_at TEXT,
    fixed_by_user_id INTEGER REFERENCES users(id),
    fixed_at TEXT,
    cancelled_at TEXT,
    created_by_user_id INTEGER REFERENCES users(id),
    updated_by_user_id INTEGER REFERENCES users(id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK (planned_end >= planned_start),
    CHECK (actual_start IS NULL OR actual_end IS NOT NULL),
    CHECK (actual_end IS NULL OR actual_start IS NOT NULL),
    CHECK (actual_start IS NULL OR actual_end >= actual_start),
    CHECK (requested_start IS NULL OR requested_end IS NOT NULL),
    CHECK (requested_end IS NULL OR requested_start IS NOT NULL),
    CHECK (requested_start IS NULL OR requested_end >= requested_start)
);

CREATE INDEX idx_vacation_periods_company_year
    ON vacation_periods (company_id, year, status);

CREATE INDEX idx_vacation_periods_employee_year
    ON vacation_periods (company_id, employee_id, year);

CREATE INDEX idx_vacation_periods_dates
    ON vacation_periods (company_id, planned_start, planned_end);

CREATE TABLE vacation_history (
    id INTEGER PRIMARY KEY,
    period_id INTEGER NOT NULL REFERENCES vacation_periods(id) ON DELETE CASCADE,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    actor_user_id INTEGER REFERENCES users(id),
    action TEXT NOT NULL,
    from_status TEXT NOT NULL DEFAULT '',
    to_status TEXT NOT NULL DEFAULT '',
    details TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_vacation_history_period
    ON vacation_history (period_id, id);
