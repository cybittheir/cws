ALTER TABLE departments ADD COLUMN head_employee_id INTEGER REFERENCES employees(id);

CREATE INDEX IF NOT EXISTS idx_departments_head ON departments(head_employee_id);
