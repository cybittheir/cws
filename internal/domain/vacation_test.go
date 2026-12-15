package domain

import (
	"testing"
	"time"
)

func testDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestVacationSettingsDefaultsAndNormalize(t *testing.T) {
	settings := DefaultVacationSettings(7)
	if settings.CompanyID != 7 {
		t.Errorf("CompanyID = %d, want 7", settings.CompanyID)
	}
	if settings.PlanningOpenMonth != int(time.November) {
		t.Errorf("PlanningOpenMonth = %d, want November", settings.PlanningOpenMonth)
	}
	if settings.MaxShiftDays != VacationMaxShiftDays {
		t.Errorf("MaxShiftDays = %d, want %d", settings.MaxShiftDays, VacationMaxShiftDays)
	}

	broken := VacationSettings{
		CompanyID:             1,
		PlanningOpenMonth:     0,
		PlanningDeadlineMonth: 13,
		PlanningDeadlineDay:   99,
		MaxShiftDays:          -3,
		ConfirmDaysBefore:     99,
	}
	repaired := broken.Normalize()

	if repaired.PlanningOpenMonth != int(time.November) {
		t.Errorf("PlanningOpenMonth = %d, want November", repaired.PlanningOpenMonth)
	}
	if repaired.PlanningDeadlineMonth != int(time.December) {
		t.Errorf("PlanningDeadlineMonth = %d, want December", repaired.PlanningDeadlineMonth)
	}
	if repaired.PlanningDeadlineDay != 31 {
		t.Errorf("PlanningDeadlineDay = %d, want 31", repaired.PlanningDeadlineDay)
	}
	if repaired.MaxShiftDays != VacationMaxShiftDays {
		t.Errorf("MaxShiftDays = %d, want default", repaired.MaxShiftDays)
	}
	if repaired.ConfirmDaysBefore != VacationConfirmDaysBefore {
		t.Errorf("ConfirmDaysBefore = %d, want default", repaired.ConfirmDaysBefore)
	}
}

func TestVacationDeadlineClampsShortMonth(t *testing.T) {
	settings := VacationSettings{
		CompanyID:             1,
		PlanningOpenMonth:     11,
		PlanningDeadlineMonth: 2,
		PlanningDeadlineDay:   31,
		MaxShiftDays:          7,
		ConfirmDaysBefore:     7,
	}.Normalize()

	deadline := settings.PlanningDeadline(2027)
	if deadline.Month() != time.February || deadline.Day() != 28 {
		t.Errorf("deadline = %s, want 28 February", deadline.Format("2006-01-02"))
	}
}

func TestVacationPlanningWindow(t *testing.T) {
	settings := DefaultVacationSettings(1)

	cases := []struct {
		day  time.Time
		want bool
	}{
		{testDate(2026, time.October, 31), false},
		{testDate(2026, time.November, 1), true},
		{testDate(2026, time.December, 31), true},
		{testDate(2027, time.January, 1), false},
	}

	for _, testCase := range cases {
		if got := settings.PlanningOpen(2027, testCase.day); got != testCase.want {
			t.Errorf(
				"PlanningOpen(2027, %s) = %v, want %v",
				testCase.day.Format("2006-01-02"), got, testCase.want,
			)
		}
	}

	if !settings.PlanningDeadlinePassed(2027, testDate(2027, time.January, 1)) {
		t.Error("deadline must be considered passed in January")
	}
}

func TestVacationShiftLimit(t *testing.T) {
	cases := []struct {
		name     string
		actual   [2]string
		exceeded bool
	}{
		{"same dates", [2]string{"2027-06-01", "2027-06-14"}, false},
		{"start seven days earlier", [2]string{"2027-05-25", "2027-06-14"}, false},
		{"end seven days later", [2]string{"2027-06-01", "2027-06-21"}, false},
		{"start eight days earlier", [2]string{"2027-05-24", "2027-06-14"}, true},
		{"end eight days later", [2]string{"2027-06-01", "2027-06-22"}, true},
		{"invalid date", [2]string{"not-a-date", "2027-06-14"}, true},
	}

	for _, testCase := range cases {
		got := ShiftExceedsLimit(
			"2027-06-01", "2027-06-14",
			testCase.actual[0], testCase.actual[1],
			VacationMaxShiftDays,
		)
		if got != testCase.exceeded {
			t.Errorf("%s: ShiftExceedsLimit = %v, want %v", testCase.name, got, testCase.exceeded)
		}
	}
}

