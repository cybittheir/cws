package http

import (
	"bytes"
	"encoding/csv"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
)

// VacationPrintRow is one vacation row of the printable vacation schedule.
type VacationPrintRow struct {
	Number       int
	Employee     string
	Position     string
	PlannedDates string
	ActualDates  string
	Status       string
	Comment      string
}

// VacationPrintGroup is one department section of the printable schedule.
type VacationPrintGroup struct {
	Department string
	Rows       []VacationPrintRow
}

type vacationGroup struct {
	DepartmentID int
	Department   string
	Employees    []domain.VacationEmployee
	Periods      map[int][]domain.VacationPeriod
}

func vacationStatusFilterFromRequest(r *http.Request) string {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status"))) {
	case "planning", "approved":
		return strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	default:
		return "all"
	}
}

func vacationStatusMatchesSlice(status, slice string) bool {
	switch slice {
	case "planning":
		return status == domain.VacationStatusPlanning ||
			status == domain.VacationStatusLocked ||
			status == domain.VacationStatusNeedsClarification
	case "approved":
		return status == domain.VacationStatusApproved ||
			status == domain.VacationStatusChangeRequested ||
			status == domain.VacationStatusCancelRequested
	default:
		return status != domain.VacationStatusCancelled
	}
}

func vacationSliceLabel(slice string) string {
	switch slice {
	case "planning":
		return "Запланированные"
	case "approved":
		return "Утверждённые"
	default:
		return "Все отпуска"
	}
}

// vacationScopeData returns employees and periods visible to the current
// manager for the year, optionally limited to one department and a status
// slice. Company admins and HR see the whole company; department managers see
// only supervised departments.
func (h *Handler) vacationScopeData(
	r *http.Request,
	session domain.SessionContext,
	year, departmentID int,
	statusFilter string,
) ([]domain.VacationEmployee, []domain.VacationPeriod, []domain.Department, error) {
	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		return nil, nil, nil, err
	}
	var departmentFilter map[int]bool
	if departmentID > 0 {
		departmentFilter, departmentID = departmentSubtree(departments, departmentID)
	}

	employees, err := h.store.VacationEmployees(r.Context(), session.ActiveCompanyID)
	if err != nil {
		return nil, nil, nil, err
	}

	allowed := make(map[int]bool, len(employees))
	scopedEmployees := make([]domain.VacationEmployee, 0, len(employees))
	for _, employee := range employees {
		if departmentFilter != nil && !departmentFilter[employee.DepartmentID] {
			continue
		}
		if !h.canManageVacationEmployee(r, session, session.ActiveCompanyID, employee.EmployeeID) {
			continue
		}
		allowed[employee.EmployeeID] = true
		scopedEmployees = append(scopedEmployees, employee)
	}

	periods, err := h.store.VacationPeriods(r.Context(), session.ActiveCompanyID, year, 0)
	if err != nil {
		return nil, nil, nil, err
	}
	scopedPeriods := make([]domain.VacationPeriod, 0, len(periods))
	for _, period := range periods {
		if !allowed[period.EmployeeID] || !vacationStatusMatchesSlice(period.Status, statusFilter) {
			continue
		}
		scopedPeriods = append(scopedPeriods, period)
	}

	return scopedEmployees, scopedPeriods, departments, nil
}

