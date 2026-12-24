package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var (
	ErrVacationWindowClosed  = errors.New("vacation planning window is closed")
	ErrVacationForbidden     = errors.New("vacation action is forbidden")
	ErrVacationShiftTooLarge = errors.New("vacation shift is too large")
	ErrVacationConfirmWindow = errors.New("vacation confirmation window is closed")
)

// VacationService applies the annual planning rules around the repository's
// state machine.
type VacationService struct {
	store repository.Store
}

func NewVacationService(store repository.Store) *VacationService {
	return &VacationService{store: store}
}

// Settings returns company options, applying defaults when none were saved.
func (s *VacationService) Settings(
	ctx context.Context,
	companyID int,
) (domain.VacationSettings, error) {
	settings, found, err := s.store.VacationSettings(ctx, companyID)
	if err != nil {
		return domain.VacationSettings{}, err
	}
	if !found {
		settings = domain.DefaultVacationSettings(companyID)
	}

	return settings.Normalize(), nil
}

// CreatePlanned creates a period during the self-service planning window.
func (s *VacationService) CreatePlanned(
	ctx context.Context,
	actorUserID, companyID, employeeID int,
	input domain.VacationPeriodInput,
	today time.Time,
) (domain.VacationPeriod, error) {
	settings, err := s.Settings(ctx, companyID)
	if err != nil {
		return domain.VacationPeriod{}, err
	}

	start, err := domain.ParseCalendarDate(input.PlannedStart)
	if err != nil {
		return domain.VacationPeriod{}, repository.ErrVacationInvalid
	}
	if !settings.PlanningOpen(start.Year(), today) {
		// Before the annual window opens nothing may be planned. After the
		// deadline self-service planning is closed, but an employee can still
		// ask for a new future vacation (for example after cancelling a fixed
		// period); managers see it as an unfixed plan and approve it manually.
		if today.Before(settings.PlanningOpenDate(start.Year())) {
			return domain.VacationPeriod{}, ErrVacationWindowClosed
		}

		todayDate := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
		if start.Before(todayDate) {
			return domain.VacationPeriod{}, ErrVacationWindowClosed
		}
	}

	return s.store.CreateVacationPeriod(ctx, actorUserID, companyID, employeeID, input)
}

// UpdatePlanned changes a plan while it is not fixed and the window is open.
func (s *VacationService) UpdatePlanned(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	input domain.VacationPeriodInput,
	today time.Time,
) (domain.VacationPeriod, error) {
	period, err := s.store.VacationPeriod(ctx, companyID, periodID)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	if period.EmployeeID != employeeID {
		return domain.VacationPeriod{}, repository.ErrVacationNotFound
	}

	settings, err := s.Settings(ctx, companyID)
	if err != nil {
		return domain.VacationPeriod{}, err
	}
	if !domain.VacationCanEditPlanned(period, settings, today) {
		return domain.VacationPeriod{}, ErrVacationWindowClosed
	}

	return s.store.UpdateVacationPeriod(
		ctx, actorUserID, companyID, employeeID, periodID, input,
	)
}

// DeletePlanned cancels a plan during the self-service window.
func (s *VacationService) DeletePlanned(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	today time.Time,
) error {
	period, err := s.store.VacationPeriod(ctx, companyID, periodID)
	if err != nil {
		return err
	}
	if period.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}

	settings, err := s.Settings(ctx, companyID)
	if err != nil {
		return err
	}
	if !domain.VacationCanEditPlanned(period, settings, today) {
		return ErrVacationWindowClosed
	}

	return s.store.DeleteVacationPeriod(
		ctx, actorUserID, companyID, employeeID, periodID,
	)
}

// DeleteByAdmin cancels any non-cancelled period of any employee, regardless
// of the planning window, year or status (including approved and confirmed).
// Administrator permissions are enforced by the transport layer; this tool is
// intended for correcting errors made during vacation import.
func (s *VacationService) DeleteByAdmin(
	ctx context.Context,
	actorUserID, companyID, periodID int,
) error {
	return s.store.DeleteVacationPeriodByAdmin(
		ctx, actorUserID, companyID, periodID,
	)
}

