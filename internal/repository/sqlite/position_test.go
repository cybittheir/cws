package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestPositionDirectory(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Pos Co"})
	if err != nil {
		t.Fatal(err)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Pos Co"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.db.ExecContext(ctx, `
INSERT INTO employees (company_id, position, work_email, role, status, date_hired)
VALUES (?, 'Аналитик', 'pos@example.com', 'employee', 'active', '2024-01-01')
`, company.ID); err != nil {
		t.Fatal(err)
	}

	positions, err := s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].Name != "Аналитик" || positions[0].Employees != 1 {
		t.Fatalf("trigger must link employee text to the directory: %+v", positions)
	}
	analystID := positions[0].ID

	accountantID, err := s.CreatePosition(ctx, 0, company.ID, "  Бухгалтер ")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.CreatePosition(ctx, 0, company.ID, "бухгалтер"); !errors.Is(err, repository.ErrPositionNameTaken) {
		t.Fatalf("case-insensitive duplicate: got %v", err)
	}
	if _, err = s.CreatePosition(ctx, 0, other.ID, "Бухгалтер"); err != nil {
		t.Fatalf("same name in another company: %v", err)
	}
	if _, err = s.CreatePosition(ctx, 0, company.ID, "   "); !errors.Is(err, repository.ErrPositionNameInvalid) {
		t.Fatalf("empty name: got %v", err)
	}

	if err = s.RenamePosition(ctx, 0, company.ID, analystID, "Старший аналитик"); err != nil {
		t.Fatal(err)
	}

	var text string
	var linked int

	if err = s.db.QueryRowContext(ctx, `
SELECT position, coalesce(position_id, 0) FROM employees WHERE work_email = 'pos@example.com'
`).Scan(&text, &linked); err != nil {
		t.Fatal(err)
	}
	if text != "Старший аналитик" || linked != analystID {
		t.Fatalf("rename must update employees: text=%q position_id=%d", text, linked)
	}

	if err = s.RenamePosition(ctx, 0, other.ID, analystID, "X"); !errors.Is(err, repository.ErrPositionNotFound) {
		t.Fatalf("foreign company rename: got %v", err)
	}

	if err = s.DeletePosition(ctx, 0, company.ID, analystID); !errors.Is(err, repository.ErrPositionInUse) {
		t.Fatalf("delete in use: got %v", err)
	}
	if err = s.DeletePosition(ctx, 0, company.ID, accountantID); err != nil {
		t.Fatalf("delete unused: %v", err)
	}
}
