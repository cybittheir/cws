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

	analystID, err := s.CreatePosition(ctx, 0, company.ID, "Аналитик", domain.PositionRankDefault)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.db.ExecContext(ctx, `
INSERT INTO employees (company_id, position_id, work_email, role, status, date_hired)
VALUES (?, ?, 'pos@example.com', 'employee', 'active', '2024-01-01')
`, company.ID, analystID); err != nil {
		t.Fatal(err)
	}

	var employeeID int
	if err = s.db.QueryRowContext(ctx, `
SELECT id FROM employees WHERE work_email = 'pos@example.com'
`).Scan(&employeeID); err != nil {
		t.Fatal(err)
	}
	entry, err := s.Employee(ctx, company.ID, employeeID)
	if err != nil {
		t.Fatal(err)
	}
	if entry.Employee.PositionID != analystID ||
		entry.Employee.PositionRank != domain.PositionRankDefault ||
		entry.Employee.Position != "Аналитик" {
		t.Fatalf("directory employee position data = %+v, want id %d rank %d",
			entry.Employee, analystID, domain.PositionRankDefault)
	}

	positions, err := s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 || positions[0].Name != "Аналитик" || positions[0].Employees != 1 {
		t.Fatalf("employee must be linked to the directory position: %+v", positions)
	}

	accountantID, err := s.CreatePosition(ctx, 0, company.ID, "  Бухгалтер ", domain.PositionRankDefault)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.CreatePosition(ctx, 0, company.ID, "бухгалтер", domain.PositionRankDefault); !errors.Is(err, repository.ErrPositionNameTaken) {
		t.Fatalf("case-insensitive duplicate: got %v", err)
	}
	if _, err = s.CreatePosition(ctx, 0, other.ID, "Бухгалтер", domain.PositionRankDefault); err != nil {
		t.Fatalf("same name in another company: %v", err)
	}
	if _, err = s.CreatePosition(ctx, 0, company.ID, "   ", domain.PositionRankDefault); !errors.Is(err, repository.ErrPositionNameInvalid) {
		t.Fatalf("empty name: got %v", err)
	}

	if err = s.RenamePosition(ctx, 0, company.ID, analystID, "Старший аналитик", domain.PositionRankDefault); err != nil {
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

	if err = s.RenamePosition(ctx, 0, other.ID, analystID, "X", domain.PositionRankDefault); !errors.Is(err, repository.ErrPositionNotFound) {
		t.Fatalf("foreign company rename: got %v", err)
	}

	if err = s.DeletePosition(ctx, 0, company.ID, analystID); !errors.Is(err, repository.ErrPositionInUse) {
		t.Fatalf("delete in use: got %v", err)
	}
	if err = s.DeletePosition(ctx, 0, company.ID, accountantID); err != nil {
		t.Fatalf("delete unused: %v", err)
	}
}

func TestPositionRankOrderingAndValidation(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Rank Co"})
	if err != nil {
		t.Fatal(err)
	}

	beta, err := s.CreatePosition(ctx, 0, company.ID, "Бета", 10)
	if err != nil {
		t.Fatal(err)
	}
	alpha, err := s.CreatePosition(ctx, 0, company.ID, "Альфа", 10)
	if err != nil {
		t.Fatal(err)
	}
	top, err := s.CreatePosition(ctx, 0, company.ID, "Высшая", 1)
	if err != nil {
		t.Fatal(err)
	}
	low, err := s.CreatePosition(ctx, 0, company.ID, "Низшая", 9999)
	if err != nil {
		t.Fatal(err)
	}

	if _, err = s.CreatePosition(ctx, 0, company.ID, "Ноль", 0); !errors.Is(err, repository.ErrPositionRankInvalid) {
		t.Fatalf("rank 0: got %v", err)
	}
	if _, err = s.CreatePosition(ctx, 0, company.ID, "Слишком высокий", 10000); !errors.Is(err, repository.ErrPositionRankInvalid) {
		t.Fatalf("rank 10000: got %v", err)
	}

	positions, err := s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	wantOrder := []int{top, alpha, beta, low}
	if len(positions) != len(wantOrder) {
		t.Fatalf("positions = %+v", positions)
	}
	for i, wantID := range wantOrder {
		if positions[i].ID != wantID {
			t.Fatalf("position order[%d] = %q (id %d), want id %d; all: %+v",
				i, positions[i].Name, positions[i].ID, wantID, positions)
		}
	}
	if positions[0].Rank != 1 || positions[3].Rank != 9999 {
		t.Fatalf("ranks were not loaded: %+v", positions)
	}

	if err = s.RenamePosition(ctx, 0, company.ID, beta, "Бета-старшая", 5); err != nil {
		t.Fatal(err)
	}
	if err = s.RenamePosition(ctx, 0, company.ID, alpha, "Альфа", 0); !errors.Is(err, repository.ErrPositionRankInvalid) {
		t.Fatalf("rename with rank 0: got %v", err)
	}

	positions, err = s.Positions(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if positions[0].ID != top || positions[1].ID != beta || positions[1].Name != "Бета-старшая" ||
		positions[1].Rank != 5 {
		t.Fatalf("rename must update rank and reorder positions: %+v", positions)
	}
}
