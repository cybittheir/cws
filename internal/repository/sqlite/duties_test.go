package sqlite

import (
	"context"
	"errors"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestDutyAssignmentsCrudRangeHistoryAndAudit(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 2,
		DateStart:  "2026-12-20",
		DateEnd:    "2026-12-22",
		Note:       "  Офис  ",
	})
	if err != nil {
		t.Fatalf("CreateDutyAssignment() = %v", err)
	}
	if created.ID == 0 || created.EmployeeID != 2 || created.EmployeeName == "" ||
		created.DepartmentName == "" || created.DateStart != "2026-12-20" ||
		created.DateEnd != "2026-12-22" || created.Note != "Офис" {
		t.Fatalf("created duty = %+v", created)
	}

	single, err := store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 1,
		DateStart:  "2026-12-25",
	})
	if err != nil {
		t.Fatalf("CreateDutyAssignment(single) = %v", err)
	}
	if single.DateEnd != "2026-12-25" {
		t.Fatalf("empty end date must default to start date: %+v", single)
	}

	rangeList, err := store.DutyAssignments(ctx, 1, "2026-12-21", "2026-12-21")
	if err != nil {
		t.Fatalf("DutyAssignments(range) = %v", err)
	}
	if len(rangeList) != 1 || rangeList[0].ID != created.ID {
		t.Fatalf("duty range list = %+v, want only created duty", rangeList)
	}

	outside, err := store.DutyAssignments(ctx, 1, "2026-12-23", "2026-12-24")
	if err != nil {
		t.Fatalf("DutyAssignments(outside) = %v", err)
	}
	if len(outside) != 0 {
		t.Fatalf("duty range outside = %+v, want none", outside)
	}

	all, err := store.DutyAssignmentsManagement(ctx, 1)
	if err != nil {
		t.Fatalf("DutyAssignmentsManagement() = %v", err)
	}
	if len(all) != 2 || all[0].ID != created.ID {
		t.Fatalf("management duties = %+v, want 2 ordered by date", all)
	}

	if _, err := store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 99999,
		DateStart:  "2026-12-20",
	}); !errors.Is(err, repository.ErrDutyAssignmentInvalid) {
		t.Fatalf("unknown employee error = %v, want ErrDutyAssignmentInvalid", err)
	}

	history, err := store.DutyHistory(ctx, 1)
	if err != nil {
		t.Fatalf("DutyHistory() = %v", err)
	}
	if len(history) != 2 || history[0].Action != "created" ||
		!strings.Contains(history[0].Details, "2026-12-25") ||
		history[1].Action != "created" || !strings.Contains(history[1].Details, "Офис") ||
		history[0].ActorName == "" || history[0].EmployeeName == "" {
		t.Fatalf("history after create = %+v", history)
	}

	updated, err := store.UpdateDutyAssignment(ctx, 2, 1, created.ID, domain.DutyAssignmentInput{
		EmployeeID: 2,
		DateStart:  "2026-12-21",
		DateEnd:    "2026-12-23",
		Note:       "Ночное",
	})
	if err != nil {
		t.Fatalf("UpdateDutyAssignment() = %v", err)
	}
	if updated.DateStart != "2026-12-21" || updated.DateEnd != "2026-12-23" ||
		updated.Note != "Ночное" || updated.UpdatedByUserID != 2 {
		t.Fatalf("updated duty = %+v", updated)
	}

	history, err = store.DutyHistory(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 3 || history[0].Action != "updated" ||
		!strings.Contains(history[0].Details, "2026-12-20 — 2026-12-22") ||
		!strings.Contains(history[0].Details, "→") ||
		!strings.Contains(history[0].Details, "2026-12-21 — 2026-12-23") {
		t.Fatalf("history after update = %+v", history)
	}

	if err := store.DeleteDutyAssignment(ctx, 1, 1, created.ID); err != nil {
		t.Fatalf("DeleteDutyAssignment() = %v", err)
	}
	if _, err := store.DutyAssignment(ctx, 1, created.ID); !errors.Is(err, repository.ErrDutyAssignmentNotFound) {
		t.Fatalf("deleted duty lookup error = %v, want ErrDutyAssignmentNotFound", err)
	}

	history, err = store.DutyHistory(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 4 || history[0].Action != "deleted" ||
		!strings.Contains(history[0].Details, "2026-12-21 — 2026-12-23") {
		t.Fatalf("history after delete = %+v", history)
	}

	var auditCount int
	if err := store.db.QueryRowContext(ctx, `
SELECT count(*)
FROM audit_logs
WHERE company_id = 1 AND entity_type = 'duty_assignment'
  AND action IN ('duty.assignment_created', 'duty.assignment_updated', 'duty.assignment_deleted')
`).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if auditCount != 4 {
		t.Fatalf("duty audit records = %d, want 4", auditCount)
	}
}

func TestDepartmentDutyShiftAppliesToAssignments(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	departments, err := store.Departments(ctx, 1)
	if err != nil || len(departments) == 0 {
		t.Fatalf("Departments() = %+v, %v", departments, err)
	}
	department := departments[0]
	for _, candidate := range departments {
		if candidate.ID == 1 {
			department = candidate
		}
	}

	if err := store.UpdateDepartment(
		ctx, 1, 1, department.ID, 0, department.Name, department.SortOrder, "07:00", "",
	); err != nil {
		t.Fatalf("UpdateDepartment(daily shift) = %v", err)
	}

	departments, err = store.Departments(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var updatedDepartment domain.Department
	for _, candidate := range departments {
		if candidate.ID == 1 {
			updatedDepartment = candidate
		}
	}
	if updatedDepartment.DutyShiftStart != "07:00" || updatedDepartment.DutyShiftEnd != "" ||
		updatedDepartment.DutyShiftLabel() != "круглосуточно, с 07:00" {
		t.Fatalf("department after update = %+v", updatedDepartment)
	}

	assignment, err := store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 2,
		DateStart:  "2026-12-20",
	})
	if err != nil {
		t.Fatalf("CreateDutyAssignment() = %v", err)
	}
	if assignment.DutyShiftStart != "07:00" || assignment.DutyShiftEnd != "" ||
		assignment.DutyShiftLabel() != "круглосуточно, с 07:00" {
		t.Fatalf("assignment shift = %+v (label %q)", assignment, assignment.DutyShiftLabel())
	}

	// Equal times normalize to a 24 hour shift; an end without a start is
	// rejected as an invalid department shift.
	if err := store.UpdateDepartment(
		ctx, 1, 1, department.ID, 0, department.Name, department.SortOrder, "08:00", "08:00",
	); err != nil {
		t.Fatalf("UpdateDepartment(equal times) = %v", err)
	}
	assignments, err := store.DutyAssignmentsManagement(ctx, 1)
	if err != nil || len(assignments) != 1 {
		t.Fatalf("DutyAssignmentsManagement() = %+v, %v", assignments, err)
	}
	if assignments[0].DutyShiftStart != "08:00" || assignments[0].DutyShiftEnd != "" {
		t.Fatalf("normalized assignment shift = %+v", assignments[0])
	}
	if err := store.UpdateDepartment(
		ctx, 1, 1, department.ID, 0, department.Name, department.SortOrder, "", "18:00",
	); !errors.Is(err, repository.ErrDepartmentDutyShift) {
		t.Fatalf("UpdateDepartment(end without start) = %v, want ErrDepartmentDutyShift", err)
	}
}

func TestCompanySettingsCalendarModulesRoundtrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	initial, err := store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !initial.CarBookingEnabled || !initial.MeetingRoomBookingEnabled || !initial.DutiesEnabled {
		t.Fatalf("calendar modules defaults = %+v, want all enabled", initial)
	}

	initial.CarBookingEnabled = false
	initial.DutiesEnabled = false
	if err := store.SaveCompanySettings(ctx, "root", initial); err != nil {
		t.Fatal(err)
	}

	saved, err := store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if saved.CarBookingEnabled || !saved.MeetingRoomBookingEnabled || saved.DutiesEnabled {
		t.Fatalf("calendar modules roundtrip = %+v", saved)
	}
}