func TestVacationOverlaps(t *testing.T) {
	if !VacationOverlaps("2027-06-01", "2027-06-14", "2027-06-14", "2027-06-20") {
		t.Error("touching periods must overlap")
	}
	if VacationOverlaps("2027-06-01", "2027-06-14", "2027-06-15", "2027-06-20") {
		t.Error("separate periods must not overlap")
	}
	if VacationOverlaps("bad", "2027-06-14", "2027-06-15", "2027-06-20") {
		t.Error("invalid dates must not report an overlap")
	}
}

func TestVacationTransitions(t *testing.T) {
	if !CanFixVacation(VacationStatusPlanning) {
		t.Error("planning must be fixable")
	}
	if CanFixVacation(VacationStatusApproved) {
		t.Error("approved must not be fixable again")
	}
	if !CanRequestVacationChange(VacationStatusApproved) {
		t.Error("approved must allow a change request")
	}
	if !CanRequestVacationChange(VacationStatusNeedsClarification) {
		t.Error("needs_clarification must allow a new change request")
	}
	if !CanRequestVacationCancel(VacationStatusApproved) {
		t.Error("approved must allow a cancel request")
	}
	if !CanResolveVacationRequest(VacationStatusChangeRequested) {
		t.Error("change_requested must be resolvable")
	}
	if !CanResolveVacationRequest(VacationStatusCancelRequested) {
		t.Error("cancel_requested must be resolvable")
	}
	if !CanConfirmVacation(VacationStatusApproved) {
		t.Error("approved must be confirmable")
	}
	for _, status := range []string{
		VacationStatusPlanning,
		VacationStatusLocked,
		VacationStatusChangeRequested,
		VacationStatusCancelRequested,
		VacationStatusCancelled,
	} {
		if CanConfirmVacation(status) {
			t.Errorf("%s must not be confirmable", status)
		}
	}
}

func TestVacationValidators(t *testing.T) {
	if err := ValidateVacationPeriodInput(VacationPeriodInput{
		PlannedStart: "2027-06-14",
		PlannedEnd:   "2027-06-01",
	}); err == nil {
		t.Error("reversed period must be rejected")
	}
	if err := ValidateVacationPeriodInput(VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}); err != nil {
		t.Errorf("valid period rejected: %v", err)
	}
	if err := ValidateVacationChangeInput(VacationChangeInput{
		ActualStart: "2027-06-01",
		ActualEnd:   "2027-06-14",
	}); err != nil {
		t.Errorf("valid change rejected: %v", err)
	}
}

func TestVacationPeriodEffectiveDates(t *testing.T) {
	period := VacationPeriod{
		PlannedStart:   "2027-06-01",
		PlannedEnd:     "2027-06-14",
		Status:         VacationStatusChangeRequested,
		ActualStart:    "2027-06-03",
		ActualEnd:      "2027-06-16",
		RequestedStart: "2027-06-04",
		RequestedEnd:   "2027-06-17",
	}

	if period.ScheduledStart() != "2027-06-03" || period.ScheduledEnd() != "2027-06-16" {
		t.Errorf(
			"scheduled dates = %s – %s, want the approved actual dates",
			period.ScheduledStart(), period.ScheduledEnd(),
		)
	}
	if !period.Published() || !period.Fixed() || !period.HasActual() {
		t.Error("published/fixed/actual flags are wrong")
	}
	if VacationCanEditPlanned(period, DefaultVacationSettings(1), testDate(2026, time.November, 10)) {
		t.Error("a change-requested period must not be editable through the planning form")
	}
}

func TestVacationStatusLabels(t *testing.T) {
	for _, status := range []string{
		VacationStatusPlanning,
		VacationStatusLocked,
		VacationStatusApproved,
		VacationStatusNeedsClarification,
		VacationStatusChangeRequested,
		VacationStatusCancelRequested,
		VacationStatusCancelled,
	} {
		if !ValidVacationStatus(status) {
			t.Errorf("%s must be a known status", status)
		}
		if VacationStatusLabel(status) == "" || VacationStatusLabel(status) == status {
			t.Errorf("%s has no Russian label", status)
		}
	}
}
