package sqlite

import (
	"context"
	"strconv"
)

func (s *Store) RecordAccountsExport(
	ctx context.Context,
	actorUserID, companyID, rows int,
) error {
	var actor any
	if actorUserID > 0 {
		actor = actorUserID
	}

	_, err := s.db.ExecContext(ctx, `
INSERT INTO audit_logs (
actor_user_id, company_id, action, entity_type, entity_id, details
)
VALUES (?, ?, 'accounts.exported', 'company', ?, ?)
`, actor, companyID, companyID, "rows="+strconv.Itoa(rows))

	return err
}
