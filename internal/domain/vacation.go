package domain

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Vacation workflow states. A period starts as a plan (planning), is fixed by
// HR or a department manager (approved), and may later be changed or cancelled
// through a request that is resolved by the same managers.
const (
	VacationStatusPlanning           = "planning"
	VacationStatusLocked             = "locked"
	VacationStatusApproved           = "approved"
	VacationStatusNeedsClarification = "needs_clarification"
	VacationStatusChangeRequested    = "change_requested"
	VacationStatusCancelRequested    = "cancel_requested"
	VacationStatusCancelled          = "cancelled"
)

// Vacation actions stored in the history table.
const (
	VacationActionCreated         = "created"
	VacationActionUpdated         = "updated"
	VacationActionDeleted         = "deleted"
	VacationActionFixed           = "fixed"
	VacationActionChangeRequested = "change_requested"
	VacationActionCancelRequested = "cancel_requested"
	VacationActionChangeApproved  = "change_approved"
	VacationActionChangeRejected  = "change_rejected"
	VacationActionCancelApproved  = "cancel_approved"
	VacationActionCancelRejected  = "cancel_rejected"
	VacationActionConfirmed       = "confirmed"
)

// VacationMaxShiftDays is the largest allowed difference between planned and
// actual dates. A larger shift is not accepted even after approval.
const VacationMaxShiftDays = 7

// VacationConfirmDaysBefore is the window before the vacation start when the
// employee may confirm the period.
const VacationConfirmDaysBefore = 7

// VacationSettings are company-wide annual planning options.
type VacationSettings struct {
	CompanyID int
	// PlanningOpenMonth is the month of the previous year when planning opens.
	PlanningOpenMonth int
	// PlanningDeadlineMonth and PlanningDeadlineDay are in the previous year:
	// for the 2027 vacation year the default deadline is 31 December 2026.
	PlanningDeadlineMonth int
	PlanningDeadlineDay   int
	MaxShiftDays          int
	ConfirmDaysBefore     int
}

// DefaultVacationSettings returns the defaults used until a company saves its
// own settings: planning opens on 1 November, the deadline is 31 December,
// a shift of up to seven days is allowed and confirmation is possible during
// the last seven days before the start.
func DefaultVacationSettings(companyID int) VacationSettings {
	return VacationSettings{
		CompanyID:             companyID,
		PlanningOpenMonth:     int(time.November),
		PlanningDeadlineMonth: int(time.December),
		PlanningDeadlineDay:   31,
		MaxShiftDays:          VacationMaxShiftDays,
		ConfirmDaysBefore:     VacationConfirmDaysBefore,
	}
}

// Normalize repairs out-of-range values so old or malformed rows cannot break
// the planning window.
func (s VacationSettings) Normalize() VacationSettings {
	defaults := DefaultVacationSettings(s.CompanyID)

	if s.PlanningOpenMonth < 1 || s.PlanningOpenMonth > 12 {
		s.PlanningOpenMonth = defaults.PlanningOpenMonth
	}
	if s.PlanningDeadlineMonth < 1 || s.PlanningDeadlineMonth > 12 {
		s.PlanningDeadlineMonth = defaults.PlanningDeadlineMonth
	}
	if s.PlanningDeadlineDay < 1 || s.PlanningDeadlineDay > 31 {
		s.PlanningDeadlineDay = defaults.PlanningDeadlineDay
	}
	if s.MaxShiftDays < 0 || s.MaxShiftDays > 60 {
		s.MaxShiftDays = defaults.MaxShiftDays
	}
	if s.ConfirmDaysBefore < 0 || s.ConfirmDaysBefore > 60 {
		s.ConfirmDaysBefore = defaults.ConfirmDaysBefore
	}

	// 31 February and similar dates must not silently roll over: clamp the
	// deadline to the last day of the selected month.
	if s.PlanningDeadlineDay > daysInMonthFor(s.PlanningDeadlineMonth) {
		s.PlanningDeadlineDay = daysInMonthFor(s.PlanningDeadlineMonth)
	}

	return s
}

// PlanningOpenDate is the first day when employees may plan the given year.
func (s VacationSettings) PlanningOpenDate(year int) time.Time {
	s = s.Normalize()

	return time.Date(year-1, time.Month(s.PlanningOpenMonth), 1, 0, 0, 0, 0, time.UTC)
}

