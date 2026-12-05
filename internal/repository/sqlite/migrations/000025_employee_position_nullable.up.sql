PRAGMA foreign_keys = OFF;

CREATE TABLE employees_new (
    id INTEGER PRIMARY KEY,
    user_id INTEGER,
    company_id INTEGER NOT NULL,
    position TEXT,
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
    show_in_directory INTEGER NOT NULL DEFAULT 1,
    position_id INTEGER REFERENCES positions (id),
    UNIQUE (company_id, work_email),
    FOREIGN KEY (user_id) REFERENCES users (id),
    FOREIGN KEY (company_id) REFERENCES companies (id)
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
    updated_at,
    show_in_directory,
    position_id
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
    updated_at,
    show_in_directory,
    position_id
FROM employees;

DROP TABLE employees;

ALTER TABLE employees_new RENAME TO employees;

CREATE INDEX idx_employees_company_status
    ON employees (company_id, status);

CREATE INDEX idx_employees_company_user
    ON employees (company_id, user_id);

CREATE INDEX idx_employees_company_department
    ON employees (company_id, primary_department_id);

CREATE INDEX idx_employees_position
    ON employees (position_id);

CREATE TRIGGER employees_position_link_insert
AFTER INSERT ON employees
WHEN NEW.position_id IS NULL AND trim(NEW.position) <> ''
BEGIN
    INSERT OR IGNORE INTO positions (company_id, name)
    VALUES (NEW.company_id, trim(NEW.position));

    UPDATE employees
    SET position_id = (
        SELECT id FROM positions
        WHERE company_id = NEW.company_id AND name = trim(NEW.position)
    )
    WHERE id = NEW.id;
END;

CREATE TRIGGER employees_position_link_update
AFTER UPDATE OF position ON employees
WHEN NEW.position IS NOT OLD.position AND trim(NEW.position) <> ''
BEGIN
    INSERT OR IGNORE INTO positions (company_id, name)
    VALUES (NEW.company_id, trim(NEW.position));

    UPDATE employees
    SET position_id = (
        SELECT id FROM positions
        WHERE company_id = NEW.company_id AND name = trim(NEW.position)
    )
    WHERE id = NEW.id;
END;

PRAGMA foreign_keys = ON;