-- Personal duty notification subscriptions. All options are off by default.
ALTER TABLE users ADD COLUMN duty_notify_day_before INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN duty_notify_hour_before INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN duty_notify_department_daily INTEGER NOT NULL DEFAULT 0;

-- Delivery markers prevent repeated duty notifications on every scheduler tick.
CREATE TABLE duty_notification_deliveries (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('day_before', 'hour_before', 'department_daily')),
    reference TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, user_id, kind, reference)
);

CREATE INDEX idx_duty_notification_deliveries_company
    ON duty_notification_deliveries (company_id, user_id, kind);
