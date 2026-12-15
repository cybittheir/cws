ALTER TABLE calendar_events
    ADD COLUMN recurrence_kind TEXT NOT NULL DEFAULT 'none'
        CHECK (recurrence_kind IN ('none', 'yearly_date', 'nth_weekday', 'last_weekday'));

ALTER TABLE calendar_events
    ADD COLUMN recurrence_month INTEGER NOT NULL DEFAULT 0
        CHECK (recurrence_month BETWEEN 0 AND 12);

ALTER TABLE calendar_events
    ADD COLUMN recurrence_weekday INTEGER NOT NULL DEFAULT -1
        CHECK (recurrence_weekday BETWEEN -1 AND 6);

ALTER TABLE calendar_events
    ADD COLUMN recurrence_nth INTEGER NOT NULL DEFAULT 0
        CHECK (recurrence_nth BETWEEN 0 AND 5);

ALTER TABLE calendar_events
    ADD COLUMN remind_days_before INTEGER NOT NULL DEFAULT 0
        CHECK (remind_days_before BETWEEN 0 AND 30);
