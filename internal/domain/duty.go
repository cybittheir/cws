package domain

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// DutyMaxNoteLength is the maximum length of the optional note of a duty
// assignment.
const DutyMaxNoteLength = 200

// Duty shift modes and the fallback working day. A department without its own
// shift time works a regular working day; an empty end time with a start time
// means a round-the-clock (24 hour) shift every day of the assignment.
const (
	DutyShiftModeWorkingDay = "working_day"
	DutyShiftModeDaily      = "daily"
	DutyShiftModeTimed      = "timed"

	DutyWorkingDayStart = "09:00"
	DutyWorkingDayEnd   = "18:00"
)

var (
	ErrDutyShiftStartInvalid    = errors.New("invalid duty shift start time")
	ErrDutyShiftEndInvalid      = errors.New("invalid duty shift end time")
	ErrDutyShiftEndWithoutStart = errors.New("duty shift end time requires start time")
)

// DutyShift is the shift time template of a department's duties. Both times
// are optional:
//   - no start time: an ordinary working day (09:00–18:00);
//   - only a start time: a round-the-clock shift starting at that time;
//   - start and end time: a daily shift within that interval, including an
//     overnight interval when the end is earlier than the start.
type DutyShift struct {
	Start string
	End   string
}

// NormalizeDutyShiftTimes trims both values, drops an end time without a start
// time and treats equal start and end times as a 24 hour shift (empty end).
func NormalizeDutyShiftTimes(start, end string) (string, string) {
	start = normalizeDutyShiftClock(start)
	end = normalizeDutyShiftClock(end)

	if start == "" {
		return "", ""
	}
	if end == start {
		end = ""
	}

	return start, end
}

func normalizeDutyShiftClock(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) == 8 && raw[5:] == ":00" {
		raw = raw[:5]
	}

	return raw
}

// ParseDutyShift validates and normalizes the editable shift times.
func ParseDutyShift(start, end string) (DutyShift, error) {
	start = normalizeDutyShiftClock(start)
	end = normalizeDutyShiftClock(end)

	if start == "" && end == "" {
		return DutyShift{}, nil
	}
	if start == "" {
		return DutyShift{}, ErrDutyShiftEndWithoutStart
	}

	startMinutes, ok := ParseBookingMinutes(start)
	if !ok || startMinutes >= 24*60 {
		return DutyShift{}, ErrDutyShiftStartInvalid
	}

	if end != "" {
		endMinutes, ok := ParseBookingMinutes(end)
		if !ok || endMinutes > 24*60 {
			return DutyShift{}, ErrDutyShiftEndInvalid
		}
		if endMinutes == startMinutes {
			end = ""
		}
	}

	return DutyShift{Start: start, End: end}, nil
}

// Normalize returns a safe view of stored shift times for rendering.
func (s DutyShift) Normalize() DutyShift {
	start, end := NormalizeDutyShiftTimes(s.Start, s.End)
	if start == "" {
		return DutyShift{}
	}
	if _, ok := ParseBookingMinutes(start); !ok {
		return DutyShift{}
	}
	if end != "" {
		if minutes, ok := ParseBookingMinutes(end); !ok || minutes > 24*60 {
			end = ""
		}
	}

	return DutyShift{Start: start, End: end}
}

// Mode returns the duty duration model of the shift.
func (s DutyShift) Mode() string {
	s = s.Normalize()
	switch {
	case s.Start == "":
		return DutyShiftModeWorkingDay
	case s.End == "":
		return DutyShiftModeDaily
	default:
		return DutyShiftModeTimed
	}
}

// StartMinutes returns the shift start as minutes from midnight.
func (s DutyShift) StartMinutes() int {
	s = s.Normalize()
	if s.Start == "" {
		return 9 * 60
	}
	minutes, _ := ParseBookingMinutes(s.Start)

	return minutes
}

// EndMinutes returns the shift end as minutes from midnight. The end of a
// working-day duty is 18:00 and the end of a daily 24 hour shift is the next
// day's start, so callers always get a positive duration for modes with an end.
func (s DutyShift) EndMinutes() int {
	s = s.Normalize()
	switch s.Mode() {
	case DutyShiftModeWorkingDay:
		return 18 * 60
	case DutyShiftModeDaily:
		return 24*60 + s.StartMinutes()
	default:
		minutes, _ := ParseBookingMinutes(s.End)
		if minutes == 0 {
			return 24 * 60
		}

		return minutes
	}
}

// Overnight reports whether a timed shift ends on the next calendar day.
func (s DutyShift) Overnight() bool {
	s = s.Normalize()
	if s.Mode() != DutyShiftModeTimed {
		return false
	}

	return s.EndMinutes() < s.StartMinutes()
}

// Label returns the Russian description shown in duty tables and hints.
func (s DutyShift) Label() string {
	s = s.Normalize()
	switch s.Mode() {
	case DutyShiftModeWorkingDay:
		return "рабочий день, " + DutyWorkingDayStart + "–" + DutyWorkingDayEnd
	case DutyShiftModeDaily:
		return "круглосуточно, с " + s.Start
	default:
		return s.Start + "–" + s.End
	}
}

