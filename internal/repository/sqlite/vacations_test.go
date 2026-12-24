package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func createVacationForTest(
	t *testing.T,
	store *Store,
	start, end string,
) domain.VacationPeriod {
	t.Helper()

	period, err := store.CreateVacationPeriod(
		context.Background(), 2, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: start,
			PlannedEnd:   end,
			Comment:      "plan",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v, want nil", err)
	}

	return period
}

func TestVacationSettingsRoundTrip(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	settings, found, err := store.VacationSettings(ctx, 1)
	if err != nil {
		t.Fatalf("VacationSettings() = %v, want nil", err)
	}
	if found {
		t.Fatal("settings found before saving, want defaults")
	}
	if settings.PlanningOpenMonth != int(domain.DefaultVacationSettings(1).PlanningOpenMonth) {
		t.Errorf("default PlanningOpenMonth = %d", settings.PlanningOpenMonth)
	}

	settings.PlanningOpenMonth = 10
	settings.MaxShiftDays = 3

	if err = store.SaveVacationSettings(ctx, 1, settings); err != nil {
		t.Fatalf("SaveVacationSettings() = %v, want nil", err)
	}

	saved, found, err := store.VacationSettings(ctx, 1)
	if err != nil || !found {
		t.Fatalf("VacationSettings() after save = %v, found = %v", err, found)
	}
	if saved.PlanningOpenMonth != 10 || saved.MaxShiftDays != 3 {
		t.Errorf("saved settings = %+v", saved)
	}
}

func TestVacationEmployeeByUser(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	employee, err := store.VacationEmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatalf("VacationEmployeeByUser() = %v, want nil", err)
	}
	if employee.EmployeeID != 2 || employee.UserID != 2 {
		t.Errorf("employee = %+v, want seeded employee 2", employee)
	}

	if _, err = store.VacationEmployeeByUser(ctx, 2, 2); !errors.Is(err, repository.ErrVacationEmployee) {
		t.Errorf("cross-company lookup = %v, want ErrVacationEmployee", err)
	}
}

func TestVacationCreateAndOverlap(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2027-06-01", "2027-06-14")

	if period.Status != domain.VacationStatusPlanning {
		t.Errorf("status = %q, want planning", period.Status)
	}
	if period.Year != 2027 {
		t.Errorf("year = %d, want 2027", period.Year)
	}
	if period.UserID != 2 || period.FullName() == "" {
		t.Errorf("period employee data = %+v", period)
	}

	_, err := store.CreateVacationPeriod(
		ctx, 2, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-10",
			PlannedEnd:   "2027-06-20",
		},
	)
	if !errors.Is(err, repository.ErrVacationOverlap) {
		t.Errorf("overlapping create = %v, want ErrVacationOverlap", err)
	}

	other, err := store.CreateVacationPeriod(
		ctx, 2, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-07-01",
			PlannedEnd:   "2027-07-10",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod(other) = %v, want nil", err)
	}

	periods, err := store.VacationPeriods(ctx, 1, 2027, 2)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v, want nil", err)
	}
	if len(periods) != 2 {
		t.Fatalf("periods = %d, want 2", len(periods))
	}

	if _, err = store.CreateVacationPeriod(
		ctx, 2, 2, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	); !errors.Is(err, repository.ErrVacationEmployee) {
		t.Errorf("cross-company create = %v, want ErrVacationEmployee", err)
	}

	if _, err = store.VacationPeriod(ctx, 2, other.ID); !errors.Is(err, repository.ErrVacationNotFound) {
		t.Errorf("cross-company load = %v, want ErrVacationNotFound", err)
	}
}

func TestVacationUpdateAndDeletePlan(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2027-06-01", "2027-06-14")

	updated, err := store.UpdateVacationPeriod(
		ctx, 2, 1, 2, period.ID,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-03",
			PlannedEnd:   "2027-06-16",
			Comment:      "moved",
		},
	)
	if err != nil {
		t.Fatalf("UpdateVacationPeriod() = %v, want nil", err)
	}
	if updated.PlannedStart != "2027-06-03" || updated.Comment != "moved" {
		t.Errorf("updated period = %+v", updated)
	}

	if err = store.DeleteVacationPeriod(ctx, 2, 1, 2, period.ID); err != nil {
		t.Fatalf("DeleteVacationPeriod() = %v, want nil", err)
	}

	cancelled, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if cancelled.Status != domain.VacationStatusCancelled || cancelled.Published() {
		t.Errorf("deleted period = %+v, want cancelled", cancelled)
	}

	if _, err = store.UpdateVacationPeriod(
		ctx, 2, 1, 2, period.ID,
		domain.VacationPeriodInput{PlannedStart: "2027-06-05", PlannedEnd: "2027-06-18"},
	); !errors.Is(err, repository.ErrVacationTransition) {
		t.Errorf("update cancelled = %v, want ErrVacationTransition", err)
	}

	history, err := store.VacationHistory(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationHistory() = %v, want nil", err)
	}
	if len(history) != 3 {
		t.Fatalf("history entries = %d, want 3 (created, updated, deleted)", len(history))
	}
}

