CREATE TABLE positions (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name)
);

ALTER TABLE employees ADD COLUMN position_id INTEGER REFERENCES positions(id);

CREATE INDEX idx_employees_position ON employees (position_id);

INSERT INTO positions (company_id, name)
SELECT company_id, trim(position)
FROM employees
WHERE trim(position) <> ''
GROUP BY company_id, trim(position);

UPDATE employees
SET position_id = (
    SELECT p.id
    FROM positions AS p
    WHERE p.company_id = employees.company_id
      AND p.name = trim(employees.position)
)
WHERE position_id IS NULL;

-- Keep position_id linked for every insert/update path that writes only the text.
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