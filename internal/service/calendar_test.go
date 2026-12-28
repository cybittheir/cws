package service

import (
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func calendarTestInput(view string, anchor time.Time, settings domain.CalendarSettings) CalendarInput {
	return CalendarInput{
		View:     view,
		Anchor:   anchor,
		Today:    anchor,
		Location: time.UTC,
		Settings: settings,
	}
}

func findCalendarDay(t *testing.T, month CalendarMonthView, date string) CalendarDayView {
	t.Helper()

	for _, week := range month.Weeks {
		for _, day := range week.Days {
			if day.Date == date {
				return day
			}
		}
	}

	t.Fatalf("date %s not found in month grid", date)

	return CalendarDayView{}
}

func TestBuildCalendarWeekStartsMondayByDefault(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewWeek,
		time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)

	view := BuildCalendar(input)

	if len(view.Week.Days) != 7 {
		t.Fatalf("week has %d days, want 7", len(view.Week.Days))
	}

	if view.Week.Days[0].Date != "2026-12-14" {
		t.Errorf("first day = %s, want 2026-12-14 (Monday)", view.Week.Days[0].Date)
	}

	if view.Week.Days[6].Date != "2026-12-20" {
		t.Errorf("last day = %s, want 2026-12-20", view.Week.Days[6].Date)
	}
}

func TestBuildCalendarShowsDutyAssignmentOnEveryDayOfRange(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Duties = []domain.DutyAssignment{{
		ID:           7,
		EmployeeID:   2,
		EmployeeName: "Петров Иван",
		DateStart:    "2026-12-20",
		DateEnd:      "2026-12-22",
		Note:         "Офис",
	}}

	view := BuildCalendar(input)
	firstDay := findCalendarDay(t, view.Month, "2026-12-20")
	if len(firstDay.Duties) != 1 || firstDay.Duties[0].ID != 7 ||
		firstDay.Duties[0].Employee != "Петров Иван" || firstDay.Duties[0].Note != "Офис" || !firstDay.HasItems {
		t.Fatalf("first duty day = %+v", firstDay)
	}
	if middle := findCalendarDay(t, view.Month, "2026-12-21"); len(middle.Duties) != 1 {
		t.Fatalf("middle duty day = %+v, want one duty", middle)
	}
	if last := findCalendarDay(t, view.Month, "2026-12-22"); len(last.Duties) != 1 {
		t.Fatalf("last duty day = %+v, want one duty", last)
	}
	if before := findCalendarDay(t, view.Month, "2026-12-19"); len(before.Duties) != 0 {
		t.Fatalf("day before duty range = %+v, want no duties", before)
	}
	if after := findCalendarDay(t, view.Month, "2026-12-23"); len(after.Duties) != 0 {
		t.Fatalf("day after duty range = %+v, want no duties", after)
	}
}

func findWeekDay(t *testing.T, week CalendarWeekView, date string) CalendarDayView {
	t.Helper()
	for _, day := range week.Days {
		if day.Date == date {
			return day
		}
	}

	t.Fatalf("date %s not found in week grid", date)

	return CalendarDayView{}
}

