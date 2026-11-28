UPDATE employees SET primary_department_id = 0;
DELETE FROM employee_departments;
DELETE FROM departments;

DROP TABLE employee_departments;

ALTER TABLE departments RENAME COLUMN path TO name;
ALTER TABLE departments ADD COLUMN parent_id INTEGER REFERENCES departments(id);

CREATE UNIQUE INDEX idx_departments_sibling_name
ON departments(company_id, coalesce(parent_id, 0), name);

CREATE INDEX idx_departments_parent
ON departments(company_id, parent_id);

CREATE VIEW department_paths AS
WITH RECURSIVE tree(id, company_id, parent_id, name, sort_order, path, depth, sort_key) AS (
    SELECT id, company_id, parent_id, name, sort_order, name, 0,
           printf('%06d%010d', sort_order, id)
    FROM departments
    WHERE parent_id IS NULL
    UNION ALL
    SELECT d.id, d.company_id, d.parent_id, d.name, d.sort_order,
           t.path || ' → ' || d.name, t.depth + 1,
           t.sort_key || printf('%06d%010d', d.sort_order, d.id)
    FROM departments AS d
    JOIN tree AS t ON t.id = d.parent_id
)
SELECT id, company_id, parent_id, name, sort_order, path, depth, sort_key
FROM tree;
