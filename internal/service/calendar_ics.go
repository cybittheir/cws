package service

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
)

// BuildCalendarICS renders calendar events as an iCalendar (RFC 5545) file
// compatible with Google Calendar and Yandex Calendar. Personal events owned
// by other users with HideDetails are exported as anonymous busy blocks.
func BuildCalendarICS(
	events []domain.CalendarEvent,
	viewerUserID int,
	calendarName string,
	now time.Time,
) string {
	var b strings.Builder

	writeLine := func(line string) {
		b.WriteString(foldICSLine(line))
		b.WriteString("\r\n")
	}

	if strings.TrimSpace(calendarName) == "" {
		calendarName = "Корпоративный календарь"
	}

	writeLine("BEGIN:VCALENDAR")
	writeLine("VERSION:2.0")
	writeLine("PRODID:-//Corporate Workspace//Calendar//RU")
	writeLine("CALSCALE:GREGORIAN")
	writeLine("METHOD:PUBLISH")
	writeLine("X-WR-CALNAME:" + escapeICSText(calendarName))

	stamp := now.UTC().Format("20060102T150405Z")

	for _, event := range events {
		hidden := event.Kind == domain.CalendarEventPersonal &&
			event.UserID != viewerUserID && event.HideDetails

		title := event.Title
		description := event.Description
		if hidden {
			title = "Занято"
			description = ""
		}

		allDay := calendarEventIsAllDay(event)
		dtstart := ""
		dtend := ""

		if allDay {
			start, err := domain.ParseCalendarDate(event.DateStart)
			if err != nil {
				continue
			}

			end, err := domain.ParseCalendarDate(event.DateEnd)
			if err != nil || end.Before(start) {
				end = start
			}

			dtstart = "DTSTART;VALUE=DATE:" + start.Format("20060102")
			dtend = "DTEND;VALUE=DATE:" + end.AddDate(0, 0, 1).Format("20060102")
		} else {
			start, okStart := icsCompactDateTime(event.DateStart, event.StartTime)
			end, okEnd := icsCompactDateTime(event.DateStart, event.EndTime)
			if !okStart || !okEnd {
				continue
			}

			dtstart = "DTSTART:" + start
			dtend = "DTEND:" + end
		}

		writeLine("BEGIN:VEVENT")
		writeLine("UID:calendar-event-" + strconv.Itoa(event.ID) + "@corporate-workspace.local")
		writeLine("DTSTAMP:" + stamp)
		writeLine(dtstart)
		writeLine(dtend)

		writeLine("SUMMARY:" + escapeICSText(title))
		if strings.TrimSpace(description) != "" {
			writeLine("DESCRIPTION:" + escapeICSText(description))
		}

		if rule := icsRecurrenceRule(event); rule != "" {
			writeLine("RRULE:" + rule)
		}

		if hidden {
			writeLine("TRANSP:OPAQUE")
		}

		writeLine("END:VEVENT")
	}

	writeLine("END:VCALENDAR")

	return b.String()
}

func icsCompactDateTime(dateKey, timeValue string) (string, bool) {
	date, err := domain.ParseCalendarDate(strings.TrimSpace(dateKey))
	if err != nil {
		return "", false
	}

	minutes, ok := domain.ParseBookingMinutes(strings.TrimSpace(timeValue))
	if !ok || minutes >= 24*60 {
		return "", false
	}

	return date.Format("20060102") + "T" +
		fmt.Sprintf("%02d%02d00", minutes/60, minutes%60), true
}

func icsRecurrenceRule(event domain.CalendarEvent) string {
	if !event.Recurs() {
		return ""
	}

	switch event.Recurrence {
	case domain.CalendarRecurrenceYearlyDate:
		return "FREQ=YEARLY"
	case domain.CalendarRecurrenceNthWeekday:
		weekday := icsWeekdayCode(event.RecurrenceWeekday)
		if weekday == "" || event.RecurrenceMonth < 1 || event.RecurrenceMonth > 12 {
			return ""
		}

		return fmt.Sprintf(
			"FREQ=YEARLY;BYMONTH=%d;BYDAY=%d%s",
			event.RecurrenceMonth, event.RecurrenceNth, weekday,
		)
	case domain.CalendarRecurrenceLastWeekday:
		weekday := icsWeekdayCode(event.RecurrenceWeekday)
		if weekday == "" || event.RecurrenceMonth < 1 || event.RecurrenceMonth > 12 {
			return ""
		}

		return fmt.Sprintf(
			"FREQ=YEARLY;BYMONTH=%d;BYDAY=-1%s",
			event.RecurrenceMonth, weekday,
		)
	default:
		return ""
	}
}

