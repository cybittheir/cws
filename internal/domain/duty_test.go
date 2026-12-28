package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateDutyAssignmentInput(t *testing.T) {
	valid := []DutyAssignmentInput{
		{EmployeeID: 1, DateStart: "2026-12-20"},
		{EmployeeID: 1, DateStart: "2026-12-20", DateEnd: "2026-12-22", Note: "Офис"},
		{EmployeeID: 2, DateStart: "2026-12-20", DateEnd: "2026-12-20"},
	}
	for _, input := range valid {
		if err := ValidateDutyAssignmentInput(input); err != nil {
			t.Errorf("ValidateDutyAssignmentInput(%+v) = %v, want nil", input, err)
		}
	}

	invalid := map[string]DutyAssignmentInput{
		"no employee":   {DateStart: "2026-12-20"},
		"bad start":     {EmployeeID: 1, DateStart: "20.12.2026"},
		"bad end":       {EmployeeID: 1, DateStart: "2026-12-20", DateEnd: "2026-13-01"},
		"end before":    {EmployeeID: 1, DateStart: "2026-12-22", DateEnd: "2026-12-20"},
		"note too long": {EmployeeID: 1, DateStart: "2026-12-20", Note: strings.Repeat("а", DutyMaxNoteLength+1)},
	}
	for name, input := range invalid {
		if err := ValidateDutyAssignmentInput(input); err == nil {
			t.Errorf("%s: ValidateDutyAssignmentInput() = nil, want error", name)
		}
	}
}

func TestDutyAssignmentLabels(t *testing.T) {
	single := DutyAssignment{DateStart: "2026-12-20", DateEnd: "2026-12-20"}
	if got := single.DateRangeLabel(); got != "20.12.2026" {
		t.Errorf("single DateRangeLabel() = %q", got)
	}

	period := DutyAssignment{DateStart: "2026-12-20", DateEnd: "2026-12-22"}
	if got := period.DateRangeLabel(); got != "20.12.2026 — 22.12.2026" {
		t.Errorf("period DateRangeLabel() = %q", got)
	}

	if got := (DutyHistoryEntry{Action: "updated"}).ActionLabel(); got != "Изменено" {
		t.Errorf("updated ActionLabel() = %q", got)
	}
	if got := (DutyHistoryEntry{Action: "deleted"}).ActionLabel(); got != "Удалено" {
		t.Errorf("deleted ActionLabel() = %q", got)
	}
}

func TestDutyShiftModesAndValidation(t *testing.T) {
	working, err := ParseDutyShift("", "")
	if err != nil {
		t.Fatalf("empty shift = %v", err)
	}
	if working.Mode() != DutyShiftModeWorkingDay || working.StartMinutes() != 9*60 ||
		working.EndMinutes() != 18*60 || working.Label() != "рабочий день, 09:00–18:00" {
		t.Fatalf("working day shift = %+v (%s, %d-%d)", working, working.Mode(), working.StartMinutes(), working.EndMinutes())
	}

	daily, err := ParseDutyShift("07:00", "")
	if err != nil {
		t.Fatalf("start-only shift = %v", err)
	}
	if daily.Mode() != DutyShiftModeDaily || daily.EndMinutes() != 24*60+7*60 ||
		daily.Label() != "круглосуточно, с 07:00" {
		t.Fatalf("daily shift = %+v (%s)", daily, daily.Mode())
	}
	equal, err := ParseDutyShift("08:00", "08:00")
	if err != nil || equal.End != "" || equal.Mode() != DutyShiftModeDaily {
		t.Fatalf("equal start/end must mean 24h: %+v, err=%v", equal, err)
	}

	timed, err := ParseDutyShift("09:00", "18:00")
	if err != nil {
		t.Fatalf("timed shift = %v", err)
	}
	if timed.Mode() != DutyShiftModeTimed || timed.Overnight() ||
		timed.StartMinutes() != 9*60 || timed.EndMinutes() != 18*60 ||
		timed.Label() != "09:00–18:00" {
		t.Fatalf("timed shift = %+v", timed)
	}

	overnight, err := ParseDutyShift("20:00", "08:00")
	if err != nil {
		t.Fatalf("overnight shift = %v", err)
	}
	if !overnight.Overnight() || overnight.EndMinutes() != 8*60 ||
		overnight.Label() != "20:00–08:00" {
		t.Fatalf("overnight shift = %+v", overnight)
	}

	untilMidnight, err := ParseDutyShift("08:00", "00:00")
	if err != nil {
		t.Fatalf("shift until midnight = %v", err)
	}
	if untilMidnight.Overnight() || untilMidnight.EndMinutes() != 24*60 {
		t.Fatalf("shift until midnight = %+v, overnight=%v", untilMidnight, untilMidnight.Overnight())
	}

	invalid := []struct {
		start, end string
		want       error
	}{
		{"", "18:00", ErrDutyShiftEndWithoutStart},
		{"25:00", "", ErrDutyShiftStartInvalid},
		{"24:00", "08:00", ErrDutyShiftStartInvalid},
		{"09:00", "25:00", ErrDutyShiftEndInvalid},
		{"09:00", "abc", ErrDutyShiftEndInvalid},
	}
	for _, tc := range invalid {
		if _, err := ParseDutyShift(tc.start, tc.end); !errors.Is(err, tc.want) {
			t.Errorf("ParseDutyShift(%q, %q) = %v, want %v", tc.start, tc.end, err, tc.want)
		}
	}

	department := Department{DutyShiftStart: "07:00"}
	if department.DutyShiftLabel() != "круглосуточно, с 07:00" {
		t.Errorf("department DutyShiftLabel() = %q", department.DutyShiftLabel())
	}
	assignment := DutyAssignment{DutyShiftStart: "20:00", DutyShiftEnd: "08:00"}
	if assignment.DutyShiftLabel() != "20:00–08:00" {
		t.Errorf("assignment DutyShiftLabel() = %q", assignment.DutyShiftLabel())
	}
}

