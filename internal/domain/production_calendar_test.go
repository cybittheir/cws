package domain

import "testing"

func productionDayByDate(t *testing.T, days []CalendarDayInput, date string) CalendarDayInput {
	t.Helper()

	for _, day := range days {
		if day.Date == date {
			return day
		}
	}

	t.Fatalf("production calendar has no day %s", date)
	return CalendarDayInput{}
}

func TestRussianProductionCalendarIncludesTransfersAndWorkingWeekends(t *testing.T) {
	days2025 := RussianProductionCalendar(2025)

	if got := productionDayByDate(t, days2025, "2025-01-01"); got.Kind != CalendarDayPublicHoliday {
		t.Errorf("2025-01-01 kind = %q, want public holiday", got.Kind)
	}
	if got := productionDayByDate(t, days2025, "2025-11-01"); got.Kind != CalendarDayWorkingDay {
		t.Errorf("2025-11-01 kind = %q, want working day", got.Kind)
	}
	if got := productionDayByDate(t, days2025, "2025-05-02"); got.Kind != CalendarDayMandatoryOff {
		t.Errorf("2025-05-02 kind = %q, want mandatory day off", got.Kind)
	}
	if len(days2025) != 20 {
		t.Errorf("2025 production calendar has %d days, want 20", len(days2025))
	}

	days2024 := RussianProductionCalendar(2024)
	for _, date := range []string{"2024-04-27", "2024-11-02", "2024-12-28"} {
		if got := productionDayByDate(t, days2024, date); got.Kind != CalendarDayWorkingDay {
			t.Errorf("%s kind = %q, want working day", date, got.Kind)
		}
	}
	for _, date := range []string{"2024-04-29", "2024-04-30", "2024-05-10", "2024-12-30", "2024-12-31"} {
		if got := productionDayByDate(t, days2024, date); got.Kind != CalendarDayMandatoryOff {
			t.Errorf("%s kind = %q, want mandatory day off", date, got.Kind)
		}
	}
}

func TestRussianProductionCalendarFallsBackToHolidaysForUnknownYear(t *testing.T) {
	days := RussianProductionCalendar(2035)

	if len(days) != 14 {
		t.Fatalf("2035 production calendar has %d days, want 14 public holidays", len(days))
	}
	for _, day := range days {
		if day.Kind != CalendarDayPublicHoliday {
			t.Errorf("%s kind = %q, want public holiday", day.Date, day.Kind)
		}
	}
	if ProductionCalendarHasTransfers(2035) {
		t.Error("ProductionCalendarHasTransfers(2035) = true, want false")
	}
	if !ProductionCalendarHasTransfers(2026) {
		t.Error("ProductionCalendarHasTransfers(2026) = false, want true")
	}
}