func icsWeekdayCode(weekday int) string {
	codes := [...]string{"SU", "MO", "TU", "WE", "TH", "FR", "SA"}
	if weekday < 0 || weekday >= len(codes) {
		return ""
	}

	return codes[weekday]
}

func escapeICSText(value string) string {
	value = strings.ReplaceAll(value, "\\", "\\\\")
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	value = strings.ReplaceAll(value, "\n", "\\n")
	value = strings.ReplaceAll(value, ";", "\\;")
	value = strings.ReplaceAll(value, ",", "\\,")

	return value
}

func unescapeICSText(value string) string {
	var b strings.Builder

	for i := 0; i < len(value); i++ {
		if value[i] != '\\' || i+1 >= len(value) {
			b.WriteByte(value[i])
			continue
		}

		i++
		switch value[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		case '\\':
			b.WriteByte('\\')
		case ';':
			b.WriteByte(';')
		case ',':
			b.WriteByte(',')
		default:
			b.WriteByte(value[i])
		}
	}

	return b.String()
}

// foldICSLine folds a content line at 75 octets without splitting UTF-8 runes.
func foldICSLine(line string) string {
	if len(line) <= 75 {
		return line
	}

	var b strings.Builder
	remaining := line
	first := true

	for len(remaining) > 0 {
		limit := 75
		if !first {
			limit = 74
		}

		cut := len(remaining)
		if cut > limit {
			cut = limit
			for cut > 0 && !utf8.RuneStart(remaining[cut]) {
				cut--
			}
			if cut == 0 {
				_, size := utf8.DecodeRuneInString(remaining)
				cut = size
			}
		}

		if !first {
			b.WriteString("\r\n ")
		}
		b.WriteString(remaining[:cut])
		remaining = remaining[cut:]
		first = false
	}

	return b.String()
}

// CalendarImportResult contains parsed events and counts of skipped blocks.
type CalendarImportResult struct {
	Events   []domain.CalendarEventInput
	Skipped  int
	Warnings []string
}

type icsProperty struct {
	name   string
	params string
	value  string
}

// ParseCalendarICS parses VEVENT blocks from Google/Yandex compatible iCalendar
// data. Timed events are interpreted in the company location unless they carry
// an explicit UTC suffix.
func ParseCalendarICS(
	data []byte,
	location *time.Location,
) (CalendarImportResult, bool) {
	if location == nil {
		location = time.UTC
	}

	lines := unfoldICSLines(data)
	foundCalendar := false

	for _, line := range lines {
		upper := strings.ToUpper(strings.TrimSpace(line))
		if upper == "BEGIN:VCALENDAR" {
			foundCalendar = true
			break
		}
	}
	if !foundCalendar {
		return CalendarImportResult{}, false
	}

	var (
		result     CalendarImportResult
		inEvent    bool
		properties []icsProperty
	)

	flush := func() {
		if !inEvent {
			return
		}

		event, ok, warning := parseICSVEvent(properties, location)
		if ok {
			result.Events = append(result.Events, event)
		} else {
			result.Skipped++
			if warning != "" {
				result.Warnings = append(result.Warnings, warning)
			}
		}

		properties = nil
		inEvent = false
	}

	for _, line := range lines {
		prop, ok := splitICSProperty(line)
		if !ok {
			continue
		}

		switch prop.name {
		case "BEGIN":
			if strings.EqualFold(strings.TrimSpace(prop.value), "VEVENT") {
				inEvent = true
				properties = nil
			}
		case "END":
			if strings.EqualFold(strings.TrimSpace(prop.value), "VEVENT") {
				flush()
			}
		default:
			if inEvent {
				properties = append(properties, prop)
			}
		}
	}

	return result, true
}

