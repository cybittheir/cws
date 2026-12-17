package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Corporate calendar resources that can be booked for a half-hour slot.
const (
	BookingResourceCar         = "car"
	BookingResourceMeetingRoom = "meeting_room"
)

// BookingTimeStepMinutes is the calendar booking time scale.
const BookingTimeStepMinutes = 30

// BookingDefaultDurationMinutes is the default length of a new booking.
const BookingDefaultDurationMinutes = 60

// CalendarBooking is one reservation of a corporate car or a meeting room.
// BookerName, BookerEmail and BookerPhone are resolved from the user and
// employee records when the booking is read.
type CalendarBooking struct {
	ID            int
	CompanyID     int
	Resource      string
	Date          string
	StartTime     string
	EndTime       string
	UserID        int
	BookerName    string
	BookerEmail   string
	BookerPhone   string
	WithCompanion bool
	Route         string
	CreatedAt     string
	UpdatedAt     string
}

// ResourceLabel returns the Russian name of the booked resource.
func (b CalendarBooking) ResourceLabel() string {
	return BookingResourceLabel(b.Resource)
}

// TimeRangeLabel returns the booking time range for display.
func (b CalendarBooking) TimeRangeLabel() string {
	return b.StartTime + "–" + b.EndTime
}

// CalendarBookingInput is the editable part of a CalendarBooking.
type CalendarBookingInput struct {
	Resource      string
	Date          string
	StartTime     string
	EndTime       string
	WithCompanion bool
	Route         string
}

// BookingResourceLabel returns the Russian label of a bookable resource.
func BookingResourceLabel(resource string) string {
	switch resource {
	case BookingResourceCar:
		return "Корпоративное авто"
	case BookingResourceMeetingRoom:
		return "Переговорная комната"
	default:
		return resource
	}
}

// BookingResourceOptions returns the bookable resources in display order.
func BookingResourceOptions() []CalendarOption {
	return []CalendarOption{
		{Value: BookingResourceCar, Label: BookingResourceLabel(BookingResourceCar)},
		{Value: BookingResourceMeetingRoom, Label: BookingResourceLabel(BookingResourceMeetingRoom)},
	}
}

// ValidBookingResource reports whether a resource code is known.
func ValidBookingResource(resource string) bool {
	return resource == BookingResourceCar || resource == BookingResourceMeetingRoom
}

// ParseBookingMinutes parses an HH:MM booking time and returns minutes from
// midnight. Only the 30-minute scale is accepted; 24:00 marks the end of day.
func ParseBookingMinutes(raw string) (int, bool) {
	if len(raw) != 5 || raw[2] != ':' {
		return 0, false
	}

	hour, ok := parseTwoDigits(raw[0:2])
	if !ok || hour > 24 {
		return 0, false
	}
	minute, ok := parseTwoDigits(raw[3:5])
	if !ok || minute > 59 {
		return 0, false
	}
	if hour == 24 && minute != 0 {
		return 0, false
	}

	total := hour*60 + minute
	if total%BookingTimeStepMinutes != 0 {
		return 0, false
	}

	return total, true
}

func parseTwoDigits(raw string) (int, bool) {
	if len(raw) != 2 || raw[0] < '0' || raw[0] > '9' || raw[1] < '0' || raw[1] > '9' {
		return 0, false
	}

	return int(raw[0]-'0')*10 + int(raw[1]-'0'), true
}

// FormatBookingMinutes formats minutes from midnight as HH:MM.
func FormatBookingMinutes(minutes int) string {
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// BookingStartTimeOptions returns selectable start times from 00:00 to 23:30.
func BookingStartTimeOptions() []CalendarOption {
	return bookingTimeOptions(0, 24*60-BookingTimeStepMinutes)
}

// BookingEndTimeOptions returns selectable end times from 00:30 to 24:00.
func BookingEndTimeOptions() []CalendarOption {
	return bookingTimeOptions(BookingTimeStepMinutes, 24*60)
}

func bookingTimeOptions(from, to int) []CalendarOption {
	options := make([]CalendarOption, 0, (to-from)/BookingTimeStepMinutes+1)
	for minutes := from; minutes <= to; minutes += BookingTimeStepMinutes {
		value := FormatBookingMinutes(minutes)
		options = append(options, CalendarOption{Value: value, Label: value})
	}

	return options
}

// DefaultBookingEnd returns the time one hour after start, capped at 24:00.
func DefaultBookingEnd(start string) string {
	minutes, ok := ParseBookingMinutes(start)
	if !ok || minutes >= 24*60 {
		return FormatBookingMinutes(9*60 + BookingDefaultDurationMinutes)
	}

	minutes += BookingDefaultDurationMinutes
	if minutes > 24*60 {
		minutes = 24 * 60
	}

	return FormatBookingMinutes(minutes)
}

// ValidBookingRoute requires at least one word of three or more letters. The
// full route must not exceed 200 characters.
func ValidBookingRoute(route string) bool {
	if utf8.RuneCountInString(route) > 200 {
		return false
	}

	letters := 0
	for _, r := range route {
		if unicode.IsLetter(r) {
			letters++
			if letters >= 3 {
				return true
			}
			continue
		}
		letters = 0
	}

	return false
}

// ValidateCalendarBookingInput checks a booking. Times must be on the
// 30-minute scale, the end must be later than the start, and the route must
// contain at least one word of three or more letters.
func ValidateCalendarBookingInput(input CalendarBookingInput) error {
	if !ValidBookingResource(input.Resource) {
		return fmt.Errorf("invalid booking resource")
	}

	if _, err := ParseCalendarDate(input.Date); err != nil {
		return fmt.Errorf("invalid booking date")
	}

	start, ok := ParseBookingMinutes(input.StartTime)
	if !ok || start >= 24*60 {
		return fmt.Errorf("invalid booking start time")
	}

	end, ok := ParseBookingMinutes(input.EndTime)
	if !ok {
		return fmt.Errorf("invalid booking end time")
	}

	if end <= start {
		return fmt.Errorf("end time is before start time")
	}

	if strings.TrimSpace(input.Route) == "" {
		return fmt.Errorf("route is required")
	}
	if !ValidBookingRoute(input.Route) {
		return fmt.Errorf("invalid booking route")
	}

	return nil
}
