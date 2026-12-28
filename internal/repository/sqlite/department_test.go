package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestDepartmentHierarchy(t *testing.T) {
	ctx := context.Background()
	s := newSuperTestStore(t)

	company, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Dept Co"})
	if err != nil {
		t.Fatal(err)
	}

	other, err := s.CreateCompany(ctx, 0, domain.Company{Name: "Other Dept Co"})
	if err != nil {
		t.Fatal(err)
	}

	a, err := s.CreateDepartment(ctx, 0, company.ID, 0, "Дирекция", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}

	b, err := s.CreateDepartment(ctx, 0, company.ID, a, "ИТ-служба", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}

	c, err := s.CreateDepartment(ctx, 0, company.ID, b, "Разработка", 0, "", "")
	if err != nil {
		t.Fatal(err)
	}

	list, err := s.Departments(ctx, company.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 3 {
		t.Fatalf("departments = %d, want 3", len(list))
	}
	if list[2].Path != "Дирекция → ИТ-служба → Разработка" || list[2].Depth != 2 {
		t.Fatalf("unexpected leaf: %+v", list[2])
	}

	if _, err = s.CreateDepartment(ctx, 0, company.ID, a, "ИТ-служба", 0, "", ""); !errors.Is(err, repository.ErrDepartmentNameTaken) {
		t.Fatalf("duplicate sibling: got %v", err)
	}
	if _, err = s.CreateDepartment(ctx, 0, company.ID, 0, "ИТ-служба", 0, "", ""); err != nil {
		t.Fatalf("same name on another level: %v", err)
	}
	if _, err = s.CreateDepartment(ctx, 0, other.ID, a, "X", 0, "", ""); !errors.Is(err, repository.ErrDepartmentInvalidParent) {
		t.Fatalf("foreign parent: got %v", err)
	}

	if err = s.UpdateDepartment(ctx, 0, company.ID, a, c, "Дирекция", 0, "", ""); !errors.Is(err, repository.ErrDepartmentCycle) {
		t.Fatalf("move into descendant: got %v", err)
	}
	if err = s.UpdateDepartment(ctx, 0, company.ID, a, a, "Дирекция", 0, "", ""); !errors.Is(err, repository.ErrDepartmentCycle) {
		t.Fatalf("move into itself: got %v", err)
	}
	if err = s.UpdateDepartment(ctx, 0, other.ID, a, 0, "Дирекция", 0, "", ""); !errors.Is(err, repository.ErrDepartmentNotFound) {
		t.Fatalf("foreign company update: got %v", err)
	}

	if err = s.UpdateDepartment(ctx, 0, company.ID, c, 0, "Разработка 2", 5, "", ""); err != nil {
		t.Fatal(err)
	}

	if err = s.DeleteDepartment(ctx, 0, company.ID, a); !errors.Is(err, repository.ErrDepartmentHasChildren) {
		t.Fatalf("delete with children: got %v", err)
	}

	positionID := testPositionID(t, s, company.ID, "Тест")

	if _, err = s.db.ExecContext(ctx, `
INSERT INTO employees (company_id, position_id, work_email, primary_department_id, role, status, date_hired)
VALUES (?, ?, 'dept@example.com', ?, 'employee', 'active', '2024-01-01')
`, company.ID, positionID, b); err != nil {
		t.Fatal(err)
	}

	if err = s.DeleteDepartment(ctx, 0, company.ID, b); !errors.Is(err, repository.ErrDepartmentHasEmployees) {
		t.Fatalf("delete with employees: got %v", err)
	}

	if err = s.DeleteDepartment(ctx, 0, company.ID, c); err != nil {
		t.Fatalf("delete empty leaf: %v", err)
	}
}