func unfoldICSLines(data []byte) []string {
	text := strings.TrimPrefix(string(data), "\uFEFF")
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")

	raw := strings.Split(text, "\n")
	lines := make([]string, 0, len(raw))

	for _, line := range raw {
		if line == "" {
			continue
		}
		if (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += line[1:]
			continue
		}

		lines = append(lines, line)
	}

	return lines
}

func splitICSProperty(line string) (icsProperty, bool) {
	inQuotes := false
	colon := -1

	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '"':
			inQuotes = !inQuotes
		case ':':
			if !inQuotes {
				colon = i
			}
		}
		if colon >= 0 {
			break
		}
	}
	if colon <= 0 {
		return icsProperty{}, false
	}

	left := line[:colon]
	value := line[colon+1:]

	name := left
	params := ""
	if semi := strings.IndexByte(left, ';'); semi >= 0 {
		name = left[:semi]
		params = left[semi+1:]
	}
	if dot := strings.LastIndexByte(name, '.'); dot >= 0 {
		name = name[dot+1:]
	}

	return icsProperty{
		name:   strings.ToUpper(strings.TrimSpace(name)),
		params: params,
		value:  value,
	}, true
}

func parseICSVEvent(
	properties []icsProperty,
	location *time.Location,
) (domain.CalendarEventInput, bool, string) {
	first := func(name string) icsProperty {
		for _, prop := range properties {
			if prop.name == name {
				return prop
			}
		}

		return icsProperty{}
	}

	dtstart := first("DTSTART")
	if strings.TrimSpace(dtstart.value) == "" {
		return domain.CalendarEventInput{}, false, "событие без даты начала"
	}

	input := domain.CalendarEventInput{
		Title:       icsTextValue(first("SUMMARY").value, 200),
		Description: icsTextValue(first("DESCRIPTION").value, 2000),
		Kind:        domain.CalendarEventPersonal,
		Recurrence:  domain.CalendarRecurrenceNone,
	}
	if input.Title == "" {
		input.Title = "Событие из ICS"
	}

	startValue := strings.TrimSpace(dtstart.value)
	allDay := strings.Contains(strings.ToUpper(dtstart.params), "VALUE=DATE") ||
		len(startValue) == 8

	dtend := first("DTEND")

	if allDay {
		start, err := time.Parse("20060102", startValue[:minInt(len(startValue), 8)])
		if err != nil {
			return domain.CalendarEventInput{}, false, "некорректная дата начала события"
		}

		end := start
		if endValue := strings.TrimSpace(dtend.value); endValue != "" {
			parsedEnd, err := time.Parse("20060102", endValue[:minInt(len(endValue), 8)])
			if err == nil {
				// RFC 5545 DTEND for all-day events is exclusive.
				end = parsedEnd.AddDate(0, 0, -1)
				if end.Before(start) {
					end = start
				}
			}
		}

		input.AllDay = true
		input.DateStart = domain.CalendarDateKey(start)
		input.DateEnd = domain.CalendarDateKey(end)
	} else {
		startAt, ok := parseICSTime(startValue, location)
		if !ok {
			return domain.CalendarEventInput{}, false, "некорректная дата или время начала события"
		}

		endAt := startAt.Add(time.Hour)
		hasEnd := false
		if endValue := strings.TrimSpace(dtend.value); endValue != "" {
			if parsedEnd, ok := parseICSTime(endValue, location); ok {
				endAt = parsedEnd
				hasEnd = true
			}
		}

		startDay := time.Date(startAt.Year(), startAt.Month(), startAt.Day(), 0, 0, 0, 0, location)
		endDay := time.Date(endAt.Year(), endAt.Month(), endAt.Day(), 0, 0, 0, 0, location)

		startMinutes := startAt.Hour()*60 + startAt.Minute()
		endMinutes := endAt.Hour()*60 + endAt.Minute()

		if !hasEnd {
			endDay = startDay
		}

		if endDay.After(startDay) {
			if !endDay.After(startDay.AddDate(0, 0, 1)) && endMinutes == 0 {
				// Events ending at midnight are kept within the starting day.
				endMinutes = 24 * 60
			} else {
				return domain.CalendarEventInput{}, false, "событие со временем должно быть в пределах одного дня"
			}
		}

		if endMinutes <= startMinutes {
			endMinutes = startMinutes + 60
			if endMinutes > 24*60 {
				endMinutes = 24 * 60
			}
			if endMinutes <= startMinutes {
				return domain.CalendarEventInput{}, false, "некорректное время окончания события"
			}
		}

		input.AllDay = false
		input.DateStart = domain.CalendarDateKey(startAt)
		input.DateEnd = input.DateStart
		input.StartTime = domain.FormatBookingMinutes(startMinutes)
		input.EndTime = domain.FormatBookingMinutes(endMinutes)
	}

	applyICSRecurrence(&input, first("RRULE").value)

	if err := domain.ValidateCalendarEventInput(input); err != nil {
		return domain.CalendarEventInput{}, false, "событие не прошло проверку: " + err.Error()
	}

	return input, true, ""
}

