-- Imports of new employees used to allow very small limits (for example 2).
-- Raise every existing company to the recommended 150 rows. Values above the
-- minimum are left untouched.
UPDATE company_settings
SET import_max_new = 150
WHERE import_max_new < 50;
