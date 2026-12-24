ALTER TABLE employees ADD COLUMN is_sysadmin INTEGER NOT NULL DEFAULT 0;
ALTER TABLE services ADD COLUMN is_email_service INTEGER NOT NULL DEFAULT 0;

CREATE UNIQUE INDEX services_one_email_service_uq
    ON services (company_id)
    WHERE is_email_service = 1;

-- Extend editable notification templates with onboarding kinds.
CREATE TABLE company_notification_templates_new (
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

INSERT INTO company_notification_templates_new (company_id, kind, subject, body, updated_at)
SELECT company_id, kind, subject, body, updated_at
FROM company_notification_templates;

DROP TABLE company_notification_templates;
ALTER TABLE company_notification_templates_new RENAME TO company_notification_templates;

CREATE TABLE onboarding_requests (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL UNIQUE REFERENCES employees (id) ON DELETE CASCADE,
    created_by_user_id INTEGER REFERENCES users (id),
    last_name TEXT NOT NULL CHECK (length(trim(last_name)) > 0),
    first_name TEXT NOT NULL CHECK (length(trim(first_name)) > 0),
    middle_name TEXT NOT NULL DEFAULT '',
    start_date TEXT NOT NULL
        CHECK (start_date GLOB '[0-9][0-9][0-9][0-9]-[0-1][0-9]-[0-3][0-9]'),
    email TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'awaiting_services'
        CHECK (status IN ('awaiting_services', 'waiting_start', 'active', 'cancelled')),
    services_not_required INTEGER NOT NULL DEFAULT 0,
    wait_for_email INTEGER NOT NULL DEFAULT 0,
    equipment_required INTEGER NOT NULL DEFAULT 0,
    equipment_executor_user_id INTEGER REFERENCES users (id),
    equipment_status TEXT NOT NULL DEFAULT ''
        CHECK (equipment_status IN (
            '', 'pending', 'done', 'not_required',
            'deletion_pending', 'deletion_done', 'not_installed'
        )),
    equipment_comment TEXT NOT NULL DEFAULT '',
    equipment_notified_at TEXT,
    equipment_deletion_notified_at TEXT,
    reminder_sent_at TEXT,
    invitation_sent_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    activated_at TEXT,
    cancelled_at TEXT
);

CREATE INDEX idx_onboarding_requests_company_status
    ON onboarding_requests (company_id, status);
CREATE INDEX idx_onboarding_requests_start_date
    ON onboarding_requests (company_id, start_date);

CREATE TABLE onboarding_comments (
    id INTEGER PRIMARY KEY,
    request_id INTEGER NOT NULL REFERENCES onboarding_requests (id) ON DELETE CASCADE,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    author_user_id INTEGER REFERENCES users (id),
    stage TEXT NOT NULL DEFAULT 'stage1'
        CHECK (stage IN ('stage1', 'stage2', 'services', 'equipment', 'activation', 'cancellation')),
    body TEXT NOT NULL CHECK (length(trim(body)) > 0),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_onboarding_comments_request
    ON onboarding_comments (request_id, id);

CREATE TABLE onboarding_tokens (
    id INTEGER PRIMARY KEY,
    request_id INTEGER NOT NULL REFERENCES onboarding_requests (id) ON DELETE CASCADE,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    recipient_user_id INTEGER NOT NULL REFERENCES users (id),
    email TEXT NOT NULL,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    used_at TEXT,
    revoked_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX idx_onboarding_tokens_request
    ON onboarding_tokens (request_id, recipient_user_id);

CREATE TABLE onboarding_service_requests (
    id INTEGER PRIMARY KEY,
    request_id INTEGER NOT NULL REFERENCES onboarding_requests (id) ON DELETE CASCADE,
    company_id INTEGER NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    service_id INTEGER NOT NULL REFERENCES services (id),
    executor_user_id INTEGER REFERENCES users (id),
    executor_employee_id INTEGER REFERENCES employees (id),
    status TEXT NOT NULL DEFAULT 'pending_email'
        CHECK (status IN (
            'pending_email', 'pending', 'done',
            'deletion_pending', 'deletion_done', 'not_connected', 'cancelled'
        )),
    login TEXT NOT NULL DEFAULT '',
    note TEXT NOT NULL DEFAULT '',
    service_account_id INTEGER REFERENCES service_accounts (id),
    notified_at TEXT,
    deletion_notified_at TEXT,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at TEXT,
    UNIQUE (request_id, service_id)
);

CREATE INDEX idx_onboarding_service_requests_executor
    ON onboarding_service_requests (company_id, executor_user_id, status);
CREATE INDEX idx_onboarding_service_requests_request
    ON onboarding_service_requests (request_id, id);