func buildVacationGroups(
	employees []domain.VacationEmployee,
	periods []domain.VacationPeriod,
	departments []domain.Department,
) []vacationGroup {
	departmentLabels := make(map[int]string, len(departments))
	for _, department := range departments {
		label := strings.TrimSpace(department.Path)
		if label == "" {
			label = strings.TrimSpace(department.Name)
		}
		if label == "" {
			label = "Подразделение"
		}
		departmentLabels[department.ID] = label
	}

	periodsByEmployee := make(map[int][]domain.VacationPeriod)
	for _, period := range periods {
		if period.Status == domain.VacationStatusCancelled {
			continue
		}
		periodsByEmployee[period.EmployeeID] = append(periodsByEmployee[period.EmployeeID], period)
	}
	for employeeID := range periodsByEmployee {
		list := periodsByEmployee[employeeID]
		sort.SliceStable(list, func(i, j int) bool {
			if list[i].PlannedStart != list[j].PlannedStart {
				return list[i].PlannedStart < list[j].PlannedStart
			}

			return list[i].ID < list[j].ID
		})
		periodsByEmployee[employeeID] = list
	}

	groupsByDepartment := make(map[int]*vacationGroup)
	for _, employee := range employees {
		label := departmentLabels[employee.DepartmentID]
		if label == "" {
			if name := strings.TrimSpace(employee.DepartmentName); name != "" {
				label = name
			} else {
				label = "Без подразделения"
			}
		}

		group := groupsByDepartment[employee.DepartmentID]
		if group == nil {
			group = &vacationGroup{
				DepartmentID: employee.DepartmentID,
				Department:   label,
				Periods:      periodsByEmployee,
			}
			groupsByDepartment[employee.DepartmentID] = group
		}
		group.Employees = append(group.Employees, employee)
	}

	groups := make([]vacationGroup, 0, len(groupsByDepartment))
	for _, group := range groupsByDepartment {
		sort.SliceStable(group.Employees, func(i, j int) bool {
			left := strings.ToLower(group.Employees[i].FullName())
			right := strings.ToLower(group.Employees[j].FullName())
			if left != right {
				return left < right
			}

			return group.Employees[i].EmployeeID < group.Employees[j].EmployeeID
		})
		groups = append(groups, *group)
	}

	sort.SliceStable(groups, func(i, j int) bool {
		if (groups[i].DepartmentID == 0) != (groups[j].DepartmentID == 0) {
			return groups[j].DepartmentID == 0
		}
		left := strings.ToLower(groups[i].Department)
		right := strings.ToLower(groups[j].Department)
		if left != right {
			return left < right
		}

		return groups[i].DepartmentID < groups[j].DepartmentID
	})

	return groups
}

func vacationPeriodComment(period domain.VacationPeriod) string {
	parts := make([]string, 0, 3)
	if comment := strings.TrimSpace(period.Comment); comment != "" {
		parts = append(parts, comment)
	}
	if comment := strings.TrimSpace(period.RequestComment); comment != "" {
		parts = append(parts, comment)
	}
	if comment := strings.TrimSpace(period.ManagerComment); comment != "" {
		parts = append(parts, comment)
	}

	return strings.Join(parts, "; ")
}

