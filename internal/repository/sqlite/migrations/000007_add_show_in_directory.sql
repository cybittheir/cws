-- Stage 2.2: allow a company to hide an employee from the directory.
-- The setting is company-scoped and belongs to the employee work record.

ALTER TABLE employees
ADD COLUMN show_in_directory INTEGER NOT NULL DEFAULT 1;