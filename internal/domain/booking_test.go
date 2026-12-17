package domain

import "testing"

func TestParseBookingMinutesUsesHalfHourScale(t *testing.T) {
	valid := map[string]int{
		"00:00": 0,
		"09:30": 570,
		"23:30": 1410,
		"24:00": 1440,
	}
	for raw, want := range valid {
		got, ok := ParseBookingMinutes(raw)
		if !ok || got != want {
			t.Errorf("ParseBookingMinutes(%q) = %d, %v; want %d, true", raw, got, ok, want)
		}
	}

	for _, raw := range []string{"", "9:00", "09:15", "24:30", "25:00", "09:60", "ab:cd"} {
		if _, ok := ParseBookingMinutes(raw); ok {
			t.Errorf("ParseBookingMinutes(%q) accepted an invalid time", raw)
		}
	}
}

func TestDefaultBookingEndIsOneHour(t *testing.T) {
	cases := map[string]string{
		"09:00": "10:00",
		"09:30": "10:30",
		"23:30": "24:00",
	}
	for start, want := range cases {
		if got := DefaultBookingEnd(start); got != want {
			t.Errorf("DefaultBookingEnd(%q) = %q, want %q", start, got, want)
		}
	}
}

func TestValidBookingRouteNeedsWordOfThreeLetters(t *testing.T) {
	cases := map[string]bool{
		"Аэропорт":      true,
		"дом":           true,
		"офис 2":        true,
		"ул. Мира":      true,
		"аб":            false,
		"ab cd":         false,
		"123":           false,
		"a-bc":          false,
		"":              false,
		"   ":           false,
		"ab-12":         false,
		"Центр города":  true,
		"ЖК":            false,
		"ЖК «Маяк»":     true,
		"  склад № 12 ": true,
	}
	for route, want := range cases {
		if got := ValidBookingRoute(route); got != want {
			t.Errorf("ValidBookingRoute(%q) = %v, want %v", route, got, want)
		}
	}
}

func TestValidateCalendarBookingInput(t *testing.T) {
	valid := CalendarBookingInput{
		Resource:      BookingResourceCar,
		Date:          "2026-12-20",
		StartTime:     "09:00",
		EndTime:       "10:00",
		WithCompanion: true,
		Route:         "Аэропорт",
	}
	if err := ValidateCalendarBookingInput(valid); err != nil {
		t.Fatalf("valid booking rejected: %v", err)
	}

	meetingRoom := valid
	meetingRoom.Resource = BookingResourceMeetingRoom
	if err := ValidateCalendarBookingInput(meetingRoom); err != nil {
		t.Fatalf("valid meeting room booking rejected: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(*CalendarBookingInput)
	}{
		{"unknown resource", func(in *CalendarBookingInput) { in.Resource = "helicopter" }},
		{"invalid date", func(in *CalendarBookingInput) { in.Date = "20.12.2026" }},
		{"off grid start", func(in *CalendarBookingInput) { in.StartTime = "09:15" }},
		{"off grid end", func(in *CalendarBookingInput) { in.EndTime = "10:45" }},
		{"end before start", func(in *CalendarBookingInput) { in.EndTime = "08:30" }},
		{"end equals start", func(in *CalendarBookingInput) { in.EndTime = "09:00" }},
		{"end after midnight", func(in *CalendarBookingInput) { in.EndTime = "24:30" }},
		{"empty route", func(in *CalendarBookingInput) { in.Route = "" }},
		{"short route word", func(in *CalendarBookingInput) { in.Route = "аб" }},
	}
	for _, tc := range cases {
		input := valid
		tc.mutate(&input)
		if err := ValidateCalendarBookingInput(input); err == nil {
			t.Errorf("%s: invalid booking accepted", tc.name)
		}
	}
}

func TestBookingTimeOptionsCoverDay(t *testing.T) {
	starts := BookingStartTimeOptions()
	ends := BookingEndTimeOptions()

	if len(starts) != 48 || starts[0].Value != "00:00" || starts[47].Value != "23:30" {
		t.Fatalf("start options = %d first=%v last=%v", len(starts), starts[0], starts[len(starts)-1])
	}
	if len(ends) != 48 || ends[0].Value != "00:30" || ends[47].Value != "24:00" {
		t.Fatalf("end options = %d first=%v last=%v", len(ends), ends[0], ends[len(ends)-1])
	}
}
