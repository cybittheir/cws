package service

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
)

func TestBuildCalendarICSEscapesFoldsAndHidesDetails(t *testing.T) {
	now := time.Date(2026, time.December, 17, 10, 0, 0, 0, time.UTC)
	longDescription := strings.TrimSpace(strings.Repeat("Очень длинное описание события, с запятыми; и точкой с запятой. ", 4))
	events := []domain.CalendarEvent{
		{
			ID: 1, CompanyID: 1, Title: "Встреча, обед; план",
			Description: longDescription,
			DateStart:   "2026-12-16", DateEnd: "2026-12-16",
			StartTime: "09:30", EndTime: "10:45",
			Kind: domain.CalendarEventCompany,
		},
		{
			ID: 2, CompanyID: 1, UserID: 7, Title: "Секрет коллеги",
			Description: "Тайное описание",
			DateStart:   "2026-12-20", DateEnd: "2026-12-21",
			AllDay: true, HideDetails: true, Kind: domain.CalendarEventPersonal,
		},
		{
			ID: 3, CompanyID: 1, UserID: 5, Title: "Своё скрытое",
			Description: "Можно владельцу",
			DateStart:   "2026-12-22", DateEnd: "2026-12-22",
			AllDay: true, HideDetails: true, Kind: domain.CalendarEventPersonal,
		},
		{
			ID: 4, CompanyID: 1, Title: "Вторая суббота",
			DateStart: "2020-09-12", DateEnd: "2020-09-12",
			AllDay: true, Kind: domain.CalendarEventMemorable,
			Recurrence:      domain.CalendarRecurrenceNthWeekday,
			RecurrenceMonth: 9, RecurrenceWeekday: int(time.Saturday), RecurrenceNth: 2,
		},
		{
			ID: 5, CompanyID: 1, Title: "Последняя пятница",
			DateStart: "2020-09-25", DateEnd: "2020-09-25",
			AllDay: true, Kind: domain.CalendarEventProfessional,
			Recurrence:      domain.CalendarRecurrenceLastWeekday,
			RecurrenceMonth: 9, RecurrenceWeekday: int(time.Friday),
		},
	}

	ics := BuildCalendarICS(events, 5, "Тестовый календарь", now)

	if !strings.HasPrefix(ics, "BEGIN:VCALENDAR\r\n") ||
		!strings.HasSuffix(ics, "END:VCALENDAR\r\n") {
		t.Fatal("ICS must have VCALENDAR wrapper with CRLF line endings")
	}
	for _, line := range strings.Split(ics, "\r\n") {
		if len(line) > 75 {
			t.Errorf("line exceeds 75 octets (%d): %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("folded line breaks UTF-8 sequence: %q", line)
		}
	}

	for _, fragment := range []string{
		"SUMMARY:Встреча\\, обед\\; план",
		"DTSTART:20261216T093000",
		"DTEND:20261216T104500",
		"SUMMARY:Занято",
		"DTSTART;VALUE=DATE:20261220",
		"DTEND;VALUE=DATE:20261222",
		"TRANSP:OPAQUE",
		"SUMMARY:Своё скрытое",
		"RRULE:FREQ=YEARLY;BYMONTH=9;BYDAY=2SA",
		"RRULE:FREQ=YEARLY;BYMONTH=9;BYDAY=-1FR",
		"X-WR-CALNAME:Тестовый календарь",
	} {
		if !strings.Contains(ics, fragment) {
			t.Errorf("ICS does not contain %q:\n%s", fragment, ics)
		}
	}
	if strings.Contains(ics, "Секрет коллеги") || strings.Contains(ics, "Тайное описание") {
		t.Error("ICS leaks details hidden from the viewer")
	}
	if strings.Contains(ics, "Секрет коллеги") {
		t.Error("hidden colleague title present")
	}

	// Round-trip parse must recover escaped text and folded descriptions.
	result, ok := ParseCalendarICS([]byte(ics), time.UTC)
	if !ok {
		t.Fatal("generated ICS does not parse back")
	}
	if len(result.Events) != len(events) {
		t.Fatalf("parsed %d events, want %d; warnings: %v", len(result.Events), len(events), result.Warnings)
	}
	first := result.Events[0]
	if first.Title != "Встреча, обед; план" {
		t.Errorf("round-trip title = %q", first.Title)
	}
	if first.Description != longDescription {
		t.Errorf("round-trip description = %q, want %q", first.Description, longDescription)
	}
	if first.AllDay || first.StartTime != "09:30" || first.EndTime != "10:45" {
		t.Errorf("round-trip timed event = %+v", first)
	}
	if result.Events[1].Title != "Занято" || result.Events[1].Description != "" {
		t.Errorf("round-trip hidden event = %+v, want placeholder only", result.Events[1])
	}
	if !result.Events[1].AllDay || result.Events[1].DateStart != "2026-12-20" ||
		result.Events[1].DateEnd != "2026-12-21" {
		t.Errorf("round-trip all-day dates = %+v", result.Events[1])
	}
	if result.Events[3].Recurrence != domain.CalendarRecurrenceNthWeekday ||
		result.Events[3].RecurrenceMonth != 9 ||
		result.Events[3].RecurrenceWeekday != int(time.Saturday) ||
		result.Events[3].RecurrenceNth != 2 {
		t.Errorf("round-trip nth weekday recurrence = %+v", result.Events[3])
	}
	if result.Events[4].Recurrence != domain.CalendarRecurrenceLastWeekday ||
		result.Events[4].RecurrenceWeekday != int(time.Friday) {
		t.Errorf("round-trip last weekday recurrence = %+v", result.Events[4])
	}
}

func TestParseCalendarICSTimezonesAndBadEvents(t *testing.T) {
	msk := time.FixedZone("MSK", 3*60*60)
	data := strings.Join([]string{
		"\uFEFFBEGIN:VCALENDAR",
		"VERSION:2.0",
		"BEGIN:VEVENT",
		"UID:utc",
		"DTSTART:20261221T063000Z",
		"DTEND:20261221T073000Z",
		"SUMMARY:Из UTC",
		"DESCRIPTION:Строка 1\\nСтрока 2",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:multi",
		"DTSTART:20261221T090000",
		"DTEND:20261222T100000",
		"SUMMARY:Многодневное со временем",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:no-dates",
		"SUMMARY:Без даты",
		"END:VEVENT",
		"BEGIN:VEVENT",
		"UID:folded",
		"DTSTART;VALUE=DATE:20261225",
		"SUMMARY:Длинное название, которое",
		"  продолжается",
		"END:VEVENT",
		"END:VCALENDAR",
	}, "\r\n")

	result, ok := ParseCalendarICS([]byte(data), msk)
	if !ok {
		t.Fatal("ParseCalendarICS() = invalid, want parsed")
	}
	if len(result.Events) != 2 || result.Skipped != 2 {
		t.Fatalf("events = %+v skipped = %d, want 2 and 2", result.Events, result.Skipped)
	}

	utcEvent := result.Events[0]
	if utcEvent.DateStart != "2026-12-21" || utcEvent.StartTime != "09:30" ||
		utcEvent.EndTime != "10:30" {
		t.Errorf("UTC event = %+v, want 09:30–10:30 MSK", utcEvent)
	}
	if utcEvent.Description != "Строка 1\nСтрока 2" {
		t.Errorf("description = %q, want unescaped newline", utcEvent.Description)
	}
	folded := result.Events[1]
	if folded.Title != "Длинное название, которое продолжается" {
		t.Errorf("unfolded title = %q", folded.Title)
	}
	if !folded.AllDay || folded.DateStart != "2026-12-25" || folded.DateEnd != "2026-12-25" {
		t.Errorf("folded event = %+v", folded)
	}

	if _, ok = ParseCalendarICS([]byte("not a calendar"), time.UTC); ok {
		t.Error("plain text must not parse as iCalendar")
	}
}
