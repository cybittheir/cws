-- Calendar events can be all-day (default, preserving existing records) or
-- timed within one day. Personal events can hide their details from colleagues
-- while keeping their busy time visible; existing personal events default to
-- hidden details to preserve their previous privacy.
ALTER TABLE calendar_events
    ADD COLUMN all_day INTEGER NOT NULL DEFAULT 1
        CHECK (all_day IN (0, 1));

ALTER TABLE calendar_events
    ADD COLUMN start_time TEXT NOT NULL DEFAULT '';

ALTER TABLE calendar_events
    ADD COLUMN end_time TEXT NOT NULL DEFAULT '';

ALTER TABLE calendar_events
    ADD COLUMN hide_details INTEGER NOT NULL DEFAULT 0
        CHECK (hide_details IN (0, 1));

UPDATE calendar_events
SET hide_details = 1
WHERE kind = 'personal';