// PlanningDeadline is the last day when employees may edit their plans.
func (s VacationSettings) PlanningDeadline(year int) time.Time {
	s = s.Normalize()

	month := time.Month(s.PlanningDeadlineMonth)
	day := s.PlanningDeadlineDay

	// 31 February must not roll over into March. Clamp against the calendar
	// of the actual planning year, which may or may not be a leap year.
	if last := time.Date(year-1, month+1, 0, 0, 0, 0, 0, time.UTC).Day(); day > last {
		day = last
	}

	return time.Date(year-1, month, day, 0, 0, 0, 0, time.UTC)
}

// PlanningOpenLabel returns the opening date in ДД.ММ.ГГГГ format.
func (s VacationSettings) PlanningOpenLabel(year int) string {
	return s.PlanningOpenDate(year).Format("02.01.2006")
}

// PlanningDeadlineLabel returns the deadline in ДД.ММ.ГГГГ format.
func (s VacationSettings) PlanningDeadlineLabel(year int) string {
	return s.PlanningDeadline(year).Format("02.01.2006")
}

// PlanningOpen reports whether employees may create or edit plans for year on
// the given day. Both boundaries are inclusive.
func (s VacationSettings) PlanningOpen(year int, day time.Time) bool {
	day = dateOnlyFor(day)

	return !day.Before(s.PlanningOpenDate(year)) && !day.After(s.PlanningDeadline(year))
}

// PlanningDeadlinePassed reports whether the self-service window is closed.
func (s VacationSettings) PlanningDeadlinePassed(year int, day time.Time) bool {
	return dateOnlyFor(day).After(s.PlanningDeadline(year))
}

// PlanningYearFor returns the planning year that should be offered on a date.
// From November a user normally plans the next year; in January the current
// year is offered until the previous year's deadline is clearly in the past.
func PlanningYearFor(day time.Time) int {
	return day.Year() + 1
}

// VacationPeriod is one planned or actual vacation of an employee.
type VacationPeriod struct {
	ID              int
	CompanyID       int
	EmployeeID      int
	UserID          int
	Email           string
	LastName        string
	FirstName       string
	MiddleName      string
	DepartmentID    int
	DepartmentName  string
	Position        string
	Year            int
	PlannedStart    string
	PlannedEnd      string
	ActualStart     string
	ActualEnd       string
	RequestedStart  string
	RequestedEnd    string
	Status          string
	Comment         string
	RequestComment  string
	ManagerComment  string
	RequestedAt     string
	ConfirmedAt     string
	FixedByUserID   int
	FixedAt         string
	CreatedByUserID int
	CreatedAt       string
	UpdatedAt       string
}

// StatusLabel returns the Russian state label.
func (p VacationPeriod) StatusLabel() string {
	return VacationStatusLabel(p.Status)
}

// FullName returns the employee display name.
func (p VacationPeriod) FullName() string {
	name := vacationFullName(p.LastName, p.FirstName, p.MiddleName)
	if name == "" {
		return p.Email
	}

	return name
}

// EffectiveStart returns the actual start when it is set, otherwise the plan.
func (p VacationPeriod) EffectiveStart() string {
	if p.ActualStart != "" {
		return p.ActualStart
	}

	return p.PlannedStart
}

// EffectiveEnd returns the actual end when it is set, otherwise the plan.
func (p VacationPeriod) EffectiveEnd() string {
	if p.ActualEnd != "" {
		return p.ActualEnd
	}

	return p.PlannedEnd
}

// ScheduledStart is the date that is visible in the general calendar. While a
// change is being reviewed the old approved dates stay published, so requested
// dates are deliberately ignored here.
func (p VacationPeriod) ScheduledStart() string {
	return p.EffectiveStart()
}

// ScheduledEnd is the visible end date, see ScheduledStart.
func (p VacationPeriod) ScheduledEnd() string {
	return p.EffectiveEnd()
}

// Fixed reports whether the plan has already been fixed by a manager.
func (p VacationPeriod) Fixed() bool {
	switch p.Status {
	case VacationStatusApproved,
		VacationStatusNeedsClarification,
		VacationStatusChangeRequested,
		VacationStatusCancelRequested:
		return true
	default:
		return false
	}
}

// Published reports whether the period should be shown in the shared calendar.
func (p VacationPeriod) Published() bool {
	return p.Status != VacationStatusCancelled
}

// HasActual reports whether actual dates have been set.
func (p VacationPeriod) HasActual() bool {
	return p.ActualStart != "" && p.ActualEnd != ""
}

// Confirmed reports whether the employee confirmed the vacation.
func (p VacationPeriod) Confirmed() bool {
	return p.ConfirmedAt != ""
}