func TestBuildCalendarMarksDutyShiftTime(t *testing.T) {
	anchor := time.Date(2026, time.December, 21, 0, 0, 0, 0, time.UTC)

	t.Run("working day without shift time", func(t *testing.T) {
		input := calendarTestInput(domain.CalendarViewWeek, anchor, domain.DefaultCalendarSettings(1))
		input.Duties = []domain.DutyAssignment{{
			ID: 1, EmployeeName: "Петров Иван", DateStart: "2026-12-21", DateEnd: "2026-12-21",
		}}
		view := BuildCalendar(input)
		day := findWeekDay(t, view.Week, "2026-12-21")
		if len(day.Duties) != 1 {
			t.Fatalf("duties = %+v, want one", day.Duties)
		}
		duty := day.Duties[0]
		if duty.AllDay || duty.Mode != domain.DutyShiftModeWorkingDay ||
			duty.TimeLabel != "рабочий день, 09:00–18:00" ||
			duty.StartMinutes != 9*60 || duty.EndMinutes != 18*60 {
			t.Fatalf("working-day duty = %+v", duty)
		}
		if view.GridStartMinutes != 8*60 || view.GridEndMinutes != 20*60 {
			t.Fatalf("working-day grid = %d-%d, want default 08:00-20:00",
				view.GridStartMinutes, view.GridEndMinutes)
		}
	})

	t.Run("start time only is round-the-clock with time on range edges", func(t *testing.T) {
		input := calendarTestInput(domain.CalendarViewWeek, anchor, domain.DefaultCalendarSettings(1))
		input.Duties = []domain.DutyAssignment{{
			ID: 2, EmployeeName: "Петров Иван", DateStart: "2026-12-21", DateEnd: "2026-12-23",
			DutyShiftStart: "07:00",
		}}
		view := BuildCalendar(input)
		labels := map[string]string{
			"2026-12-21": "круглосуточно, с 07:00",
			"2026-12-22": "круглосуточно",
			"2026-12-23": "до 07:00",
		}
		for date, wantLabel := range labels {
			day := findWeekDay(t, view.Week, date)
			if len(day.Duties) != 1 {
				t.Fatalf("%s duties = %+v, want one", date, day.Duties)
			}
			duty := day.Duties[0]
			if !duty.AllDay || duty.Mode != domain.DutyShiftModeDaily ||
				duty.TimeLabel != wantLabel {
				t.Fatalf("%s daily duty = %+v, want label %q", date, duty, wantLabel)
			}
		}
		if after := findWeekDay(t, view.Week, "2026-12-24"); len(after.Duties) != 0 {
			t.Fatalf("day after daily range = %+v, want none", after.Duties)
		}

		singleInput := calendarTestInput(domain.CalendarViewWeek, anchor, domain.DefaultCalendarSettings(1))
		singleInput.Duties = []domain.DutyAssignment{{
			ID: 5, EmployeeName: "Петров Иван", DateStart: "2026-12-21", DateEnd: "2026-12-21",
			DutyShiftStart: "07:00",
		}}
		single := findWeekDay(t, BuildCalendar(singleInput).Week, "2026-12-21")
		if len(single.Duties) != 1 || single.Duties[0].TimeLabel != "круглосуточно, с 07:00 до 07:00" {
			t.Fatalf("single-day daily duty = %+v", single.Duties)
		}
	})

	t.Run("timed shift widens the grid and is positioned", func(t *testing.T) {
		input := calendarTestInput(domain.CalendarViewWeek, anchor, domain.DefaultCalendarSettings(1))
		input.Duties = []domain.DutyAssignment{{
			ID: 3, EmployeeName: "Петров Иван", DateStart: "2026-12-21", DateEnd: "2026-12-21",
			DutyShiftStart: "07:00", DutyShiftEnd: "19:00",
		}}
		view := BuildCalendar(input)
		day := findWeekDay(t, view.Week, "2026-12-21")
		if len(day.Duties) != 1 {
			t.Fatalf("duties = %+v, want one", day.Duties)
		}
		duty := day.Duties[0]
		if duty.AllDay || duty.Mode != domain.DutyShiftModeTimed ||
			duty.TimeLabel != "07:00–19:00" ||
			duty.StartMinutes != 7*60 || duty.EndMinutes != 19*60 {
			t.Fatalf("timed duty = %+v", duty)
		}
		if duty.Height <= 0 || duty.Width <= 0 {
			t.Fatalf("timed duty was not positioned: %+v", duty)
		}
		if view.GridStartMinutes != 7*60 || view.GridEndMinutes != 20*60 {
			t.Fatalf("timed duty grid = %d-%d, want 07:00-20:00",
				view.GridStartMinutes, view.GridEndMinutes)
		}
	})

	t.Run("overnight shift continues into the next day", func(t *testing.T) {
		input := calendarTestInput(domain.CalendarViewWeek, anchor, domain.DefaultCalendarSettings(1))
		input.Duties = []domain.DutyAssignment{{
			ID: 4, EmployeeName: "Петров Иван", DateStart: "2026-12-21", DateEnd: "2026-12-21",
			DutyShiftStart: "20:00", DutyShiftEnd: "08:00",
		}}
		view := BuildCalendar(input)
		first := findWeekDay(t, view.Week, "2026-12-21")
		if len(first.Duties) != 1 || first.Duties[0].StartMinutes != 20*60 ||
			first.Duties[0].EndMinutes != 24*60 || first.Duties[0].TimeLabel != "20:00–08:00" ||
			first.Duties[0].AllDay {
			t.Fatalf("overnight first day = %+v", first.Duties)
		}
		next := findWeekDay(t, view.Week, "2026-12-22")
		if len(next.Duties) != 1 || !next.Duties[0].Continuation ||
			next.Duties[0].StartMinutes != 0 || next.Duties[0].EndMinutes != 8*60 ||
			next.Duties[0].DOMID == "duty-4" {
			t.Fatalf("overnight continuation = %+v", next.Duties)
		}
		after := findWeekDay(t, view.Week, "2026-12-23")
		if len(after.Duties) != 0 {
			t.Fatalf("day after overnight range = %+v, want none", after.Duties)
		}
	})
}

