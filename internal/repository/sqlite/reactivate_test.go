package sqlite

import (
	"context"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestReactivateAccount(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)
	base := time.Now().UTC()

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Reactivate Co"})
	if err != nil {
		t.Fatal(err)
	}

	userID := newActiveForTest(t, s, company.ID, "back@example.com", base)

	if err := s.ReactivateAccount(ctx, 0, company.ID, userID); err == nil {
		t.Fatal("an already active account must not be reactivated")
	}

	if _, err := s.db.ExecContext(ctx,
		`UPDATE company_memberships SET status = 'inactive' WHERE company_id = ? AND user_id = ?`,
		company.ID, userID,
	); err != nil {
		t.Fatal(err)
	}

	if err := s.ReactivateAccount(ctx, 0, company.ID, userID); err != nil {
		t.Fatal(err)
	}

	var membership, employee string

	if err := s.db.QueryRowContext(ctx,
		`SELECT status FROM company_memberships WHERE company_id = ? AND user_id = ?`,
		company.ID, userID,
	).Scan(&membership); err != nil {
		t.Fatal(err)
	}

	if err := s.db.QueryRowContext(ctx,
		`SELECT status FROM employees WHERE company_id = ? AND user_id = ?`,
		company.ID, userID,
	).Scan(&employee); err != nil {
		t.Fatal(err)
	}

	if membership != "active" || employee != "active" {
		t.Errorf("membership=%q employee=%q, both must be active", membership, employee)
	}
}
