CREATE TABLE offboarding_templates_new (
    id INTEGER PRIMARY KEY,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    template_name TEXT NOT NULL
        CHECK (length(trim(template_name)) > 0),
    comment TEXT NOT NULL DEFAULT '',
    created_by_user_id INTEGER
        REFERENCES users (id),
    updated_by_user_id INTEGER
        REFERENCES users (id),
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, template_name)
);

INSERT INTO offboarding_templates_new (
    id, company_id, template_name, comment,
    created_by_user_id, updated_by_user_id, created_at, updated_at
)
SELECT
    id, company_id, name, '',
    created_by_user_id, updated_by_user_id, created_at, updated_at
FROM offboarding_templates;

CREATE TABLE offboarding_template_signers_new (
    id INTEGER PRIMARY KEY,
    template_id INTEGER NOT NULL
        REFERENCES offboarding_templates_new (id) ON DELETE CASCADE,
    position_id INTEGER NOT NULL
        REFERENCES positions (id),
    sort_order INTEGER NOT NULL
);

INSERT INTO offboarding_template_signers_new (
    id, template_id, position_id, sort_order
)
SELECT
    id, template_id, position_id, sort_order
FROM offboarding_template_items;

DROP TABLE offboarding_template_items;
DROP TABLE offboarding_templates;

ALTER TABLE offboarding_templates_new
    RENAME TO offboarding_templates;

ALTER TABLE offboarding_template_signers_new
    RENAME TO offboarding_template_signers;

CREATE INDEX offboarding_template_signers_template_idx
    ON offboarding_template_signers (template_id, sort_order);