// DutyAssignment is one employee duty shift on a date or a date range.
type DutyAssignment struct {
	ID              int
	CompanyID       int
	EmployeeID      int
	EmployeeName    string
	EmployeeEmail   string
	DepartmentID    int
	DepartmentName  string
	Position        string
	DutyShiftStart  string
	DutyShiftEnd    string
	DateStart       string
	DateEnd         string
	Note            string
	CreatedByUserID int
	UpdatedByUserID int
	CreatedAt       string
	UpdatedAt       string
}

// Shift returns the department shift template that applies to the assignment.
func (d DutyAssignment) Shift() DutyShift {
	return DutyShift{Start: d.DutyShiftStart, End: d.DutyShiftEnd}.Normalize()
}

// DutyShiftLabel returns the shift description of the assignment.
func (d DutyAssignment) DutyShiftLabel() string {
	return d.Shift().Label()
}

// DutyShift returns the configured duty shift of the department.
func (d Department) DutyShift() DutyShift {
	return DutyShift{Start: d.DutyShiftStart, End: d.DutyShiftEnd}.Normalize()
}

// DutyShiftLabel returns the Russian description of the department duty shift.
func (d Department) DutyShiftLabel() string {
	return d.DutyShift().Label()
}

// ParseDutyDepartmentIDs parses a comma-separated list of department IDs.
func ParseDutyDepartmentIDs(raw string) []int {
	seen := make(map[int]bool)
	var ids []int

	for _, part := range strings.Split(raw, ",") {
		id, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Ints(ids)

	return ids
}

// JoinDutyDepartmentIDs normalizes a list of department IDs for storage.
func JoinDutyDepartmentIDs(ids []int) string {
	seen := make(map[int]bool)
	unique := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	sort.Ints(unique)

	parts := make([]string, 0, len(unique))
	for _, id := range unique {
		parts = append(parts, strconv.Itoa(id))
	}

	return strings.Join(parts, ",")
}

// SelectedDutyDepartmentIDs returns the IDs selected for the calendar duty
// filter. Before the user saved a choice the own department is selected.
func SelectedDutyDepartmentIDs(
	filterSet bool,
	ids []int,
	ownDepartmentID int,
) map[int]bool {
	selected := make(map[int]bool)

	if !filterSet {
		if ownDepartmentID > 0 {
			selected[ownDepartmentID] = true
		}

		return selected
	}

	for _, id := range ids {
		if id > 0 {
			selected[id] = true
		}
	}

	return selected
}

// DateRangeLabel returns the duty dates for display in the interface.
func (d DutyAssignment) DateRangeLabel() string {
	start, startErr := ParseCalendarDate(strings.TrimSpace(d.DateStart))
	end, endErr := ParseCalendarDate(strings.TrimSpace(d.DateEnd))
	if startErr != nil || endErr != nil {
		if d.DateStart == d.DateEnd {
			return d.DateStart
		}

		return d.DateStart + " — " + d.DateEnd
	}

	if start.Equal(end) {
		return start.Format("02.01.2006")
	}

	return start.Format("02.01.2006") + " — " + end.Format("02.01.2006")
}

// DutyAssignmentInput is the editable part of a DutyAssignment.
type DutyAssignmentInput struct {
	EmployeeID int
	DateStart  string
	DateEnd    string
	Note       string
}

// ValidateDutyAssignmentInput checks the employee, date range and note of a
// duty assignment.
func ValidateDutyAssignmentInput(input DutyAssignmentInput) error {
	if input.EmployeeID <= 0 {
		return fmt.Errorf("employee is required")
	}

	dateStart := strings.TrimSpace(input.DateStart)
	dateEnd := strings.TrimSpace(input.DateEnd)
	if dateEnd == "" {
		dateEnd = dateStart
	}

	start, err := time.Parse(CalendarDateLayout, dateStart)
	if err != nil {
		return fmt.Errorf("invalid duty start date")
	}

	end, err := time.Parse(CalendarDateLayout, dateEnd)
	if err != nil {
		return fmt.Errorf("invalid duty end date")
	}

	if end.Before(start) {
		return fmt.Errorf("duty end date is before start date")
	}

	if utf8.RuneCountInString(strings.TrimSpace(input.Note)) > DutyMaxNoteLength {
		return fmt.Errorf("duty note is too long")
	}

	return nil
}

// DutyHistoryEntry records one change of a duty assignment. The history is
// kept even after the assignment is deleted.
type DutyHistoryEntry struct {
	ID           int
	AssignmentID int
	CompanyID    int
	EmployeeID   int
	EmployeeName string
	ActorUserID  int
	ActorName    string
	Action       string
	Details      string
	CreatedAt    string
}

// ActionLabel returns the Russian label of a duty history action.
func (h DutyHistoryEntry) ActionLabel() string {
	switch h.Action {
	case "created":
		return "Создано"
	case "updated":
		return "Изменено"
	case "deleted":
		return "Удалено"
	default:
		return h.Action
	}
}