func TestBuildCalendarWeekStartsSundayWhenConfigured(t *testing.T) {
	settings := domain.DefaultCalendarSettings(1)
	settings.WeekStart = domain.CalendarWeekStartSunday

	input := calendarTestInput(
		domain.CalendarViewWeek,
		time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC),
		settings,
	)

	view := BuildCalendar(input)

	if view.Week.Days[0].Date != "2026-12-13" {
		t.Errorf("first day = %s, want 2026-12-13 (Sunday)", view.Week.Days[0].Date)
	}
}

func TestBuildCalendarMonthIncludesLeapDay(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2028, time.February, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)

	view := BuildCalendar(input)
	day := findCalendarDay(t, view.Month, "2028-02-29")

	if !day.InMonth || day.Day != 29 {
		t.Errorf("leap day = %+v, want 29 February in month", day)
	}
}

func TestBuildCalendarOverlaysHolidaysAndWorkingDays(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Days = []domain.CalendarDay{
		{Date: "2026-12-31", Kind: domain.CalendarDayPublicHoliday, Name: "Новый год"},
		{Date: "2026-12-19", Kind: domain.CalendarDayWorkingDay},
	}

	view := BuildCalendar(input)

	holiday := findCalendarDay(t, view.Month, "2026-12-31")
	if !holiday.IsHoliday || !holiday.IsDayOff || holiday.HolidayName != "Новый год" {
		t.Errorf("holiday day = %+v, want holiday day off with name", holiday)
	}

	working := findCalendarDay(t, view.Month, "2026-12-19")
	if !working.IsWorking || working.IsDayOff || working.IsWeekend != true {
		t.Errorf("working day = %+v, want working override on Saturday", working)
	}
}

func TestBuildCalendarAddsBirthdaysAndEvents(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.UserID = 5
	input.Birthdays = []repository.BirthdayRecord{
		{UserID: 1, LastName: "Петров", FirstName: "Иван", Month: 12, Day: 16},
	}
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, UserID: 0, Title: "Корпоратив",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			Kind: domain.CalendarEventCompany,
		},
		{
			ID: 2, CompanyID: 1, UserID: 5, Title: "Отпуск",
			DateStart: "2026-12-17", DateEnd: "2026-12-18",
			Kind: domain.CalendarEventPersonal,
		},
	}

	view := BuildCalendar(input)

	day := findCalendarDay(t, view.Month, "2026-12-16")
	if len(day.Birthdays) != 1 || day.Birthdays[0] != "Петров И." {
		t.Errorf("birthdays = %v, want [Петров И.]", day.Birthdays)
	}
	if len(day.Events) != 1 || day.Events[0].Editable {
		t.Errorf("company event on 16th = %+v, want one non-editable event", day.Events)
	}

	personal := findCalendarDay(t, view.Month, "2026-12-17")
	if len(personal.Events) != 1 || !personal.Events[0].Editable {
		t.Errorf("personal event on 17th = %+v, want one editable event", personal.Events)
	}

	second := findCalendarDay(t, view.Month, "2026-12-18")
	if len(second.Events) != 1 {
		t.Errorf("multi-day event on 18th = %+v, want one event", second.Events)
	}
}

