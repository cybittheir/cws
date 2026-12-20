package domain

import (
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
