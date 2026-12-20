package domain

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Corporate calendar resources that can be booked.
const (
	BookingResourceCar         = "car"
	BookingResourceMeetingRoom = "meeting_room"
)

// Booking scale defaults: the working day from 08:00 to 20:00, a 30-minute
// step and a one-hour default booking length. Companies can change every part
// of the scale separately for the car and the meeting room.
const (
	BookingTimeStepMinutes        = 30
	BookingDefaultDurationMinutes = 60
	BookingDayStartMinutes        = 8 * 60
	BookingDayEndMinutes          = 20 * 60
	BookingMinStepMinutes         = 5
	BookingMaxStepMinutes         = 120
	BookingMaxGoalLength          = 200
)

// BookingScale describes the visible time scale of one bookable resource.
type BookingScale struct {
	StartMinutes           int
	EndMinutes             int
	StepMinutes            int
	DefaultDurationMinutes int
}

// DefaultBookingScale returns the default 08:00–20:00 scale with a 30-minute
// step and a one-hour default duration.
func DefaultBookingScale() BookingScale {
	return BookingScale{
		StartMinutes:           BookingDayStartMinutes,
		EndMinutes:             BookingDayEndMinutes,
		StepMinutes:            BookingTimeStepMinutes,
		DefaultDurationMinutes: BookingDefaultDurationMinutes,
	}
}

// Valid reports whether every part of the scale is consistent.
func (s BookingScale) Valid() bool {
	if s.StartMinutes < 0 || s.StartMinutes >= 24*60 {
		return false
	}
	if s.EndMinutes > 24*60 || s.EndMinutes <= s.StartMinutes {
		return false
	}
	if s.StepMinutes < BookingMinStepMinutes || s.StepMinutes > BookingMaxStepMinutes {
		return false
	}
	if (s.EndMinutes-s.StartMinutes)%s.StepMinutes != 0 {
		return false
	}
	if s.DefaultDurationMinutes <= 0 ||
		s.DefaultDurationMinutes > s.EndMinutes-s.StartMinutes {
		return false
	}
	if s.DefaultDurationMinutes%s.StepMinutes != 0 {
		return false
	}

	return true
}

// Normalize replaces invalid or missing parts with defaults so rendering never
// fails on old or hand-edited settings.
func (s BookingScale) Normalize() BookingScale {
	defaults := DefaultBookingScale()

	if s.StartMinutes < 0 || s.StartMinutes >= 24*60 {
		s.StartMinutes = defaults.StartMinutes
	}
	if s.EndMinutes > 24*60 || s.EndMinutes <= s.StartMinutes {
		s.EndMinutes = defaults.EndMinutes
		if s.EndMinutes <= s.StartMinutes {
			s.EndMinutes = 24 * 60
		}
	}
	if s.StepMinutes < BookingMinStepMinutes || s.StepMinutes > BookingMaxStepMinutes {
		s.StepMinutes = defaults.StepMinutes
	}
	if (s.EndMinutes-s.StartMinutes)%s.StepMinutes != 0 {
		// Keep the option generator finite even if the step does not divide the
		// range exactly: fall back to the default step.
		if (s.EndMinutes-s.StartMinutes)%defaults.StepMinutes == 0 {
			s.StepMinutes = defaults.StepMinutes
		}
	}
	if s.DefaultDurationMinutes <= 0 ||
		s.DefaultDurationMinutes > s.EndMinutes-s.StartMinutes {
		s.DefaultDurationMinutes = defaults.DefaultDurationMinutes
	}
	if s.DefaultDurationMinutes > s.EndMinutes-s.StartMinutes {
		s.DefaultDurationMinutes = (s.EndMinutes - s.StartMinutes) / s.StepMinutes * s.StepMinutes
		if s.DefaultDurationMinutes <= 0 {
			s.DefaultDurationMinutes = s.StepMinutes
		}
	}
	if s.DefaultDurationMinutes%s.StepMinutes != 0 {
		s.DefaultDurationMinutes = defaults.DefaultDurationMinutes
		if s.DefaultDurationMinutes > s.EndMinutes-s.StartMinutes {
			s.DefaultDurationMinutes = (s.EndMinutes - s.StartMinutes) / s.StepMinutes * s.StepMinutes
		}
	}

	return s
}

// Contains reports whether minutes is on the scale grid within its bounds.
func (s BookingScale) Contains(minutes int) bool {
	if minutes < s.StartMinutes || minutes > s.EndMinutes {
		return false
	}

	return (minutes-s.StartMinutes)%s.StepMinutes == 0
}

// ValidStart reports whether minutes can start a booking on this scale.
func (s BookingScale) ValidStart(minutes int) bool {
	return s.Contains(minutes) && minutes < s.EndMinutes
}