func TestBuildCalendarShowsVacationOnFirstDayInCompanyTimeZone(t *testing.T) {
	location, err := time.LoadLocation("Asia/Vladivostok")
	if err != nil {
		t.Fatalf("LoadLocation() error = %v", err)
	}

	input := CalendarInput{
		View:     domain.CalendarViewMonth,
		Anchor:   time.Date(2027, time.June, 1, 0, 0, 0, 0, location),
		Today:    time.Date(2027, time.June, 1, 0, 0, 0, 0, location),
		Location: location,
		Settings: domain.DefaultCalendarSettings(1),
		UserID:   2,
		Vacations: []domain.VacationPeriod{
			{
				ID:           1,
				UserID:       2,
				LastName:     "Петров",
				FirstName:    "Иван",
				PlannedStart: "2027-06-01",
				PlannedEnd:   "2027-06-14",
				Status:       domain.VacationStatusPlanning,
			},
		},
	}

	view := BuildCalendar(input)

	for _, date := range []string{"2027-06-01", "2027-06-14"} {
		day := findCalendarDay(t, view.Month, date)
		if len(day.Vacations) != 1 {
			t.Errorf("vacation on %s = %+v, want one visible period", date, day.Vacations)
		}
	}

	for _, date := range []string{"2027-05-31", "2027-06-15"} {
		day := findCalendarDay(t, view.Month, date)
		if len(day.Vacations) != 0 {
			t.Errorf("vacation outside the period on %s = %+v, want none", date, day.Vacations)
		}
	}
}

func TestBuildCalendarCelebratesFebruary29InNonLeapYear(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Birthdays = []repository.BirthdayRecord{
		{UserID: 1, LastName: "Петров", FirstName: "Иван", Month: 2, Day: 29},
	}

	view := BuildCalendar(input)
	day := findCalendarDay(t, view.Month, "2027-02-28")

	if len(day.Birthdays) != 1 {
		t.Errorf("birthdays on 28 February = %v, want the 29 February birthday", day.Birthdays)
	}
}

func TestBuildCalendarExpandsYearlyRecurringEvent(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.December, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, Title: "День компании",
			DateStart: "2019-12-16", DateEnd: "2019-12-16",
			Kind:       domain.CalendarEventCompany,
			Recurrence: domain.CalendarRecurrenceYearlyDate,
		},
	}

	view := BuildCalendar(input)
	day := findCalendarDay(t, view.Month, "2026-12-16")

	if len(day.SharedEvents) != 1 || day.SharedEvents[0].Title != "День компании" {
		t.Errorf("recurring event on 16 December = %+v, want one occurrence", day.SharedEvents)
	}
}

func TestBuildCalendarExpandsNthAndLastWeekday(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.September, 1, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, Title: "Вторая суббота",
			DateStart: "2020-09-12", DateEnd: "2020-09-12",
			Kind:              domain.CalendarEventMemorable,
			Recurrence:        domain.CalendarRecurrenceNthWeekday,
			RecurrenceMonth:   9,
			RecurrenceWeekday: int(time.Saturday),
			RecurrenceNth:     2,
		},
		{
			ID: 2, CompanyID: 1, Title: "Последняя пятница",
			DateStart: "2020-09-25", DateEnd: "2020-09-25",
			Kind:              domain.CalendarEventProfessional,
			Recurrence:        domain.CalendarRecurrenceLastWeekday,
			RecurrenceMonth:   9,
			RecurrenceWeekday: int(time.Friday),
		},
	}

	view := BuildCalendar(input)

	second := findCalendarDay(t, view.Month, "2026-09-12")
	if len(second.SharedEvents) != 1 || second.SharedEvents[0].ID != 1 {
		t.Errorf("second Saturday = %+v, want event 1", second.SharedEvents)
	}

	last := findCalendarDay(t, view.Month, "2026-09-25")
	if len(last.SharedEvents) != 1 || last.SharedEvents[0].ID != 2 {
		t.Errorf("last Friday = %+v, want event 2", last.SharedEvents)
	}
}