func icsTextValue(raw string, maxRunes int) string {
	value := strings.TrimSpace(unescapeICSText(raw))
	if maxRunes <= 0 {
		return value
	}

	runes := []rune(value)
	if len(runes) > maxRunes {
		value = string(runes[:maxRunes])
	}

	return strings.TrimSpace(value)
}

func parseICSTime(raw string, location *time.Location) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	utc := strings.HasSuffix(raw, "Z") || strings.HasSuffix(raw, "z")
	if utc {
		raw = raw[:len(raw)-1]
	}

	if len(raw) != len("20060102T150405") {
		return time.Time{}, false
	}

	parsed, err := time.ParseInLocation("20060102T150405", raw, time.UTC)
	if err != nil {
		return time.Time{}, false
	}

	if utc {
		return parsed.In(location), true
	}

	return time.Date(
		parsed.Year(), parsed.Month(), parsed.Day(),
		parsed.Hour(), parsed.Minute(), parsed.Second(), 0, location,
	), true
}

func applyICSRecurrence(input *domain.CalendarEventInput, raw string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return
	}
	if input.DateStart != input.DateEnd {
		return
	}

	parts := map[string]string{}
	for _, part := range strings.Split(raw, ";") {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		parts[strings.ToUpper(strings.TrimSpace(key))] = strings.TrimSpace(value)
	}

	if !strings.EqualFold(parts["FREQ"], "YEARLY") {
		return
	}

	if byDay := parts["BYDAY"]; byDay != "" {
		month, _ := strconv.Atoi(parts["BYMONTH"])
		if month < 1 || month > 12 {
			return
		}

		code := strings.ToUpper(byDay)
		if len(code) < 2 {
			return
		}
		weekday, ok := icsParseWeekday(code[len(code)-2:])
		if !ok {
			return
		}

		prefix := code[:len(code)-2]
		if prefix == "-1" {
			input.Recurrence = domain.CalendarRecurrenceLastWeekday
			input.RecurrenceMonth = month
			input.RecurrenceWeekday = int(weekday)
			return
		}

		nth, err := strconv.Atoi(prefix)
		if err != nil || nth < 1 || nth > 4 {
			return
		}

		input.Recurrence = domain.CalendarRecurrenceNthWeekday
		input.RecurrenceMonth = month
		input.RecurrenceWeekday = int(weekday)
		input.RecurrenceNth = nth
		return
	}

	if parts["BYMONTHDAY"] != "" || parts["BYMONTH"] != "" {
		input.Recurrence = domain.CalendarRecurrenceYearlyDate
		return
	}

	input.Recurrence = domain.CalendarRecurrenceYearlyDate
}

func icsParseWeekday(code string) (time.Weekday, bool) {
	switch strings.ToUpper(code) {
	case "SU":
		return time.Sunday, true
	case "MO":
		return time.Monday, true
	case "TU":
		return time.Tuesday, true
	case "WE":
		return time.Wednesday, true
	case "TH":
		return time.Thursday, true
	case "FR":
		return time.Friday, true
	case "SA":
		return time.Saturday, true
	default:
		return time.Sunday, false
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}

	return b
}