// RequestChange asks a manager to accept new actual dates.
func (s *VacationService) RequestChange(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	input domain.VacationChangeInput,
) error {
	period, err := s.store.VacationPeriod(ctx, companyID, periodID)
	if err != nil {
		return err
	}
	if period.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if period.Confirmed() {
		return repository.ErrVacationTransition
	}

	settings, err := s.Settings(ctx, companyID)
	if err != nil {
		return err
	}
	if domain.ShiftExceedsLimit(
		period.PlannedStart, period.PlannedEnd,
		input.ActualStart, input.ActualEnd, settings.MaxShiftDays,
	) {
		return ErrVacationShiftTooLarge
	}

	return s.store.RequestVacationChange(
		ctx, actorUserID, companyID, employeeID, periodID, input,
	)
}

// RequestCancel asks a manager to cancel an approved vacation.
func (s *VacationService) RequestCancel(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	comment string,
) error {
	period, err := s.store.VacationPeriod(ctx, companyID, periodID)
	if err != nil {
		return err
	}
	if period.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}

	return s.store.RequestVacationCancel(
		ctx, actorUserID, companyID, employeeID, periodID, comment,
	)
}

// Confirm lets the employee confirm an approved vacation during the last
// configured days before its start. When dates were not moved, the planned
// dates become the actual dates in the repository.
func (s *VacationService) Confirm(
	ctx context.Context,
	actorUserID, companyID, employeeID, periodID int,
	today time.Time,
) error {
	period, err := s.store.VacationPeriod(ctx, companyID, periodID)
	if err != nil {
		return err
	}
	if period.EmployeeID != employeeID {
		return repository.ErrVacationNotFound
	}
	if !domain.CanConfirmVacation(period.Status) {
		return repository.ErrVacationTransition
	}
	if period.Confirmed() {
		return nil
	}

	settings, err := s.Settings(ctx, companyID)
	if err != nil {
		return err
	}

	start, err := domain.ParseCalendarDate(period.ScheduledStart())
	if err != nil {
		return repository.ErrVacationInvalid
	}

	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	open := start.AddDate(0, 0, -settings.ConfirmDaysBefore)

	if today.Before(open) || today.After(start) {
		return ErrVacationConfirmWindow
	}

	return s.store.ConfirmVacationPeriod(
		ctx, actorUserID, companyID, employeeID, periodID,
	)
}

// Fix approves one or more planned periods. Manager permissions are enforced
// by the transport layer.
func (s *VacationService) Fix(
	ctx context.Context,
	actorUserID, companyID int,
	periodIDs []int,
) (int, error) {
	return s.store.FixVacationPeriods(ctx, actorUserID, companyID, periodIDs)
}

// Resolve approves or rejects a pending request.
func (s *VacationService) Resolve(
	ctx context.Context,
	actorUserID, companyID, periodID int,
	approve bool,
	comment string,
) error {
	return s.store.ResolveVacationRequest(
		ctx, actorUserID, companyID, periodID, approve, comment,
	)
}

// ManagementView builds the management page summary.
func BuildVacationManagementView(
	year int,
	settings domain.VacationSettings,
	today time.Time,
	employees []domain.VacationEmployee,
	periods []domain.VacationPeriod,
) domain.VacationManagementView {
	settings = settings.Normalize()

	view := domain.VacationManagementView{
		Year:         year,
		Settings:     settings,
		PlanningOpen: settings.PlanningOpen(year, today),
		DeadlinePast: settings.PlanningDeadlinePassed(year, today),
		Periods:      periods,
	}

	byEmployee := make(map[int][]domain.VacationPeriod)
	for _, period := range periods {
		byEmployee[period.EmployeeID] = append(byEmployee[period.EmployeeID], period)

		if domain.CanResolveVacationRequest(period.Status) {
			view.Pending = append(view.Pending, period)
		}
	}

	for _, employee := range employees {
		summary := domain.VacationYearSummary{Employee: employee}
		active := 0

		for _, period := range byEmployee[employee.EmployeeID] {
			if period.Status == domain.VacationStatusCancelled {
				continue
			}

			active++
			summary.Periods = append(summary.Periods, period)

			if domain.CanFixVacation(period.Status) {
				summary.Unfixed++
			} else {
				summary.Fixed++
			}
		}

		summary.Total = active
		summary.WithoutPlan = active == 0
		summary.NeedsAttention = summary.WithoutPlan || summary.Unfixed > 0

		view.Employees = append(view.Employees, summary)

		if summary.WithoutPlan {
			view.WithoutPlan = append(view.WithoutPlan, employee)
		}
		if summary.Unfixed > 0 {
			view.Unfixed = append(view.Unfixed, employee)
		}
	}

	sort.SliceStable(view.Pending, func(i, j int) bool {
		return view.Pending[i].PlannedStart < view.Pending[j].PlannedStart
	})

	return view
}

