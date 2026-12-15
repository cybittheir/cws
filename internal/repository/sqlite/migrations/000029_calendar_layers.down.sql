-- SQLite cannot drop a column in place. The calendar layer preference is
-- harmless when rolling back, so it is intentionally left in users.
SELECT 1;
