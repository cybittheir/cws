-- Stage 2.2.2 account-management read and authorization indexes. А здесь еще по-русски для UTF-8
-- The migration is additive and safe for an existing Stage 2.2.1 database. 

CREATE INDEX IF NOT EXISTS idx_company_memberships_company_status_user
ON company_memberships(company_id, status, user_id);

CREATE INDEX IF NOT EXISTS idx_employees_company_user
ON employees(company_id, user_id);

CREATE INDEX IF NOT EXISTS idx_employees_company_department
ON employees(company_id, primary_department_id);

CREATE INDEX IF NOT EXISTS idx_audit_logs_company_entity_created
ON audit_logs(company_id, entity_type, entity_id, created_at);