// ShiftExceedsLimit reports whether actual dates differ from planned ones by
// more than the allowed number of days at either boundary.
func ShiftExceedsLimit(plannedStart, plannedEnd, actualStart, actualEnd string, limit int) bool {
	ps, err := ParseCalendarDate(plannedStart)
	if err != nil {
		return true
	}
	pe, err := ParseCalendarDate(plannedEnd)
	if err != nil {
		return true
	}
	as, err := ParseCalendarDate(actualStart)
	if err != nil {
		return true
	}
	ae, err := ParseCalendarDate(actualEnd)
	if err != nil {
		return true
	}

	if limit < 0 {
		limit = 0
	}

	return absDays(ps, as) > limit || absDays(pe, ae) > limit
}

// VacationPeriodInput is the editable part of a planned period.
type VacationPeriodInput struct {
	PlannedStart string
	PlannedEnd   string
	Comment      string
}

// VacationChangeInput is an employee's request to move a fixed vacation.
type VacationChangeInput struct {
	ActualStart string
	ActualEnd   string
	Comment     string
}

// VacationHistoryEntry records one workflow transition.
type VacationHistoryEntry struct {
	ID          int
	PeriodID    int
	CompanyID   int
	ActorUserID int
	ActorName   string
	Action      string
	FromStatus  string
	ToStatus    string
	Details     string
	CreatedAt   string
}

// ActionLabel returns the Russian history action label.
func (h VacationHistoryEntry) ActionLabel() string {
	return VacationActionLabel(h.Action)
}

// FromStatusLabel returns the Russian label of the previous state.
func (h VacationHistoryEntry) FromStatusLabel() string {
	return VacationStatusLabel(h.FromStatus)
}

// ToStatusLabel returns the Russian label of the next state.
func (h VacationHistoryEntry) ToStatusLabel() string {
	return VacationStatusLabel(h.ToStatus)
}

// VacationEmployee is an active employee with vacation-planning information.
type VacationEmployee struct {
	EmployeeID     int
	UserID         int
	LastName       string
	FirstName      string
	MiddleName     string
	DepartmentID   int
	DepartmentName string
	Position       string
	Email          string
}

// FullName returns the employee display name.
func (e VacationEmployee) FullName() string {
	name := vacationFullName(e.LastName, e.FirstName, e.MiddleName)
	if name == "" {
		return e.Email
	}

	return name
}

// VacationYearSummary groups periods of one employee for management views.
type VacationYearSummary struct {
	Employee       VacationEmployee
	Periods        []VacationPeriod
	Total          int
	Fixed          int
	Unfixed        int
	WithoutPlan    bool
	NeedsAttention bool
}

// VacationManagementView is the data prepared for the management page.
type VacationManagementView struct {
	Year         int
	Settings     VacationSettings
	PlanningOpen bool
	DeadlinePast bool
	Periods      []VacationPeriod
	Employees    []VacationYearSummary
	WithoutPlan  []VacationEmployee
	Unfixed      []VacationEmployee
	Pending      []VacationPeriod
}

// VacationTimelineBar is one bar of the company/department Gantt view.
type VacationTimelineBar struct {
	PeriodID int
	Label    string
	Status   string
	Title    string
	Left     float64
	Width    float64
	Overlap  bool
}

// VacationTimelineRow is one employee row of the Gantt view.
type VacationTimelineRow struct {
	Employee VacationEmployee
	Bars     []VacationTimelineBar
}

// VacationTimeline is the company or department vacation chart.
type VacationTimeline struct {
	Year     int
	Months   []string
	Rows     []VacationTimelineRow
	DayWidth float64
}

// VacationStatusLabel returns the Russian label of a vacation state.
func VacationStatusLabel(status string) string {
	switch status {
	case VacationStatusPlanning:
		return "Планируется"
	case VacationStatusLocked:
		return "Ожидает фиксации"
	case VacationStatusApproved:
		return "Утверждён"
	case VacationStatusNeedsClarification:
		return "Требует уточнения"
	case VacationStatusChangeRequested:
		return "Запрошен перенос"
	case VacationStatusCancelRequested:
		return "Запрошена отмена"
	case VacationStatusCancelled:
		return "Отменён"
	default:
		return status
	}
}