// BuildVacationTimeline builds a Gantt view of published vacations.
func BuildVacationTimeline(
	year int,
	employees []domain.VacationEmployee,
	periods []domain.VacationPeriod,
) domain.VacationTimeline {
	first := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	last := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	totalDays := last.YearDay()

	timeline := domain.VacationTimeline{
		Year: year,
		Months: []string{
			"Янв", "Фев", "Мар", "Апр", "Май", "Июн",
			"Июл", "Авг", "Сен", "Окт", "Ноя", "Дек",
		},
		DayWidth: 100 / float64(totalDays),
	}

	byEmployee := make(map[int][]domain.VacationPeriod)
	for _, period := range periods {
		if period.Status == domain.VacationStatusCancelled {
			continue
		}

		byEmployee[period.EmployeeID] = append(byEmployee[period.EmployeeID], period)
	}

	for _, employee := range employees {
		employeePeriods := byEmployee[employee.EmployeeID]
		if len(employeePeriods) == 0 {
			continue
		}

		row := domain.VacationTimelineRow{Employee: employee}

		for _, period := range employeePeriods {
			start, err := domain.ParseCalendarDate(period.ScheduledStart())
			if err != nil {
				continue
			}
			end, err := domain.ParseCalendarDate(period.ScheduledEnd())
			if err != nil || end.Before(start) {
				continue
			}

			// Keep only the part of the bar that falls into the selected year.
			if start.Before(first) {
				start = first
			}
			if end.After(last) {
				end = last
			}
			if end.Before(first) || start.After(last) {
				continue
			}

			startDay := start.YearDay()
			endDay := end.YearDay()
			width := float64(endDay-startDay+1) * timeline.DayWidth

			row.Bars = append(row.Bars, domain.VacationTimelineBar{
				PeriodID: period.ID,
				Label:    period.ScheduledStart() + " – " + period.ScheduledEnd(),
				Status:   period.Status,
				Title:    period.FullName() + ": " + domain.VacationStatusLabel(period.Status),
				Left:     float64(startDay-1) * timeline.DayWidth,
				Width:    width,
			})
		}

		if len(row.Bars) > 0 {
			timeline.Rows = append(timeline.Rows, row)
		}
	}

	// Overlaps between different employees are the important signal of the
	// company chart: they mean that too many people are away at the same time.
	for i := range timeline.Rows {
		for j := range timeline.Rows[i].Bars {
			for k := i; k < len(timeline.Rows); k++ {
				start := 0
				if k == i {
					start = j + 1
				}

				for l := start; l < len(timeline.Rows[k].Bars); l++ {
					if vacationBarsOverlap(
						periods,
						timeline.Rows[i].Bars[j].PeriodID,
						timeline.Rows[k].Bars[l].PeriodID,
					) {
						timeline.Rows[i].Bars[j].Overlap = true
						timeline.Rows[k].Bars[l].Overlap = true
					}
				}
			}
		}
	}

	return timeline
}

func vacationBarsOverlap(
	periods []domain.VacationPeriod,
	firstID, secondID int,
) bool {
	var first, second *domain.VacationPeriod

	for i := range periods {
		switch periods[i].ID {
		case firstID:
			first = &periods[i]
		case secondID:
			second = &periods[i]
		}
	}

	if first == nil || second == nil {
		return false
	}

	return domain.VacationOverlaps(
		first.ScheduledStart(), first.ScheduledEnd(),
		second.ScheduledStart(), second.ScheduledEnd(),
	)
}

// VacationYears returns the years offered by the page selectors: the current
// year and the next two planning years.
func VacationYears(today time.Time) []int {
	year := today.Year()

	return []int{year, year + 1, year + 2}
}

// ImportVacationRow is one parsed row of a planned-vacations file.
type ImportVacationRow struct {
	Line         int
	Email        string
	EmployeeName string
	DepartmentNo int
	Start        string
	End          string
	Comment      string
}

