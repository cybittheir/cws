package domain

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// DutyMaxNoteLength is the maximum length of the optional note of a duty
// assignment.
const DutyMaxNoteLength = 200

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
	DateStart       string
	DateEnd         string
	Note            string
	CreatedByUserID int
	UpdatedByUserID int
	CreatedAt       string
	UpdatedAt       string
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
