package domain

import "testing"

func TestParseHiddenCalendarLayers(t *testing.T) {
	hidden := ParseHiddenCalendarLayers(" birthdays, unknown,company ,birthdays")

	if !hidden[CalendarLayerBirthdays] || !hidden[CalendarLayerCompany] {
		t.Errorf("hidden layers = %v, want birthdays and company", hidden)
	}
	if len(hidden) != 2 {
		t.Errorf("hidden layers = %v, want unknown codes ignored", hidden)
	}
}

func TestJoinHiddenCalendarLayersKeepsKnownOrder(t *testing.T) {
	joined := JoinHiddenCalendarLayers([]string{
		CalendarLayerDays,
		CalendarLayerPersonal,
		CalendarLayerDays,
		"unknown",
	})

	want := CalendarLayerPersonal + "," + CalendarLayerDays
	if joined != want {
		t.Errorf("JoinHiddenCalendarLayers() = %q, want %q", joined, want)
	}
}

func TestValidateCalendarEventRecurrence(t *testing.T) {
	valid := CalendarEventInput{
		Title:             "День компании",
		DateStart:         "2026-12-16",
		DateEnd:           "2026-12-16",
		Kind:              CalendarEventCompany,
		Recurrence:        CalendarRecurrenceNthWeekday,
		RecurrenceMonth:   12,
		RecurrenceWeekday: 3,
		RecurrenceNth:     2,
	}

	if err := ValidateCalendarEventInput(valid); err != nil {
		t.Errorf("ValidateCalendarEventInput(valid) = %v, want nil", err)
	}

	invalid := valid
	invalid.DateEnd = "2026-12-17"
	if err := ValidateCalendarEventInput(invalid); err == nil {
		t.Error("recurring multi-day event must be rejected")
	}

	invalid = valid
	invalid.RemindDaysBefore = 31
	if err := ValidateCalendarEventInput(invalid); err == nil {
		t.Error("reminder over 30 days must be rejected")
	}
}
