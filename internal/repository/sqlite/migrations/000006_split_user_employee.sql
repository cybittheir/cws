-- Stage 2.2: split global user profile data from company employee records.
-- Personal profile data is owned by users. Employee records retain only
-- company-scoped work data and the company-specific personal-email visibility flag.

UPDATE users
SET first_name = COALESCE((
    SELECT e.first_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), first_name)
WHERE first_name = '';

UPDATE users
SET last_name = COALESCE((
    SELECT e.last_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), last_name)
WHERE last_name = '';

UPDATE users
SET middle_name = COALESCE((
    SELECT e.middle_name
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), middle_name)
WHERE middle_name = '';

UPDATE users
SET city = COALESCE((
    SELECT e.city
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), city)
WHERE city = '';

UPDATE users
SET mobile_phone = COALESCE((
    SELECT e.mobile_phone
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), mobile_phone)
WHERE mobile_phone = '';

UPDATE users
SET personal_email = COALESCE((
    SELECT e.personal_email
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), personal_email)
WHERE personal_email = '';

UPDATE users
SET telegram_username = COALESCE((
    SELECT e.telegram_username
    FROM employees e
    WHERE e.user_id = users.id
    ORDER BY e.id
    LIMIT 1
), telegram_username)
WHERE telegram_username = '';

ALTER TABLE users DROP COLUMN show_personal_email;

CREATE TABLE employees_new (
	id INTEGER PRIMARY KEY,
	user_id INTEGER,
	company_id INTEGER NOT NULL,
	position TEXT NOT NULL,
	work_email TEXT NOT NULL,
	internal_phone TEXT,
	mattermost_username TEXT,
	show_personal_email INTEGER NOT NULL DEFAULT 0,
	primary_department_id INTEGER,
	role TEXT NOT NULL,
	status TEXT NOT NULL DEFAULT 'active',
	date_hired TEXT NOT NULL,
	last_work_day TEXT,
	date_dismissed TEXT,
	version INTEGER NOT NULL DEFAULT 1,
	updated_at TEXT,
	UNIQUE(company_id, work_email),
	FOREIGN KEY(user_id) REFERENCES users(id),
	FOREIGN KEY(company_id) REFERENCES companies(id)
);

INSERT INTO employees_new (
	id,
	user_id,
	company_id,
	position,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	primary_department_id,
	role,
	status,
	date_hired,
	last_work_day,
	date_dismissed,
	version,
	updated_at
)
SELECT
	id,
	user_id,
	company_id,
	position,
	work_email,
	internal_phone,
	mattermost_username,
	show_personal_email,
	primary_department_id,
	role,
	status,
	date_hired,
	last_work_day,
	date_dismissed,
	version,
	updated_at
FROM employees;

DROP TABLE employees;

ALTER TABLE employees_new RENAME TO employees;

CREATE INDEX IF NOT EXISTS idx_employees_company_status
ON employees(company_id, status);

CREATE INDEX IF NOT EXISTS idx_employees_company_user
ON employees(company_id, user_id);

CREATE INDEX IF NOT EXISTS idx_employees_company_department
ON employees(company_id, primary_department_id);