// VacationImportResult is the outcome of one imported row.
type VacationImportResult struct {
	Line     int
	Email    string
	Employee string
	Start    string
	End      string
	Status   string
	Message  string
}

// VacationImportReport summarizes an import.
type VacationImportReport struct {
	FileName string
	Rows     []VacationImportResult
	Created  int
	Skipped  int
	Failed   int
}

// ImportPlanned creates planned periods from parsed rows. Rows that cannot be
// matched, have invalid dates or overlap an existing period are reported and
// skipped without aborting the rest of the file.
func (s *VacationService) ImportPlanned(
	ctx context.Context,
	actorUserID, companyID int,
	fileName string,
	rows []ImportVacationRow,
) (VacationImportReport, error) {
	report := VacationImportReport{FileName: fileName}
	if len(rows) == 0 {
		return report, nil
	}

	emails := make([]string, 0, len(rows))
	nameLookupNeeded := false

	for _, row := range rows {
		if strings.TrimSpace(row.Email) == "" {
			nameLookupNeeded = true
			continue
		}

		emails = append(emails, row.Email)
	}

	employees, err := s.store.VacationEmployeeRefsByEmail(ctx, companyID, emails)
	if err != nil {
		return report, err
	}

	var nameIndex map[string][]domain.VacationEmployee

	if nameLookupNeeded {
		allEmployees, err := s.store.VacationEmployees(ctx, companyID)
		if err != nil {
			return report, err
		}

		nameIndex = vacationEmployeeNameIndex(allEmployees)
	}

	for _, row := range rows {
		result := VacationImportResult{
			Line:     row.Line,
			Email:    row.Email,
			Employee: row.EmployeeName,
			Start:    row.Start,
			End:      row.End,
		}

		input := domain.VacationPeriodInput{
			PlannedStart: row.Start,
			PlannedEnd:   row.End,
			Comment:      row.Comment,
		}

		if err := domain.ValidateVacationPeriodInput(input); err != nil {
			result.Status = "failed"
			result.Message = importVacationDateMessage(err)
			report.Failed++
			report.Rows = append(report.Rows, result)
			continue
		}

		var (
			employee  domain.VacationEmployee
			found     bool
			ambiguous bool
		)

		if strings.TrimSpace(row.Email) == "" {
			employee, found, ambiguous = matchVacationEmployeeByName(
				nameIndex, row.EmployeeName, row.DepartmentNo,
			)
		} else {
			employee, found = employees[normalizeVacationEmail(row.Email)]
		}

		if ambiguous {
			result.Employee = row.EmployeeName
			result.Status = "failed"
			result.Message = "несколько сотрудников с таким именем — уточните вручную"
			report.Failed++
			report.Rows = append(report.Rows, result)
			continue
		}

		if !found {
			result.Employee = row.EmployeeName
			result.Status = "failed"

			if strings.TrimSpace(row.Email) == "" {
				result.Message = "сотрудник с таким именем не найден"
			} else {
				result.Message = "сотрудник с таким email не найден"
			}

			report.Failed++
			report.Rows = append(report.Rows, result)
			continue
		}

		result.Employee = employee.FullName()
		if employee.Email != "" {
			result.Email = employee.Email
		}

		if _, err := s.store.CreateVacationPeriod(
			ctx, actorUserID, companyID, employee.EmployeeID, input,
		); err != nil {
			if errors.Is(err, repository.ErrVacationOverlap) {
				result.Status = "skipped"
				result.Message = "период пересекается с уже добавленным"
				report.Skipped++
			} else {
				result.Status = "failed"
				result.Message = "не удалось сохранить период"
				report.Failed++
			}

			report.Rows = append(report.Rows, result)
			continue
		}

		result.Status = "created"
		result.Message = "план добавлен"
		report.Created++
		report.Rows = append(report.Rows, result)
	}

	return report, nil
}

func normalizeVacationEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func importVacationDateMessage(err error) string {
	switch err.Error() {
	case "invalid start date", "invalid end date":
		return "некорректная дата"
	case "end date is before start date":
		return "дата окончания раньше даты начала"
	case "vacation is too long":
		return "период слишком длинный"
	case "comment is too long":
		return "слишком длинный комментарий"
	default:
		return fmt.Sprintf("ошибка: %v", err)
	}
}