func TestBuildCalendarSplitsPersonalAndSharedEventsInWeek(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewWeek,
		time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.UserID = 5
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, UserID: 0, Title: "Корпоратив",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			Kind: domain.CalendarEventCompany,
		},
		{
			ID: 2, CompanyID: 1, UserID: 5, Title: "Встреча",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			Kind: domain.CalendarEventPersonal,
		},
	}

	view := BuildCalendar(input)

	var day CalendarDayView
	for _, candidate := range view.Week.Days {
		if candidate.Date == "2026-12-16" {
			day = candidate
			break
		}
	}

	if len(day.PersonalEvents) != 1 || day.PersonalEvents[0].Title != "Встреча" {
		t.Errorf("personal events = %+v, want the personal meeting", day.PersonalEvents)
	}
	if len(day.SharedEvents) != 1 || day.SharedEvents[0].Title != "Корпоратив" {
		t.Errorf("shared events = %+v, want the company event", day.SharedEvents)
	}
}

func TestBuildCalendarRemindersRespectWindow(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewMonth,
		time.Date(2026, time.December, 10, 0, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, Title: "Скоро",
			DateStart: "2026-12-15", DateEnd: "2026-12-15",
			Kind:             domain.CalendarEventCompany,
			RemindDaysBefore: 7,
		},
		{
			ID: 2, CompanyID: 1, Title: "Не скоро",
			DateStart: "2026-12-25", DateEnd: "2026-12-25",
			Kind:             domain.CalendarEventCompany,
			RemindDaysBefore: 7,
		},
		{
			ID: 3, CompanyID: 1, Title: "Ежегодное",
			DateStart: "2020-12-16", DateEnd: "2020-12-16",
			Kind:             domain.CalendarEventMemorable,
			Recurrence:       domain.CalendarRecurrenceYearlyDate,
			RemindDaysBefore: 7,
		},
	}

	view := BuildCalendar(input)

	if len(view.Reminders) != 2 {
		t.Fatalf("reminders = %+v, want two upcoming reminders", view.Reminders)
	}
	if view.Reminders[0].Title != "Скоро" || view.Reminders[1].Title != "Ежегодное" {
		t.Errorf("reminders = %+v, want sorted upcoming events", view.Reminders)
	}
}

