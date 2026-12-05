UPDATE employees AS e
SET position_id = (
    SELECT p.id
    FROM positions AS p
    WHERE lower(trim(p.name)) = lower(trim(e.position))
    LIMIT 1
)
WHERE e.position_id IS NULL
  AND e.position <> '';

UPDATE employees AS e
SET primary_department_id = NULL
WHERE e.primary_department_id IS NOT NULL
  AND NOT EXISTS (
      SELECT 1
      FROM departments AS d
      WHERE d.id = e.primary_department_id
  );