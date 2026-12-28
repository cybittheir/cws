-- Personal filter of departments whose duty shifts are shown in the calendar.
-- Until the user saves a choice (filter_set = 0) the user's own department is
-- selected by default.
ALTER TABLE users ADD COLUMN duty_department_filter_set INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN duty_department_ids TEXT NOT NULL DEFAULT '';