func TestVacationFixChangeAndConfirm(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2027-06-01", "2027-06-14")

	fixed, err := store.FixVacationPeriods(ctx, 1, 1, []int{period.ID, period.ID})
	if err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}
	if fixed != 1 {
		t.Errorf("fixed = %d, want 1", fixed)
	}

	approved, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if approved.Status != domain.VacationStatusApproved || !approved.Fixed() {
		t.Errorf("approved period = %+v", approved)
	}

	if _, err = store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); !errors.Is(
		err, repository.ErrVacationTransition,
	) {
		t.Errorf("re-fix = %v, want ErrVacationTransition", err)
	}

	if err = store.RequestVacationChange(
		ctx, 2, 1, 2, period.ID,
		domain.VacationChangeInput{ActualStart: "2027-06-04", ActualEnd: "2027-06-17"},
	); err != nil {
		t.Fatalf("RequestVacationChange() = %v, want nil", err)
	}

	requested, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() after request = %v, want nil", err)
	}
	if requested.Status != domain.VacationStatusChangeRequested {
		t.Errorf("status = %q, want change_requested", requested.Status)
	}
	if requested.ScheduledStart() != "2027-06-01" {
		t.Errorf("published start = %s, want the old approved date", requested.ScheduledStart())
	}

	if err = store.ResolveVacationRequest(ctx, 1, 1, period.ID, true, "ok"); err != nil {
		t.Fatalf("ResolveVacationRequest(approve) = %v, want nil", err)
	}

	resolved, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() after resolve = %v, want nil", err)
	}
	if resolved.Status != domain.VacationStatusApproved {
		t.Errorf("status = %q, want approved", resolved.Status)
	}
	if resolved.ActualStart != "2027-06-04" || resolved.ActualEnd != "2027-06-17" {
		t.Errorf("actual dates = %s – %s", resolved.ActualStart, resolved.ActualEnd)
	}

	if err = store.ConfirmVacationPeriod(ctx, 2, 1, 2, period.ID); err != nil {
		t.Fatalf("ConfirmVacationPeriod() = %v, want nil", err)
	}

	confirmed, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() after confirm = %v, want nil", err)
	}
	if !confirmed.Confirmed() {
		t.Error("period is not confirmed")
	}
	if confirmed.ActualStart != "2027-06-04" {
		t.Errorf("confirmation overwrote the moved dates: %+v", confirmed)
	}
}

func TestVacationConfirmWithoutActualCopiesPlan(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2027-08-01", "2027-08-14")
	if _, err := store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}

	if err := store.ConfirmVacationPeriod(ctx, 2, 1, 2, period.ID); err != nil {
		t.Fatalf("ConfirmVacationPeriod() = %v, want nil", err)
	}

	confirmed, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if confirmed.ActualStart != "2027-08-01" || confirmed.ActualEnd != "2027-08-14" {
		t.Errorf("actual dates = %s – %s, want planned dates", confirmed.ActualStart, confirmed.ActualEnd)
	}
}

func TestVacationCancelRequestRejectedRestoresApproved(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2027-09-01", "2027-09-14")
	if _, err := store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}

	if err := store.RequestVacationCancel(ctx, 2, 1, 2, period.ID, "не получится"); err != nil {
		t.Fatalf("RequestVacationCancel() = %v, want nil", err)
	}
	if err := store.ResolveVacationRequest(ctx, 1, 1, period.ID, false, "нельзя"); err != nil {
		t.Fatalf("ResolveVacationRequest(reject) = %v, want nil", err)
	}

	current, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if current.Status != domain.VacationStatusApproved || current.Published() == false {
		t.Errorf("period = %+v, want approved and published", current)
	}
}

func TestVacationAdminDeleteConfirmedCurrentYearAnyEmployee(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	period := createVacationForTest(t, store, "2026-12-01", "2026-12-10")
	if _, err := store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}
	if err := store.ConfirmVacationPeriod(ctx, 2, 1, 2, period.ID); err != nil {
		t.Fatalf("ConfirmVacationPeriod() = %v, want nil", err)
	}

	if err := store.DeleteVacationPeriodByAdmin(ctx, 1, 1, period.ID); err != nil {
		t.Fatalf("DeleteVacationPeriodByAdmin() = %v, want nil", err)
	}

	cancelled, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if cancelled.Status != domain.VacationStatusCancelled || cancelled.Published() {
		t.Errorf("admin-deleted period = %+v, want cancelled and unpublished", cancelled)
	}

	history, err := store.VacationHistory(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationHistory() = %v, want nil", err)
	}
	last := history[len(history)-1]
	if last.Action != domain.VacationActionDeleted ||
		last.FromStatus != domain.VacationStatusApproved ||
		last.ToStatus != domain.VacationStatusCancelled ||
		last.ActorUserID != 1 ||
		last.Details != "deleted by administrator" {
		t.Errorf("last history entry = %+v, want administrator deletion", last)
	}

	var auditCount int
	if err = store.db.QueryRowContext(ctx, `
SELECT count(*) FROM audit_logs
WHERE company_id = 1 AND action = 'vacation.deleted_by_admin' AND entity_id = ?
`, period.ID).Scan(&auditCount); err != nil {
		t.Fatalf("query admin delete audit: %v", err)
	}
	if auditCount != 1 {
		t.Errorf("admin delete audit rows = %d, want 1", auditCount)
	}

	if err = store.DeleteVacationPeriodByAdmin(ctx, 1, 1, period.ID); !errors.Is(
		err, repository.ErrVacationTransition,
	) {
		t.Errorf("repeated admin delete = %v, want ErrVacationTransition", err)
	}
	if err = store.DeleteVacationPeriodByAdmin(ctx, 1, 2, period.ID); !errors.Is(
		err, repository.ErrVacationNotFound,
	) {
		t.Errorf("cross-company admin delete = %v, want ErrVacationNotFound", err)
	}
}
