package http

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

// VacationPeriodView adds the actions available for one period to the
// template model.
type VacationPeriodView struct {
	Period      domain.VacationPeriod
	StatusLabel string
	Editable    bool
	CanChange   bool
	CanCancel   bool
	CanConfirm  bool
}

func (h *Handler) canManageVacations(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}
	if session.Membership == nil || !session.Membership.Active {
		return false
	}

	switch session.Membership.Role {
	case domain.RoleCompanyAdmin, domain.RoleHR, domain.RoleDepartmentManager:
		return true
	default:
		return false
	}
}

func (h *Handler) canAdminDeleteVacation(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}

	return session.Membership != nil && session.Membership.Active &&
		session.Membership.Role == domain.RoleCompanyAdmin
}

func (h *Handler) canManageVacationEmployee(
	r *http.Request,
	session domain.SessionContext,
	companyID, employeeID int,
) bool {
	if session.IsSystemAdmin {
		return true
	}
	if session.Membership == nil {
		return false
	}

	switch session.Membership.Role {
	case domain.RoleCompanyAdmin, domain.RoleHR:
		return true
	case domain.RoleDepartmentManager:
		viewer, err := h.store.VacationEmployeeByUser(
			r.Context(), companyID, session.User.ID,
		)
		if err != nil {
			if !errors.Is(err, repository.ErrVacationEmployee) {
				h.logger.Printf("check vacation manager employee: %v", err)
			}

			return false
		}

		ok, err := h.store.IsSupervisorOf(
			r.Context(), companyID, viewer.EmployeeID, employeeID,
		)
		if err != nil {
			h.logger.Printf("check vacation supervisor: %v", err)
			return false
		}

		return ok
	default:
		return false
	}
}

func (h *Handler) canManageVacationPeriod(
	r *http.Request,
	session domain.SessionContext,
	period domain.VacationPeriod,
) bool {
	return h.canManageVacationEmployee(
		r, session, period.CompanyID, period.EmployeeID,
	)
}

func vacationDefaultYear(today time.Time) int {
	if today.Month() >= time.November {
		return today.Year() + 1
	}

	return today.Year()
}

func (h *Handler) vacationYearFromRequest(r *http.Request) int {
	raw := strings.TrimSpace(r.FormValue("year"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("year"))
	}

	year, err := strconv.Atoi(raw)
	if err != nil || year < 1900 || year > 2200 {
		return vacationDefaultYear(time.Now())
	}

	return year
}

func vacationIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid vacation id")
	}

	return id, nil
}

func (h *Handler) vacationEmployee(
	r *http.Request,
	session domain.SessionContext,
) (domain.VacationEmployee, error) {
	return h.store.VacationEmployeeByUser(
		r.Context(), session.ActiveCompanyID, session.User.ID,
	)
}

func (h *Handler) vacationSettings(
	r *http.Request,
	companyID int,
) (domain.VacationSettings, error) {
	settings, found, err := h.store.VacationSettings(r.Context(), companyID)
	if err != nil {
		return domain.VacationSettings{}, err
	}
	if !found {
		settings = domain.DefaultVacationSettings(companyID)
	}

	return settings.Normalize(), nil
}

func (h *Handler) vacationPeriodViews(
	periods []domain.VacationPeriod,
	settings domain.VacationSettings,
	today time.Time,
) []VacationPeriodView {
	views := make([]VacationPeriodView, 0, len(periods))

	for _, period := range periods {
		views = append(views, VacationPeriodView{
			Period:      period,
			StatusLabel: domain.VacationStatusLabel(period.Status),
			Editable:    domain.VacationCanEditPlanned(period, settings, today),
			CanChange:   domain.CanRequestVacationChange(period.Status) && !period.Confirmed(),
			CanCancel:   domain.CanRequestVacationCancel(period.Status),
			CanConfirm: domain.CanConfirmVacation(period.Status) &&
				!period.Confirmed() &&
				vacationConfirmWindowOpen(period, settings, today),
		})
	}

	return views
}

