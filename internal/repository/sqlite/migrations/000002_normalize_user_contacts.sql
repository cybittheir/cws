ALTER TABLE users ADD COLUMN first_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN last_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN middle_name TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN city TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN mobile_phone TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN personal_email TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN show_personal_email INTEGER NOT NULL DEFAULT 0;
ALTER TABLE users ADD COLUMN telegram_username TEXT NOT NULL DEFAULT '';
ALTER TABLE users ADD COLUMN birthday TEXT;

UPDATE users
SET
  first_name = COALESCE((
    SELECT e.first_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  last_name = COALESCE((
    SELECT e.last_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  middle_name = COALESCE((
    SELECT e.middle_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  city = COALESCE((
    SELECT e.city
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  mobile_phone = COALESCE((
    SELECT e.mobile_phone
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  personal_email = COALESCE((
    SELECT e.personal_email
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), ''),
  show_personal_email = COALESCE((
    SELECT e.show_personal_email
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
  ), 0),
telegram_username = COALESCE((
    SELECT e.telegram_url
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), '');