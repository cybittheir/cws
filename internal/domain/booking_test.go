package domain

import (
	"strings"
	"testing"
)

func TestParseBookingMinutes(t *testing.T) {
	valid := map[string]int{
		"00:00": 0,
		"09:30": 570,
		"09:15": 555,
		"23:30": 1410,
		"24:00": 1440,
	}
	for raw, want := range valid {
		got, ok := ParseBookingMinutes(raw)
		if !ok || got != want {
			t.Errorf("ParseBookingMinutes(%q) = %d, %v; want %d, true", raw, got, ok, want)
		}
	}

	for _, raw := range []string{"", "9:00", "24:30", "25:00", "09:60", "ab:cd"} {
		if _, ok := ParseBookingMinutes(raw); ok {
			t.Errorf("ParseBookingMinutes(%q) accepted an invalid time", raw)
		}
	}
}

func TestDefaultBookingScale(t *testing.T) {
	scale := DefaultBookingScale()
	if scale.StartMinutes != 480 || scale.EndMinutes != 1200 ||
		scale.StepMinutes != 30 || scale.DefaultDurationMinutes != 60 {
		t.Fatalf("default scale = %+v", scale)
	}

	labels := scale.TimeLabels()
	if len(labels) != 24 || labels[0] != "08:00" || labels[len(labels)-1] != "19:30" {
		t.Fatalf("labels = %v", labels)
	}

	cases := map[string]string{
		"08:00": "09:00",
		"09:30": "10:30",
		"19:00": "20:00",
		"19:30": "20:00",
	}
	for start, want := range cases {
		if got := scale.DefaultEnd(start); got != want {
			t.Errorf("DefaultEnd(%q) = %q, want %q", start, got, want)
		}
	}
}

func TestBookingScaleValidationRange(t *testing.T) {
	scale := DefaultBookingScale()

	for _, raw := range []string{"07:30", "20:30", "09:15"} {
		minutes, _ := ParseBookingMinutes(raw)
		if scale.Contains(minutes) {
			t.Errorf("default scale accepted %q", raw)
		}
	}

	custom := BookingScale{
		StartMinutes:           9 * 60,
		EndMinutes:             12 * 60,
		StepMinutes:            15,
		DefaultDurationMinutes: 45,
	}
	if !custom.Valid() {
		t.Fatalf("custom scale %+v must be valid", custom)
	}
	if got := custom.DefaultEnd("11:30"); got != "12:00" {
		t.Errorf("custom DefaultEnd(11:30) = %q, want 12:00", got)
	}
	if custom.ValidStart(9*60 + 10) {
		t.Error("start outside the step grid must be rejected")
	}

	if (BookingScale{
		StartMinutes:           10 * 60,
		EndMinutes:             9 * 60,
		StepMinutes:            30,
		DefaultDurationMinutes: 60,
	}).Valid() {
		t.Error("end before start must be invalid")
	}
}

func TestValidateCalendarBookingInput(t *testing.T) {
	valid := CalendarBookingInput{
		Resource:      BookingResourceCar,
		Date:          "2026-12-20",
		StartTime:     "09:00",
		EndTime:       "10:00",
		WithCompanion: true,
		Goal:          "Аэропорт",
	}
	if err := ValidateCalendarBookingInput(valid); err != nil {
		t.Fatalf("valid booking rejected: %v", err)
	}

	withoutGoal := valid
	withoutGoal.Goal = ""
	if err := ValidateCalendarBookingInput(withoutGoal); err == nil {
		t.Fatal("empty goal must be rejected")
	}

	for _, goal := range []string{"", "   ", "Аэ", "ab", "12 34", "Оф ис"} {
		input := valid
		input.Goal = goal
		if err := ValidateCalendarBookingInput(input); err == nil {
			t.Errorf("goal %q without a word of 3+ letters accepted", goal)
		}
	}
	for _, goal := range []string{"Офис", "Встреча с клиентом", "  Аэропорт  ", "A12BCDE"} {
		input := valid
		input.Goal = goal
		if err := ValidateCalendarBookingInput(input); err != nil {
			t.Errorf("valid goal %q rejected: %v", goal, err)
		}
	}

	meeting := CalendarBookingInput{
		Resource:  BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "09:00",
		EndTime:   "10:00",
		Goal:      "Встреча с клиентом",
	}
	if err := ValidateCalendarBookingInput(meeting); err != nil {
		t.Fatalf("meeting room without companion rejected: %v", err)
	}

	meeting.WithCompanion = true
	if err := ValidateCalendarBookingInput(meeting); err == nil {
		t.Error("meeting room with a companion must be rejected")
	}

	invalid := map[string]func(*CalendarBookingInput){
		"bad resource":     func(in *CalendarBookingInput) { in.Resource = "helicopter" },
		"bad date":         func(in *CalendarBookingInput) { in.Date = "20.12.2026" },
		"bad start":        func(in *CalendarBookingInput) { in.StartTime = "25:00" },
		"bad end":          func(in *CalendarBookingInput) { in.EndTime = "9:00" },
		"end before start": func(in *CalendarBookingInput) { in.StartTime = "10:00"; in.EndTime = "09:00" },
		"outside scale":    func(in *CalendarBookingInput) { in.StartTime = "07:30"; in.EndTime = "09:00" },
		"off scale step":   func(in *CalendarBookingInput) { in.StartTime = "09:15"; in.EndTime = "10:00" },
		"goal longer than": func(in *CalendarBookingInput) { in.Goal = strings.Repeat("а", BookingMaxGoalLength+1) },
		"empty goal":       func(in *CalendarBookingInput) { in.Goal = "" },
		"short goal words": func(in *CalendarBookingInput) { in.Goal = "на 5" },
	}
	for name, mutate := range invalid {
		input := valid
		mutate(&input)
		if err := ValidateCalendarBookingInput(input); err == nil {
			t.Errorf("%s: invalid booking accepted", name)
		}
	}
}

func TestBookingResourceSlugs(t *testing.T) {
	if slug := BookingResourceSlug(BookingResourceMeetingRoom); slug != "meeting-room" {
		t.Errorf("slug = %q", slug)
	}
	if resource, ok := ParseBookingResourceSlug("meeting-room"); !ok || resource != BookingResourceMeetingRoom {
		t.Errorf("parse meeting-room = %q, %v", resource, ok)
	}
	if resource, ok := ParseBookingResourceSlug("car"); !ok || resource != BookingResourceCar {
		t.Errorf("parse car = %q, %v", resource, ok)
	}
	if _, ok := ParseBookingResourceSlug("helicopter"); ok {
		t.Error("unknown slug accepted")
	}
}