func vacationConfirmWindowOpen(
	period domain.VacationPeriod,
	settings domain.VacationSettings,
	today time.Time,
) bool {
	start, err := domain.ParseCalendarDate(period.ScheduledStart())
	if err != nil {
		return false
	}

	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	open := start.AddDate(0, 0, -settings.ConfirmDaysBefore)

	return !today.Before(open) && !today.After(start)
}

func (h *Handler) vacationsPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	h.renderVacations(w, r, session, http.StatusOK, "")
}

func (h *Handler) renderVacations(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	message string,
) {
	location := h.calendarLocation(session)
	today := time.Now().In(location)

	employee, err := h.vacationEmployee(r, session)
	if errors.Is(err, repository.ErrVacationEmployee) {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("load vacation employee: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	settings, err := h.vacationSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load vacation settings: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	year := h.vacationYearFromRequest(r)
	periods, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, year, employee.EmployeeID,
	)
	if err != nil {
		h.logger.Printf("load vacation periods: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	notice := vacationNotice(r.URL.Query().Get("status"))
	if notice == "" && r.URL.Query().Get("saved") == "1" {
		notice = msgVacationSaved
	}

	page := Page{
		Title:                "Отпуска",
		ActivePage:           "vacations",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		VacationYear:         year,
		VacationYears:        service.VacationYears(today),
		VacationSettings:     settings,
		VacationPeriods:      periods,
		VacationPeriodViews:  h.vacationPeriodViews(periods, settings, today),
		VacationEmployee:     employee,
		VacationCanManage:    h.canManageVacations(session),
		VacationPlanningOpen: settings.PlanningOpen(year, today),
		VacationDeadlinePast: settings.PlanningDeadlinePassed(year, today),
		Notice:               notice,
		Error:                message,
	}

	h.render(w, r, status, "vacations.html", page)
}

func (h *Handler) vacationEditPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	period, err := h.store.VacationPeriod(r.Context(), session.ActiveCompanyID, periodID)
	if errors.Is(err, repository.ErrVacationNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load vacation period: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}
	if period.EmployeeID != employee.EmployeeID {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderVacationEdit(w, r, session, http.StatusOK, period, "", "")
}

func (h *Handler) renderVacationEdit(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	period domain.VacationPeriod,
	message, notice string,
) {
	location := h.calendarLocation(session)
	today := time.Now().In(location)

	settings, err := h.vacationSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load vacation settings: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	history, err := h.store.VacationHistory(
		r.Context(), session.ActiveCompanyID, period.ID,
	)
	if err != nil {
		h.logger.Printf("load vacation history: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	views := h.vacationPeriodViews([]domain.VacationPeriod{period}, settings, today)

	page := Page{
		Title:                     "Отпуск",
		ActivePage:                "vacations",
		User:                      session.User,
		ActiveCompanyID:           session.ActiveCompanyID,
		CSRFToken:                 h.csrfToken(r),
		CanManage:                 h.canManage(session),
		CanManageAccounts:         h.canManageAccounts(session),
		VacationYear:              period.Year,
		VacationYears:             service.VacationYears(today),
		VacationSettings:          settings,
		VacationPeriod:            &period,
		VacationPeriodView:        views[0],
		VacationHistory:           history,
		VacationCanManage:         h.canManageVacations(session),
		VacationPlanningOpen:      settings.PlanningOpen(period.Year, today),
		VacationDeadlinePast:      settings.PlanningDeadlinePassed(period.Year, today),
		VacationConfirmWindowOpen: vacationConfirmWindowOpen(period, settings, today),
		Notice:                    notice,
		Error:                     message,
	}

	h.render(w, r, status, "vacation_form.html", page)
}

func (h *Handler) vacationCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	input := domain.VacationPeriodInput{
		PlannedStart: strings.TrimSpace(r.FormValue("planned_start")),
		PlannedEnd:   strings.TrimSpace(r.FormValue("planned_end")),
		Comment:      strings.TrimSpace(r.FormValue("comment")),
	}

	location := h.calendarLocation(session)
	today := time.Now().In(location)

	if _, err = h.vacations.CreatePlanned(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, input, today,
	); err != nil {
		h.renderVacations(w, r, session, http.StatusBadRequest, vacationErrorMessage(err))
		return
	}

	start, _ := domain.ParseCalendarDate(input.PlannedStart)
	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(start.Year())+"&status=created",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	input := domain.VacationPeriodInput{
		PlannedStart: strings.TrimSpace(r.FormValue("planned_start")),
		PlannedEnd:   strings.TrimSpace(r.FormValue("planned_end")),
		Comment:      strings.TrimSpace(r.FormValue("comment")),
	}

	location := h.calendarLocation(session)
	today := time.Now().In(location)

	period, err := h.vacations.UpdatePlanned(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, periodID, input, today,
	)
	if err != nil {
		current, loadErr := h.store.VacationPeriod(
			r.Context(), session.ActiveCompanyID, periodID,
		)
		if loadErr != nil {
			http.NotFound(w, r)
			return
		}

		h.renderVacationEdit(
			w, r, session, http.StatusBadRequest, current,
			vacationErrorMessage(err), "",
		)
		return
	}

	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(period.Year)+"&status=updated",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	location := h.calendarLocation(session)
	today := time.Now().In(location)

	if err = h.vacations.DeletePlanned(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, periodID, today,
	); err != nil {
		h.renderVacations(w, r, session, http.StatusBadRequest, vacationErrorMessage(err))
		return
	}

	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+"&status=deleted",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationChangeRequest(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	input := domain.VacationChangeInput{
		ActualStart: strings.TrimSpace(r.FormValue("actual_start")),
		ActualEnd:   strings.TrimSpace(r.FormValue("actual_end")),
		Comment:     strings.TrimSpace(r.FormValue("comment")),
	}

	if err = h.vacations.RequestChange(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, periodID, input,
	); err != nil {
		h.vacationActionError(w, r, session, periodID, err)
		return
	}

	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+"&status=change_sent",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationCancelRequest(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	if err = h.vacations.RequestCancel(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, periodID, strings.TrimSpace(r.FormValue("comment")),
	); err != nil {
		h.vacationActionError(w, r, session, periodID, err)
		return
	}

	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+"&status=cancel_sent",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationConfirm(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	employee, err := h.vacationEmployee(r, session)
	if err != nil {
		http.Error(w, msgVacationNoEmployee, http.StatusForbidden)
		return
	}

	location := h.calendarLocation(session)
	today := time.Now().In(location)

	if err = h.vacations.Confirm(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		employee.EmployeeID, periodID, today,
	); err != nil {
		h.vacationActionError(w, r, session, periodID, err)
		return
	}

	http.Redirect(
		w, r,
		"/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+"&status=confirmed",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationActionError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	periodID int,
	err error,
) {
	current, loadErr := h.store.VacationPeriod(
		r.Context(), session.ActiveCompanyID, periodID,
	)
	if loadErr != nil {
		http.NotFound(w, r)
		return
	}

	h.renderVacationEdit(
		w, r, session, http.StatusBadRequest, current,
		vacationErrorMessage(err), "",
	)
}

func (h *Handler) vacationManagementPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderVacationManagement(w, r, session, http.StatusOK, "")
}

func (h *Handler) renderVacationManagement(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	message string,
) {
	location := h.calendarLocation(session)
	today := time.Now().In(location)
	year := h.vacationYearFromRequest(r)
	departmentID, _ := strconv.Atoi(r.URL.Query().Get("department"))

	settings, err := h.vacationSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load vacation settings: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	employees, err := h.store.VacationEmployees(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load vacation employees: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	periods, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, year, 0,
	)
	if err != nil {
		h.logger.Printf("load vacation periods: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	// A department manager sees only employees and periods of the departments
	// they supervise. Company admins and HR see the whole company.
	allowedEmployees := make(map[int]bool, len(employees))
	scopedEmployees := make([]domain.VacationEmployee, 0, len(employees))

	for _, employee := range employees {
		if !h.canManageVacationEmployee(
			r, session, session.ActiveCompanyID, employee.EmployeeID,
		) {
			continue
		}

		allowedEmployees[employee.EmployeeID] = true
		scopedEmployees = append(scopedEmployees, employee)
	}

	scopedPeriods := make([]domain.VacationPeriod, 0, len(periods))
	for _, period := range periods {
		if allowedEmployees[period.EmployeeID] {
			scopedPeriods = append(scopedPeriods, period)
		}
	}

	employees = scopedEmployees
	periods = scopedPeriods

	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for vacations: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	// Keep only departments represented in the visible scope, so a manager
	// cannot select another department from the filter dropdown.
	visibleDepartments := make(map[int]bool, len(employees))
	for _, employee := range employees {
		visibleDepartments[employee.DepartmentID] = true
	}
	scopedDepartments := make([]domain.Department, 0, len(departments))
	for _, department := range departments {
		if visibleDepartments[department.ID] {
			scopedDepartments = append(scopedDepartments, department)
		}
	}
	departments = scopedDepartments

	if departmentID > 0 {
		allowed := make(map[int]bool)
		filteredEmployees := make([]domain.VacationEmployee, 0, len(employees))

		for _, employee := range employees {
			if employee.DepartmentID == departmentID {
				allowed[employee.EmployeeID] = true
				filteredEmployees = append(filteredEmployees, employee)
			}
		}

		filteredPeriods := make([]domain.VacationPeriod, 0, len(periods))
		for _, period := range periods {
			if allowed[period.EmployeeID] {
				filteredPeriods = append(filteredPeriods, period)
			}
		}

		employees = filteredEmployees
		periods = filteredPeriods
	}

	management := service.BuildVacationManagementView(
		year, settings, today, employees, periods,
	)

	notice := vacationManagementNotice(r.URL.Query().Get("status"))
	if notice == "" && r.URL.Query().Get("saved") == "1" {
		notice = msgVacationSaved
	}

	page := Page{
		Title:                    "Управление отпусками",
		ActivePage:               "management",
		User:                     session.User,
		ActiveCompanyID:          session.ActiveCompanyID,
		CSRFToken:                h.csrfToken(r),
		CanManage:                h.canManage(session),
		CanManageAccounts:        h.canManageAccounts(session),
		VacationYear:             year,
		VacationYears:            service.VacationYears(today),
		VacationSettings:         settings,
		VacationManagement:       &management,
		VacationDepartments:      departments,
		VacationDepartmentFilter: departmentID,
		VacationCanManage:        true,
		VacationCanAdminDelete:   h.canAdminDeleteVacation(session),
		VacationPlanningOpen:     settings.PlanningOpen(year, today),
		VacationDeadlinePast:     settings.PlanningDeadlinePassed(year, today),
		Notice:                   notice,
		Error:                    message,
	}

	h.render(w, r, status, "vacation_management.html", page)
}

func (h *Handler) vacationFix(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	year := h.vacationYearFromRequest(r)
	ids := make([]int, 0, len(r.Form["period_ids"]))

	for _, raw := range r.Form["period_ids"] {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			continue
		}

		period, err := h.store.VacationPeriod(
			r.Context(), session.ActiveCompanyID, id,
		)
		if err != nil {
			continue
		}
		if !h.canManageVacationPeriod(r, session, period) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}

		ids = append(ids, id)
	}

	if len(ids) == 0 {
		http.Redirect(
			w, r,
			"/management/vacations?year="+strconv.Itoa(year)+"&status=fix_failed",
			http.StatusSeeOther,
		)
		return
	}

	if _, err := h.vacations.Fix(
		r.Context(), session.User.ID, session.ActiveCompanyID, ids,
	); err != nil {
		h.logger.Printf("fix vacation periods: %v", err)
		http.Redirect(
			w, r,
			"/management/vacations?year="+strconv.Itoa(year)+"&status=fix_failed",
			http.StatusSeeOther,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/vacations?year="+strconv.Itoa(year)+"&status=fixed",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationAdminDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canAdminDeleteVacation(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	period, err := h.store.VacationPeriod(
		r.Context(), session.ActiveCompanyID, periodID,
	)
	if errors.Is(err, repository.ErrVacationNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load vacation period for admin delete: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	status := "deleted_by_admin"
	if err = h.vacations.DeleteByAdmin(
		r.Context(), session.User.ID, session.ActiveCompanyID, periodID,
	); err != nil {
		h.logger.Printf("admin delete vacation period: %v", err)
		status = "delete_failed"
	}

	target := "/management/vacations?year=" + strconv.Itoa(period.Year)
	if departmentID, _ := strconv.Atoi(r.FormValue("department")); departmentID > 0 {
		target += "&department=" + strconv.Itoa(departmentID)
	}
	target += "&status=" + status

	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *Handler) vacationResolve(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	periodID, err := vacationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	period, err := h.store.VacationPeriod(
		r.Context(), session.ActiveCompanyID, periodID,
	)
	if errors.Is(err, repository.ErrVacationNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load vacation period: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}
	if !h.canManageVacationPeriod(r, session, period) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	approve := r.FormValue("decision") == "approve"

	if err = h.vacations.Resolve(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		periodID, approve, strings.TrimSpace(r.FormValue("comment")),
	); err != nil {
		h.logger.Printf("resolve vacation request: %v", err)
		http.Redirect(
			w, r,
			"/management/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+
				"&status=resolve_failed",
			http.StatusSeeOther,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+
			"&status=resolved",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationSettingsSave(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	openMonth, _ := strconv.Atoi(r.FormValue("planning_open_month"))
	deadlineMonth, _ := strconv.Atoi(r.FormValue("planning_deadline_month"))
	deadlineDay, _ := strconv.Atoi(r.FormValue("planning_deadline_day"))
	maxShift, _ := strconv.Atoi(r.FormValue("max_shift_days"))
	confirmDays, _ := strconv.Atoi(r.FormValue("confirm_days_before"))

	settings := domain.VacationSettings{
		CompanyID:             session.ActiveCompanyID,
		PlanningOpenMonth:     openMonth,
		PlanningDeadlineMonth: deadlineMonth,
		PlanningDeadlineDay:   deadlineDay,
		MaxShiftDays:          maxShift,
		ConfirmDaysBefore:     confirmDays,
	}

	if err := h.store.SaveVacationSettings(
		r.Context(), session.User.ID, settings,
	); err != nil {
		h.logger.Printf("save vacation settings: %v", err)
		http.Redirect(
			w, r,
			"/management/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+
				"&status=settings_failed",
			http.StatusSeeOther,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/vacations?year="+strconv.Itoa(h.vacationYearFromRequest(r))+
			"&status=settings_saved",
		http.StatusSeeOther,
	)
}

func (h *Handler) vacationImportPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderVacationImport(w, r, session, http.StatusOK, msgVacationImportTitle, "")
}

func (h *Handler) renderVacationImport(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, message string,
) {
	page := Page{
		Title:             title,
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		VacationYear:      h.vacationYearFromRequest(r),
		VacationYears:     service.VacationYears(time.Now()),
		VacationCanManage: true,
		Error:             message,
	}

	h.render(w, r, status, "vacation_import.html", page)
}

func (h *Handler) vacationImportUpload(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		var tooLarge *http.MaxBytesError

		if errors.As(err, &tooLarge) {
			h.renderVacationImport(
				w, r, session, http.StatusRequestEntityTooLarge,
				msgVacationImportTitle, msgVacationImportTooLarge,
			)
			return
		}

		h.renderVacationImport(
			w, r, session, http.StatusBadRequest,
			msgVacationImportTitle, msgVacationImportNoFile,
		)
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxImportFileSize+1))
	if err != nil {
		h.logger.Printf("read vacation import file: %v", err)
		h.renderVacationImport(
			w, r, session, http.StatusInternalServerError,
			msgVacationImportTitle, msgVacationImportFailed,
		)
		return
	}
	if len(data) > maxImportFileSize {
		h.renderVacationImport(
			w, r, session, http.StatusRequestEntityTooLarge,
			msgVacationImportTitle, msgVacationImportTooLarge,
		)
		return
	}

	rows, err := service.ParseVacationImportFile(header.Filename, data)
	if err != nil {
		var fileErr *service.ImportFileError
		message := msgVacationImportFailed

		if errors.As(err, &fileErr) {
			message = fileErr.Message
		} else {
			h.logger.Printf("parse vacation import: %v", err)
		}

		h.renderVacationImport(
			w, r, session, http.StatusBadRequest,
			msgVacationImportTitle, message,
		)
		return
	}

	report, err := h.vacations.ImportPlanned(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		importFileName(header.Filename), rows,
	)
	if err != nil {
		h.logger.Printf("apply vacation import: %v", err)
		h.renderVacationImport(
			w, r, session, http.StatusInternalServerError,
			msgVacationImportTitle, msgVacationImportFailed,
		)
		return
	}

	page := Page{
		Title:                "Результат импорта отпусков",
		ActivePage:           "management",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		VacationYear:         h.vacationYearFromRequest(r),
		VacationYears:        service.VacationYears(time.Now()),
		VacationCanManage:    true,
		VacationImportReport: &report,
		Notice:               msgVacationImportDone,
	}

	h.render(w, r, http.StatusOK, "vacation_import_report.html", page)
}

func (h *Handler) vacationExportCSV(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageVacations(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	year := h.vacationYearFromRequest(r)
	periods, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, year, 0,
	)
	if err != nil {
		h.logger.Printf("load vacations for export: %v", err)
		http.Error(w, "vacation error", http.StatusInternalServerError)
		return
	}

	rows := service.BuildVacationExport(periods)

	var buffer bytes.Buffer
	buffer.WriteString("\xEF\xBB\xBF")

	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	_ = writer.Write([]string{
		"Сотрудник", "Email", "Подразделение", "Должность",
		"План с", "План по", "Факт с", "Факт по", "Статус", "Подтверждён",
	})

	for _, row := range rows {
		_ = writer.Write([]string{
			row.Employee, row.Email, row.Department, row.Position,
			row.PlannedStart, row.PlannedEnd, row.ActualStart, row.ActualEnd,
			row.Status, row.Confirmed,
		})
	}
	writer.Flush()

	if err = writer.Error(); err != nil {
		h.logger.Printf("write vacation export: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	filename := "vacations-" + strconv.Itoa(year) + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buffer.Bytes())
}

func vacationErrorMessage(err error) string {
	switch {
	case errors.Is(err, service.ErrVacationWindowClosed):
		return msgVacationWindowClosed
	case errors.Is(err, service.ErrVacationShiftTooLarge):
		return msgVacationShiftTooLarge
	case errors.Is(err, service.ErrVacationConfirmWindow):
		return msgVacationConfirmClosed
	case errors.Is(err, repository.ErrVacationOverlap):
		return msgVacationOverlap
	case errors.Is(err, repository.ErrVacationInvalid):
		return msgVacationInvalidDates
	case errors.Is(err, repository.ErrVacationTransition):
		return msgVacationTransition
	case errors.Is(err, repository.ErrVacationEmployee):
		return msgVacationNoEmployee
	default:
		return msgVacationSaveFailed
	}
}

func vacationNotice(status string) string {
	switch status {
	case "created":
		return msgVacationSaved
	case "updated":
		return msgVacationUpdated
	case "deleted":
		return msgVacationDeleted
	case "change_sent":
		return msgVacationChangeSent
	case "cancel_sent":
		return msgVacationCancelSent
	case "confirmed":
		return msgVacationConfirmed
	default:
		return ""
	}
}

func vacationManagementNotice(status string) string {
	switch status {
	case "fixed":
		return msgVacationFixed
	case "deleted_by_admin":
		return msgVacationAdminDeleted
	case "delete_failed":
		return msgVacationSaveFailed
	case "fix_failed":
		return msgVacationFixFailed
	case "resolved":
		return msgVacationResolved
	case "resolve_failed":
		return msgVacationTransition
	case "settings_saved":
		return msgVacationSettingsSaved
	case "settings_failed":
		return msgVacationSettingsFailed
	default:
		return ""
	}
}