func TestDutyDepartmentFilterSelection(t *testing.T) {
	if got := JoinDutyDepartmentIDs([]int{3, 1, 3, 0, -2}); got != "1,3" {
		t.Fatalf("JoinDutyDepartmentIDs() = %q, want 1,3", got)
	}
	if got := ParseDutyDepartmentIDs("3, 1, bad, 3, 0"); len(got) != 2 || got[0] != 1 || got[1] != 3 {
		t.Fatalf("ParseDutyDepartmentIDs() = %v, want [1 3]", got)
	}

	// Before an explicit choice only the own department is selected.
	selected := SelectedDutyDepartmentIDs(false, []int{2, 3}, 1)
	if !selected[1] || selected[2] || selected[3] {
		t.Fatalf("default selection = %v, want own department only", selected)
	}

	// An explicit empty choice means "show none".
	selected = SelectedDutyDepartmentIDs(true, nil, 1)
	if len(selected) != 0 {
		t.Fatalf("explicit empty selection = %v, want none", selected)
	}

	selected = SelectedDutyDepartmentIDs(true, []int{2, 3}, 1)
	if selected[1] || !selected[2] || !selected[3] {
		t.Fatalf("explicit selection = %v, want departments 2 and 3", selected)
	}
}

func TestCalendarLayerDutiesAndBookingModules(t *testing.T) {
	if !ValidCalendarLayer(CalendarLayerDuties) {
		t.Fatal("duties layer must be a valid calendar layer")
	}
	hidden := JoinHiddenCalendarLayers([]string{CalendarLayerDuties, CalendarLayerPersonal})
	if hidden != CalendarLayerPersonal+","+CalendarLayerDuties {
		t.Fatalf("JoinHiddenCalendarLayers() = %q", hidden)
	}

	settings := DefaultCompanySettings(1)
	if !settings.CarBookingEnabled || !settings.MeetingRoomBookingEnabled || !settings.DutiesEnabled {
		t.Fatalf("calendar modules must be enabled by default: %+v", settings)
	}
	if !settings.BookingEnabled(BookingResourceCar) ||
		!settings.BookingEnabled(BookingResourceMeetingRoom) ||
		settings.BookingEnabled("unknown") || !settings.AnyBookingEnabled() {
		t.Fatalf("BookingEnabled defaults = %+v", settings)
	}

	settings.CarBookingEnabled = false
	if settings.BookingEnabled(BookingResourceCar) || !settings.AnyBookingEnabled() {
		t.Fatalf("disabled car must be reported as disabled: %+v", settings)
	}
	settings.MeetingRoomBookingEnabled = false
	if settings.AnyBookingEnabled() {
		t.Fatal("AnyBookingEnabled() must be false when both resources are disabled")
	}
}
