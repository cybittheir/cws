CREATE TABLE tags (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    company_id INTEGER NOT NULL
        REFERENCES companies (id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (length(trim(name)) > 0),
    name_key TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE (company_id, name_key)
);

CREATE INDEX tags_company_idx ON tags (company_id);

CREATE TABLE tag_links (
    tag_id INTEGER NOT NULL
        REFERENCES tags (id) ON DELETE CASCADE,
    employee_id INTEGER
        REFERENCES employees (id) ON DELETE CASCADE,
    position_id INTEGER
        REFERENCES positions (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CHECK ((employee_id IS NOT NULL) <> (position_id IS NOT NULL))
);

CREATE UNIQUE INDEX tag_links_employee_idx
    ON tag_links (tag_id, employee_id)
    WHERE employee_id IS NOT NULL;

CREATE UNIQUE INDEX tag_links_position_idx
    ON tag_links (tag_id, position_id)
    WHERE position_id IS NOT NULL;

CREATE INDEX tag_links_employee_lookup_idx
    ON tag_links (employee_id)
    WHERE employee_id IS NOT NULL;

CREATE INDEX tag_links_position_lookup_idx
    ON tag_links (position_id)
    WHERE position_id IS NOT NULL;