// VacationActionLabel returns the Russian label of a history action.
func VacationActionLabel(action string) string {
	switch action {
	case VacationActionCreated:
		return "Создан"
	case VacationActionUpdated:
		return "Изменён"
	case VacationActionDeleted:
		return "Удалён"
	case VacationActionFixed:
		return "Зафиксирован"
	case VacationActionChangeRequested:
		return "Запрошен перенос"
	case VacationActionCancelRequested:
		return "Запрошена отмена"
	case VacationActionChangeApproved:
		return "Перенос согласован"
	case VacationActionChangeRejected:
		return "Перенос отклонён"
	case VacationActionCancelApproved:
		return "Отмена согласована"
	case VacationActionCancelRejected:
		return "Отмена отклонена"
	case VacationActionConfirmed:
		return "Подтверждён сотрудником"
	default:
		return action
	}
}

// ValidVacationStatus reports whether a status is known.
func ValidVacationStatus(status string) bool {
	switch status {
	case VacationStatusPlanning,
		VacationStatusLocked,
		VacationStatusApproved,
		VacationStatusNeedsClarification,
		VacationStatusChangeRequested,
		VacationStatusCancelRequested,
		VacationStatusCancelled:
		return true
	default:
		return false
	}
}

// CanFixVacation reports whether a manager may fix the period.
func CanFixVacation(status string) bool {
	return status == VacationStatusPlanning || status == VacationStatusLocked
}

// CanRequestVacationChange reports whether the employee may request new dates.
func CanRequestVacationChange(status string) bool {
	return status == VacationStatusApproved ||
		status == VacationStatusNeedsClarification
}

// CanRequestVacationCancel reports whether the employee may request cancellation.
func CanRequestVacationCancel(status string) bool {
	return status == VacationStatusApproved ||
		status == VacationStatusNeedsClarification
}

// CanResolveVacationRequest reports whether a manager may resolve the request.
func CanResolveVacationRequest(status string) bool {
	return status == VacationStatusChangeRequested ||
		status == VacationStatusCancelRequested
}

// CanConfirmVacation reports whether the employee may confirm the period.
func CanConfirmVacation(status string) bool {
	return status == VacationStatusApproved
}

// ValidateVacationPeriodInput checks planned dates and comment.
func ValidateVacationPeriodInput(input VacationPeriodInput) error {
	start, err := ParseCalendarDate(input.PlannedStart)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}

	end, err := ParseCalendarDate(input.PlannedEnd)
	if err != nil {
		return fmt.Errorf("invalid end date")
	}

	if end.Before(start) {
		return fmt.Errorf("end date is before start date")
	}

	if end.Sub(start).Hours()/24 > 366 {
		return fmt.Errorf("vacation is too long")
	}

	if len([]rune(input.Comment)) > 1000 {
		return fmt.Errorf("comment is too long")
	}

	return nil
}

// ValidateVacationChangeInput checks requested (actual) dates and comment.
func ValidateVacationChangeInput(input VacationChangeInput) error {
	start, err := ParseCalendarDate(input.ActualStart)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}

	end, err := ParseCalendarDate(input.ActualEnd)
	if err != nil {
		return fmt.Errorf("invalid end date")
	}

	if end.Before(start) {
		return fmt.Errorf("end date is before start date")
	}

	if end.Sub(start).Hours()/24 > 366 {
		return fmt.Errorf("vacation is too long")
	}

	if len([]rune(input.Comment)) > 1000 {
		return fmt.Errorf("comment is too long")
	}

	return nil
}

// VacationOverlaps reports whether two inclusive periods intersect.
func VacationOverlaps(aStart, aEnd, bStart, bEnd string) bool {
	as, err := ParseCalendarDate(aStart)
	if err != nil {
		return false
	}
	ae, err := ParseCalendarDate(aEnd)
	if err != nil {
		return false
	}
	bs, err := ParseCalendarDate(bStart)
	if err != nil {
		return false
	}
	be, err := ParseCalendarDate(bEnd)
	if err != nil {
		return false
	}

	return !ae.Before(bs) && !as.After(be)
}

// VacationCanEditPlanned reports whether an employee may still edit the plan
// on the given day. A fixed period is never editable through the planning
// form, even before the company deadline.
func VacationCanEditPlanned(
	period VacationPeriod,
	settings VacationSettings,
	day time.Time,
) bool {
	if period.Status == VacationStatusPlanning {
		return settings.PlanningOpen(period.Year, day)
	}

	return false
}

func vacationFullName(lastName, firstName, middleName string) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{lastName, firstName, middleName} {
		if strings.TrimSpace(part) != "" {
			parts = append(parts, strings.TrimSpace(part))
		}
	}

	return strings.Join(parts, " ")
}

func dateOnlyFor(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, time.UTC)
}

func absDays(a, b time.Time) int {
	return int(math.Abs(a.Sub(b).Hours() / 24))
}

func daysInMonthFor(month int) int {
	return time.Date(2024, time.Month(month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}