// ValidEnd reports whether minutes can end a booking on this scale.
func (s BookingScale) ValidEnd(minutes int) bool {
	return s.Contains(minutes) && minutes > s.StartMinutes
}

// StartOptions returns selectable start times of the scale.
func (s BookingScale) StartOptions() []CalendarOption {
	s = s.Normalize()

	return bookingTimeOptions(s.StartMinutes, s.EndMinutes-s.StepMinutes, s.StepMinutes)
}

// EndOptions returns selectable end times of the scale.
func (s BookingScale) EndOptions() []CalendarOption {
	s = s.Normalize()

	return bookingTimeOptions(s.StartMinutes+s.StepMinutes, s.EndMinutes, s.StepMinutes)
}

// TimeLabels returns the grid labels of the scale from its start to the last
// slot before its end.
func (s BookingScale) TimeLabels() []string {
	s = s.Normalize()

	labels := make([]string, 0, (s.EndMinutes-s.StartMinutes)/s.StepMinutes)
	for minutes := s.StartMinutes; minutes < s.EndMinutes; minutes += s.StepMinutes {
		labels = append(labels, FormatBookingMinutes(minutes))
	}

	return labels
}

// DefaultEnd returns the configured default booking length after start. The
// result never leaves the configured scale.
func (s BookingScale) DefaultEnd(start string) string {
	s = s.Normalize()

	startMinutes, ok := ParseBookingMinutes(start)
	if !ok || !s.ValidStart(startMinutes) {
		startMinutes = s.StartMinutes
	}

	end := startMinutes + s.DefaultDurationMinutes
	if end > s.EndMinutes {
		end = s.EndMinutes
	}

	return FormatBookingMinutes(end)
}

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
	Goal          string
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
	Goal          string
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

// BookingResourceSlug returns the URL part of a bookable resource.
func BookingResourceSlug(resource string) string {
	switch resource {
	case BookingResourceCar:
		return "car"
	case BookingResourceMeetingRoom:
		return "meeting-room"
	default:
		return ""
	}
}

// ParseBookingResourceSlug maps a URL slug back to a resource code.
func ParseBookingResourceSlug(slug string) (string, bool) {
	switch strings.TrimSpace(slug) {
	case "car":
		return BookingResourceCar, true
	case "meeting-room", "meeting_room":
		return BookingResourceMeetingRoom, true
	default:
		return "", false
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
// midnight. 24:00 marks the end of day. Alignment to the company scale is
// checked separately by BookingScale.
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

	return hour*60 + minute, true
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

func bookingTimeOptions(from, to, step int) []CalendarOption {
	if step <= 0 || to < from {
		return nil
	}

	options := make([]CalendarOption, 0, (to-from)/step+1)
	for minutes := from; minutes <= to; minutes += step {
		value := FormatBookingMinutes(minutes)
		options = append(options, CalendarOption{Value: value, Label: value})
	}

	return options
}

// ValidBookingGoal reports whether a booking goal (the car route or the
// meeting-room purpose) contains at least one word of three or more letters.
// The full value must not exceed BookingMaxGoalLength characters.
func ValidBookingGoal(goal string) bool {
	goal = strings.TrimSpace(goal)
	if goal == "" || utf8.RuneCountInString(goal) > BookingMaxGoalLength {
		return false
	}

	letters := 0
	for _, r := range goal {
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

// ValidateCalendarBookingInput checks a booking against the default scale.
func ValidateCalendarBookingInput(input CalendarBookingInput) error {
	return ValidateCalendarBookingInputForScale(input, DefaultBookingScale())
}

// ValidateCalendarBookingInputForScale checks a booking. The end must be later
// than the start, both times must be on the company scale of the resource, and
// a meeting room booking cannot have companions. The goal is required and must
// contain at least one word of three or more letters.
func ValidateCalendarBookingInputForScale(
	input CalendarBookingInput,
	scale BookingScale,
) error {
	if !ValidBookingResource(input.Resource) {
		return fmt.Errorf("invalid booking resource")
	}

	if input.Resource == BookingResourceMeetingRoom && input.WithCompanion {
		return fmt.Errorf("companions are not allowed for meeting room")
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

	scale = scale.Normalize()
	if !scale.ValidStart(start) || !scale.ValidEnd(end) {
		return fmt.Errorf("booking time is outside the time scale")
	}

	goal := strings.TrimSpace(input.Goal)
	if utf8.RuneCountInString(goal) > BookingMaxGoalLength {
		return fmt.Errorf("booking goal is too long")
	}
	if goal == "" {
		return fmt.Errorf("booking goal is required")
	}
	if !ValidBookingGoal(goal) {
		return fmt.Errorf("booking goal must contain a word of at least 3 letters")
	}

	return nil
}
