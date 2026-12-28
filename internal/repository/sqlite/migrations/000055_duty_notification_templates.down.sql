CREATE TABLE company_notification_templates_old (
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    kind TEXT NOT NULL CHECK (kind IN (
        'birthdays', 'vacations', 'invitation', 'booking', 'event',
        'onboarding_manager', 'onboarding_executor', 'onboarding_sysadmin',
        'onboarding_reminder', 'onboarding_deletion', 'onboarding_invitation'
    )),
    subject TEXT NOT NULL CHECK (length(trim(subject)) > 0),
    body TEXT NOT NULL CHECK (length(trim(body)) > 0),
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (company_id, kind)
);

INSERT INTO company_notification_templates_old (company_id, kind, subject, body, updated_at)
SELECT company_id, kind, subject, body, updated_at
FROM company_notification_templates
WHERE kind NOT IN ('duty_day_before', 'duty_hour_before', 'duty_department_daily');

DROP TABLE company_notification_templates;
ALTER TABLE company_notification_templates_old RENAME TO company_notification_templates;
