CREATE TABLE services (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    name TEXT NOT NULL
        CHECK (length(trim(name)) > 0),
    description TEXT NOT NULL DEFAULT '',
    kind TEXT NOT NULL DEFAULT 'external'
        CHECK (kind IN ('external', 'internal')),
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name)
);

-- Ответственные по должностям; чем меньше priority, тем раньше выбираем.
CREATE TABLE service_signers (
    id INTEGER PRIMARY KEY,
    service_id INTEGER NOT NULL
        REFERENCES services (id) ON DELETE CASCADE,
    position_id INTEGER NOT NULL
        REFERENCES positions (id),
    priority INTEGER NOT NULL CHECK (priority > 0),
    UNIQUE (service_id, position_id),
    UNIQUE (service_id, priority)
);

CREATE TABLE service_accounts (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    service_id INTEGER NOT NULL
        REFERENCES services (id),
    employee_id INTEGER NOT NULL
        REFERENCES employees (id),
    login TEXT NOT NULL
        CHECK (length(trim(login)) > 0),
    note TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'closed')),
    created_by_user_id INTEGER
        REFERENCES users (id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    closed_at TEXT
);

CREATE UNIQUE INDEX service_accounts_active_uq
    ON service_accounts (service_id, employee_id, login)
    WHERE status = 'active';

CREATE INDEX service_accounts_employee_idx
    ON service_accounts (employee_id);

CREATE TABLE offboarding_sheets (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    employee_id INTEGER NOT NULL
        REFERENCES employees (id),
    last_work_day TEXT,
    status TEXT NOT NULL DEFAULT 'open'
        CHECK (status IN ('open', 'completed', 'cancelled')),
    created_by_user_id INTEGER
        REFERENCES users (id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    completed_at TEXT
);

CREATE UNIQUE INDEX offboarding_sheets_open_uq
    ON offboarding_sheets (employee_id)
    WHERE status = 'open';

-- Позиция листа хранит копию названия сервиса и логина на момент создания.
-- signer_employee_id IS NULL: подписанта не удалось выбрать, нужен HR.
CREATE TABLE offboarding_items (
    id INTEGER PRIMARY KEY,
    sheet_id INTEGER NOT NULL
        REFERENCES offboarding_sheets (id) ON DELETE CASCADE,
    service_account_id INTEGER NOT NULL
        REFERENCES service_accounts (id),
    service_name TEXT NOT NULL,
    login TEXT NOT NULL,
    signer_employee_id INTEGER
        REFERENCES employees (id),
    signer_assigned_manually INTEGER NOT NULL DEFAULT 0,
    signer_assigned_by_user_id INTEGER
        REFERENCES users (id),
    status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'signed')),
    signed_at TEXT,
    signed_by_user_id INTEGER
        REFERENCES users (id),
    comment TEXT NOT NULL DEFAULT '',
    UNIQUE (sheet_id, service_account_id)
);

CREATE INDEX offboarding_items_signer_idx
    ON offboarding_items (signer_employee_id);
    