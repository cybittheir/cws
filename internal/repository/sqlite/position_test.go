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

	analystID, err := s.CreatePosition(ctx, 0, company.ID, "Аналитик")
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.db.ExecContext(ctx, `
INSERT INTO employees (company_id, position_id, work_email, role, status, date_hired)
VALUES (?, ?, 'pos@example.com', 'employee', 'active', '2024-01-01')
`, company.ID, analystID); err != nil {
		t.Fatal(err)
	}

	positions, err := s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].Name != "Аналитик" || positions[0].Employees != 1 {
		t.Fatalf("employee must be linked to the directory position: %+v", positions)
	}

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

	var linked int

	if err = s.db.QueryRowContext(ctx, `
SELECT coalesce(position_id, 0) FROM employees WHERE work_email = 'pos@example.com'
`).Scan(&linked); err != nil {
		t.Fatal(err)
	}
	if linked != analystID {
		t.Fatalf("rename must preserve employee position link: position_id=%d, want %d", linked, analystID)
	}

	positions, err = s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 2 {
		t.Fatalf("unexpected positions after rename: %+v", positions)
	}

	var renamed bool
	for _, position := range positions {
		if position.ID == analystID && position.Name == "Старший аналитик" && position.Employees == 1 {
			renamed = true
		}
	}
	if !renamed {
		t.Fatalf("rename must update position name: %+v", positions)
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
