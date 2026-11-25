-- Stage 2.2: introduce global system administrators.
-- A system administrator is not scoped to one company and can manage
-- company access when a company has no local administrator.

CREATE TABLE IF NOT EXISTS system_admins (
	user_id INTEGER PRIMARY KEY,
	created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
	FOREIGN KEY(user_id) REFERENCES users(id)
);

CREATE INDEX IF NOT EXISTS idx_system_admins_user
ON system_admins(user_id);