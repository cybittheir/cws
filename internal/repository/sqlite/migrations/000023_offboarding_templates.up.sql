DROP TABLE IF EXISTS offboarding_items;
DROP TABLE IF EXISTS offboarding_sheets;

CREATE TABLE offboarding_templates (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    name TEXT NOT NULL
        CHECK (length(trim(name)) > 0),
    created_by_user_id INTEGER
        REFERENCES users (id),
    updated_by_user_id INTEGER
        REFERENCES users (id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name)
);

CREATE TABLE offboarding_template_items (
    id INTEGER PRIMARY KEY,
    template_id INTEGER NOT NULL
        REFERENCES offboarding_templates (id) ON DELETE CASCADE,
    position_id INTEGER NOT NULL
        REFERENCES positions (id),
    position_name TEXT NOT NULL,
    sort_order INTEGER NOT NULL
);

CREATE INDEX offboarding_template_items_template_idx
    ON offboarding_template_items (template_id, sort_order);