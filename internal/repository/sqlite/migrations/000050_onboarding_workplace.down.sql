DROP TABLE IF EXISTS onboarding_service_requests;
DROP TABLE IF EXISTS onboarding_tokens;
DROP TABLE IF EXISTS onboarding_comments;
DROP TABLE IF EXISTS onboarding_requests;

CREATE TABLE company_notification_templates_old (
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN ('birthdays', 'vacations', 'invitation', 'booking', 'event')),
    subject TEXT NOT NULL CHECK (length(trim(subject)) > 0),
    body TEXT NOT NULL CHECK (length(trim(body)) > 0),
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, kind)
);

INSERT INTO company_notification_templates_old (company_id, kind, subject, body, updated_at)
SELECT company_id, kind, subject, body, updated_at
FROM company_notification_templates
WHERE kind IN ('birthdays', 'vacations', 'invitation', 'booking', 'event');

DROP TABLE company_notification_templates;
ALTER TABLE company_notification_templates_old RENAME TO company_notification_templates;

DROP INDEX IF EXISTS services_one_email_service_uq;
ALTER TABLE services DROP COLUMN is_email_service;
ALTER TABLE employees DROP COLUMN is_sysadmin;