func TestBuildCalendarWeekGridSplitsTimesAndMasksHiddenDetails(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewWeek,
		time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.UserID = 5
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, UserID: 5, Title: "Встреча",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: false, StartTime: "09:00", EndTime: "11:00",
			Kind: domain.CalendarEventPersonal,
		},
		{
			ID: 2, CompanyID: 1, Title: "Праздник",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: true, Kind: domain.CalendarEventCompany,
		},
		{
			ID: 3, CompanyID: 1, UserID: 9, Title: "Секрет",
			Description: "Тайна", DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: false, StartTime: "10:00", EndTime: "12:00",
			HideDetails: true, Kind: domain.CalendarEventPersonal,
		},
		{
			ID: 4, CompanyID: 1, UserID: 9, Title: "Открытое",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			AllDay: true, Kind: domain.CalendarEventPersonal,
		},
	}

	view := BuildCalendar(input)

	if view.GridStartMinutes != 8*60 || view.GridEndMinutes != 20*60 {
		t.Errorf("grid bounds = %d..%d, want 08:00..20:00", view.GridStartMinutes, view.GridEndMinutes)
	}
	if view.GridHeight != 720 || len(view.GridHours) != 12 {
		t.Errorf("grid height = %d, hours = %v", view.GridHeight, view.GridHours)
	}

	var day CalendarDayView
	for _, item := range view.Week.Days {
		if item.Date == "2026-12-16" {
			day = item
			break
		}
	}

	if len(day.AllDayEvents) != 2 {
		t.Errorf("all-day events = %+v, want company and visible colleague events", day.AllDayEvents)
	}
	if len(day.TimedEvents) != 2 {
		t.Errorf("timed events = %+v, want own and colleague events", day.TimedEvents)
	}

	var own, hidden CalendarEventView
	for _, event := range day.TimedEvents {
		if event.ID == 1 {
			own = event
		}
		if event.ID == 3 {
			hidden = event
		}
	}

	if own.TimeLabel != "09:00–11:00" || own.Top <= 0 || own.Height <= 0 || own.Width <= 0 {
		t.Errorf("own timed event = %+v, want positioned 09:00–11:00", own)
	}
	// 09:00 is 60 minutes into the 12-hour grid and the event lasts 2 hours.
	wantTop := 60.0 / 720.0 * 100
	wantHeight := 120.0 / 720.0 * 100
	if diffFloat(own.Top, wantTop) > 0.01 || diffFloat(own.Height, wantHeight) > 0.01 {
		t.Errorf("own position = top %.3f height %.3f, want %.3f/%.3f", own.Top, own.Height, wantTop, wantHeight)
	}
	if !hidden.Hidden || hidden.Title != "Занято" || hidden.Description != "" || hidden.Editable {
		t.Errorf("hidden colleague event = %+v, want masked placeholder", hidden)
	}

	for _, event := range day.AllDayEvents {
		if event.ID == 4 && (event.Hidden || event.Title != "Открытое" || event.Editable) {
			t.Errorf("visible colleague event = %+v, want title visible but not editable", event)
		}
	}
}

func TestBuildCalendarWeekWidensGridForEarlyAndLateEvents(t *testing.T) {
	input := calendarTestInput(
		domain.CalendarViewWeek,
		time.Date(2026, time.December, 16, 12, 0, 0, 0, time.UTC),
		domain.DefaultCalendarSettings(1),
	)
	input.Events = []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, UserID: 5, Title: "Раннее",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			StartTime: "07:00", EndTime: "08:00", Kind: domain.CalendarEventPersonal,
		},
		{
			ID: 2, CompanyID: 1, UserID: 5, Title: "Позднее",
			DateStart: "2026-12-16", DateEnd: "2026-12-16",
			StartTime: "20:30", EndTime: "21:30", Kind: domain.CalendarEventPersonal,
		},
	}

	view := BuildCalendar(input)

	if view.GridStartMinutes != 7*60 || view.GridEndMinutes != 22*60 {
		t.Errorf("widened grid = %d..%d, want 07:00..22:00", view.GridStartMinutes, view.GridEndMinutes)
	}
	if view.GridHeight != 15*60 {
		t.Errorf("GridHeight = %d, want 900", view.GridHeight)
	}
}

func diffFloat(a, b float64) float64 {
	if a > b {
		return a - b
	}

	return b - a
}

func TestCalendarRangeCoversMonthGrid(t *testing.T) {
	from, to := CalendarRange(
		domain.CalendarViewMonth,
		time.Date(2026, time.November, 15, 0, 0, 0, 0, time.UTC),
		domain.CalendarWeekStartMonday,
		time.UTC,
	)

	if from.Format(domain.CalendarDateLayout) != "2026-10-26" {
		t.Errorf("month range start = %s, want 2026-10-26", from)
	}
	if to.Format(domain.CalendarDateLayout) != "2026-12-06" {
		t.Errorf("month range end = %s, want 2026-12-06", to)
	}
}