func (h *Handler) vacationExportCSV(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	year := h.vacationYearFromRequest(r)
	departmentID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("department")))
	statusFilter := vacationStatusFilterFromRequest(r)
	employees, periods, departments, err := h.vacationScopeData(
		r, session, year, departmentID, statusFilter,
	)
	if err != nil {
		h.logger.Printf("load vacations for export: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}
	if statusFilter != "all" {
		employees = vacationEmployeesWithPeriods(employees, periods)
	}

	groups := buildVacationGroups(employees, periods, departments)

	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF")

	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	_ = writer.Write([]string{
		"Сотрудник", "Email", "Подразделение", "Должность",
		"План с", "План по", "Факт с", "Факт по", "Статус", "Подтверждён",
	})

	for _, group := range groups {
		for _, employee := range group.Employees {
			employeePeriods := group.Periods[employee.EmployeeID]
			if len(employeePeriods) == 0 {
				_ = writer.Write([]string{
					employee.FullName(), employee.Email, group.Department, employee.Position,
					"", "", "", "", "Нет плана", "",
				})
				continue
			}
			for _, period := range employeePeriods {
				_ = writer.Write([]string{
					employee.FullName(), employee.Email, group.Department, employee.Position,
					period.PlannedStart, period.PlannedEnd,
					period.ActualStart, period.ActualEnd,
					domain.VacationStatusLabel(period.Status),
					period.ConfirmedAt,
				})
			}
		}
	}
	writer.Flush()

	if err = writer.Error(); err != nil {
		h.logger.Printf("write vacation export: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	filename := "vacations-" + strconv.Itoa(year)
	if statusFilter != "all" {
		filename += "-" + statusFilter
	}
	filename += ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buffer.Bytes())
}

func vacationEmployeesWithPeriods(
	employees []domain.VacationEmployee,
	periods []domain.VacationPeriod,
) []domain.VacationEmployee {
	withPeriods := make(map[int]bool, len(periods))
	for _, period := range periods {
		withPeriods[period.EmployeeID] = true
	}

	result := make([]domain.VacationEmployee, 0, len(employees))
	for _, employee := range employees {
		if withPeriods[employee.EmployeeID] {
			result = append(result, employee)
		}
	}

	return result
}

func buildVacationPrintGroups(groups []vacationGroup) []VacationPrintGroup {
	result := make([]VacationPrintGroup, 0, len(groups))
	number := 0

	for _, group := range groups {
		printGroup := VacationPrintGroup{
			Department: group.Department,
			Rows:       make([]VacationPrintRow, 0, len(group.Employees)),
		}

		for _, employee := range group.Employees {
			periods := group.Periods[employee.EmployeeID]
			if len(periods) == 0 {
				number++
				printGroup.Rows = append(printGroup.Rows, VacationPrintRow{
					Number:       number,
					Employee:     employee.FullName(),
					Position:     employee.Position,
					PlannedDates: "—",
					ActualDates:  "—",
					Status:       "Нет плана",
				})
				continue
			}
			for _, period := range periods {
				number++
				planned := period.PlannedStart + " — " + period.PlannedEnd
				actual := "—"
				if period.HasActual() {
					actual = period.ActualStart + " — " + period.ActualEnd
				}
				printGroup.Rows = append(printGroup.Rows, VacationPrintRow{
					Number:       number,
					Employee:     employee.FullName(),
					Position:     employee.Position,
					PlannedDates: planned,
					ActualDates:  actual,
					Status:       domain.VacationStatusLabel(period.Status),
					Comment:      vacationPeriodComment(period),
				})
			}
		}

		if len(printGroup.Rows) > 0 {
			result = append(result, printGroup)
		}
	}

	return result
}

func (h *Handler) vacationPrintPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	year := h.vacationYearFromRequest(r)
	departmentID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("department")))
	statusFilter := vacationStatusFilterFromRequest(r)
	employees, periods, departments, err := h.vacationScopeData(
		r, session, year, departmentID, statusFilter,
	)
	if err != nil {
		h.logger.Printf("load vacations for print: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}
	if statusFilter != "all" {
		employees = vacationEmployeesWithPeriods(employees, periods)
	}

	groups := buildVacationGroups(employees, periods, departments)
	printGroups := buildVacationPrintGroups(groups)

	companyName := ""
	if session.Company != nil {
		companyName = session.Company.Name
	}
	if companyName == "" && session.Membership != nil {
		companyName = session.Membership.CompanyName
	}

	departmentName := ""
	for _, department := range departments {
		if department.ID == departmentID {
			departmentName = department.Path
			if departmentName == "" {
				departmentName = department.Name
			}
			break
		}
	}

	h.render(w, r, http.StatusOK, "vacation_print.html", Page{
		Title:                    "Печать отпусков",
		ActivePage:               "management",
		User:                     session.User,
		ActiveCompanyID:          session.ActiveCompanyID,
		CSRFToken:                h.csrfToken(r),
		CanManage:                h.canManage(session),
		CanManageAccounts:        h.canManageAccounts(session),
		VacationYear:             year,
		VacationPrintYear:        year,
		VacationPrintDepartment:  departmentName,
		VacationPrintSlice:       vacationSliceLabel(statusFilter),
		VacationPrintStatusParam: statusFilter,
		VacationPrintGroups:      printGroups,
		VacationPrintCompany:     companyName,
		VacationPrintDate: time.Now().
			In(h.calendarLocation(session)).
			Format("02.01.2006"),
	})
}
