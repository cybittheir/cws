package http

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const (
	msgDutyCreated      = "Дежурство добавлено."
	msgDutyUpdated      = "Дежурство изменено."
	msgDutyDeleted      = "Дежурство удалено."
	msgDutySaveFailed   = "Не удалось сохранить дежурство."
	msgDutyDeleteFailed = "Не удалось удалить дежурство."
)

func (h *Handler) canManageDuties(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}
	if session.Membership == nil || !session.Membership.Active {
		return false
	}

	return access.CanManageDuties(session.Membership.Role)
}

func (h *Handler) dutyScheduleAvailable(
	r *http.Request,
	session domain.SessionContext,
) bool {
	if !h.canManageDuties(session) || session.ActiveCompanyID <= 0 {
		return false
	}

	settings, err := h.store.CompanySettings(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load duty settings: %v", err)
		return false
	}

	return settings.DutiesEnabled
}

func (h *Handler) requireDutyManagement(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)
	if !h.canManageDuties(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}
	if session.ActiveCompanyID <= 0 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	settings, err := h.store.CompanySettings(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load duty settings: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return session, false
	}
	if !settings.DutiesEnabled {
		http.NotFound(w, r)
		return session, false
	}

	return session, true
}

type dutyManagementData struct {
	employees   []domain.VacationEmployee
	allowed     map[int]bool
	assignments []domain.DutyAssignment
	history     []domain.DutyHistoryEntry
}

func (h *Handler) dutyEmployeeScope(
	ctx context.Context,
	session domain.SessionContext,
	employees []domain.VacationEmployee,
) ([]domain.VacationEmployee, map[int]bool, error) {
	allowed := make(map[int]bool)
	role := domain.Role("")
	if session.Membership != nil {
		role = session.Membership.Role
	}

	if session.IsSystemAdmin || role == domain.RoleCompanyAdmin || role == domain.RoleHR {
		scoped := make([]domain.VacationEmployee, 0, len(employees))
		for _, employee := range employees {
			allowed[employee.EmployeeID] = true
			scoped = append(scoped, employee)
		}

		return scoped, allowed, nil
	}

	// A department manager manages only the employees of supervised
	// departments (and themselves, if they are an employee of the company).
	if role != domain.RoleDepartmentManager {
		return nil, allowed, nil
	}

	viewer, err := h.store.VacationEmployeeByUser(
		ctx, session.ActiveCompanyID, session.User.ID,
	)
	if errors.Is(err, repository.ErrVacationEmployee) {
		return nil, allowed, nil
	}
	if err != nil {
		return nil, allowed, err
	}

	scoped := make([]domain.VacationEmployee, 0, len(employees))
	for _, employee := range employees {
		if employee.EmployeeID == viewer.EmployeeID {
			allowed[employee.EmployeeID] = true
			scoped = append(scoped, employee)
			continue
		}

		ok, err := h.store.IsSupervisorOf(
			ctx, session.ActiveCompanyID, viewer.EmployeeID, employee.EmployeeID,
		)
		if err != nil {
			h.logger.Printf("check duty supervisor: %v", err)
			continue
		}
		if ok {
			allowed[employee.EmployeeID] = true
			scoped = append(scoped, employee)
		}
	}

	return scoped, allowed, nil
}

func (h *Handler) loadDutyManagementData(
	ctx context.Context,
	session domain.SessionContext,
) (dutyManagementData, error) {
	employees, err := h.store.VacationEmployees(ctx, session.ActiveCompanyID)
	if err != nil {
		return dutyManagementData{}, err
	}

	scopedEmployees, allowed, err := h.dutyEmployeeScope(ctx, session, employees)
	if err != nil {
		return dutyManagementData{}, err
	}

	allAssignments, err := h.store.DutyAssignmentsManagement(ctx, session.ActiveCompanyID)
	if err != nil {
		return dutyManagementData{}, err
	}
	assignments := make([]domain.DutyAssignment, 0, len(allAssignments))
	for _, assignment := range allAssignments {
		if allowed[assignment.EmployeeID] {
			assignments = append(assignments, assignment)
		}
	}

	allHistory, err := h.store.DutyHistory(ctx, session.ActiveCompanyID)
	if err != nil {
		return dutyManagementData{}, err
	}
	history := make([]domain.DutyHistoryEntry, 0, len(allHistory))
	for _, entry := range allHistory {
		if allowed[entry.EmployeeID] {
			history = append(history, entry)
		}
	}

	return dutyManagementData{
		employees:   scopedEmployees,
		allowed:     allowed,
		assignments: assignments,
		history:     history,
	}, nil
}

func dutyNotice(status string) string {
	switch status {
	case "created":
		return msgDutyCreated
	case "updated":
		return msgDutyUpdated
	case "deleted":
		return msgDutyDeleted
	default:
		return ""
	}
}

func (h *Handler) dutyAssignmentIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid duty assignment id")
	}

	return id, nil
}

func dutyInputFromForm(r *http.Request) (domain.DutyAssignmentInput, domain.DutyAssignment) {
	employeeID, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("employee_id")))
	input := domain.DutyAssignmentInput{
		EmployeeID: employeeID,
		DateStart:  strings.TrimSpace(r.FormValue("date_start")),
		DateEnd:    strings.TrimSpace(r.FormValue("date_end")),
		Note:       strings.TrimSpace(r.FormValue("note")),
	}

	form := domain.DutyAssignment{
		EmployeeID: input.EmployeeID,
		DateStart:  input.DateStart,
		DateEnd:    input.DateEnd,
		Note:       input.Note,
	}

	return input, form
}

func dutyInputMessage(err error) string {
	message := err.Error()

	switch {
	case strings.Contains(message, "employee is required"):
		return "Выберите сотрудника."
	case strings.Contains(message, "employee is not an active employee"):
		return "Выберите активного сотрудника компании."
	case strings.Contains(message, "invalid duty start date"):
		return "Укажите корректную дату начала дежурства."
	case strings.Contains(message, "invalid duty end date"):
		return "Укажите корректную дату окончания дежурства."
	case strings.Contains(message, "duty end date is before start date"):
		return "Дата окончания дежурства не может быть раньше даты начала."
	case strings.Contains(message, "duty note is too long"):
		return "Примечание — не более 200 символов."
	default:
		return msgDutySaveFailed
	}
}

func (h *Handler) dutyManagementPage(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDutyManagement(w, r)
	if !ok {
		return
	}

	today := domain.CalendarDateKey(time.Now().In(h.calendarLocation(session)))
	form := domain.DutyAssignment{DateStart: today, DateEnd: today}
	h.renderDutyManagement(
		w, r, session, http.StatusOK, 0, form, "",
		dutyNotice(r.URL.Query().Get("status")),
	)
}

func (h *Handler) dutyAssignmentEditPage(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDutyManagement(w, r)
	if !ok {
		return
	}

	id, err := h.dutyAssignmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	assignment, err := h.store.DutyAssignment(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrDutyAssignmentNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load duty assignment: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	data, err := h.loadDutyManagementData(r.Context(), session)
	if err != nil {
		h.logger.Printf("load duty management data: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}
	if !data.allowed[assignment.EmployeeID] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.writeDutyManagementPage(
		w, r, session, http.StatusOK, assignment.ID, assignment, "", "", data,
	)
}

func (h *Handler) dutyAssignmentCreate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDutyManagement(w, r)
	if !ok {
		return
	}

	input, form := dutyInputFromForm(r)
	data, err := h.loadDutyManagementData(r.Context(), session)
	if err != nil {
		h.logger.Printf("load duty management data: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	if input.EmployeeID > 0 && !data.allowed[input.EmployeeID] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if _, err := h.store.CreateDutyAssignment(
		r.Context(), session.User.ID, session.ActiveCompanyID, input,
	); err != nil {
		if errors.Is(err, repository.ErrDutyAssignmentInvalid) {
			h.writeDutyManagementPage(
				w, r, session, http.StatusBadRequest, 0, form, dutyInputMessage(err), "", data,
			)
			return
		}

		h.logger.Printf("create duty assignment: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/management/duties?status=created", http.StatusSeeOther)
}

func (h *Handler) dutyAssignmentUpdate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDutyManagement(w, r)
	if !ok {
		return
	}

	id, err := h.dutyAssignmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	current, err := h.store.DutyAssignment(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrDutyAssignmentNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load duty assignment: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	data, err := h.loadDutyManagementData(r.Context(), session)
	if err != nil {
		h.logger.Printf("load duty management data: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}
	if !data.allowed[current.EmployeeID] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	input, form := dutyInputFromForm(r)
	if input.EmployeeID > 0 && !data.allowed[input.EmployeeID] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if _, err := h.store.UpdateDutyAssignment(
		r.Context(), session.User.ID, session.ActiveCompanyID, id, input,
	); err != nil {
		switch {
		case errors.Is(err, repository.ErrDutyAssignmentInvalid):
			h.writeDutyManagementPage(
				w, r, session, http.StatusBadRequest, id, form, dutyInputMessage(err), "", data,
			)
		case errors.Is(err, repository.ErrDutyAssignmentNotFound):
			http.NotFound(w, r)
		default:
			h.logger.Printf("update duty assignment: %v", err)
			http.Error(w, "duty error", http.StatusInternalServerError)
		}
		return
	}

	http.Redirect(w, r, "/management/duties?status=updated", http.StatusSeeOther)
}

func (h *Handler) dutyAssignmentDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDutyManagement(w, r)
	if !ok {
		return
	}

	id, err := h.dutyAssignmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	current, err := h.store.DutyAssignment(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrDutyAssignmentNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load duty assignment: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	data, err := h.loadDutyManagementData(r.Context(), session)
	if err != nil {
		h.logger.Printf("load duty management data: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}
	if !data.allowed[current.EmployeeID] {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err := h.store.DeleteDutyAssignment(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
	); err != nil {
		if errors.Is(err, repository.ErrDutyAssignmentNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("delete duty assignment: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/management/duties?status=deleted", http.StatusSeeOther)
}

func (h *Handler) renderDutyManagement(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status, editingID int,
	form domain.DutyAssignment,
	message, notice string,
) {
	data, err := h.loadDutyManagementData(r.Context(), session)
	if err != nil {
		h.logger.Printf("load duty management data: %v", err)
		http.Error(w, "duty error", http.StatusInternalServerError)
		return
	}

	h.writeDutyManagementPage(
		w, r, session, status, editingID, form, message, notice, data,
	)
}

func (h *Handler) writeDutyManagementPage(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status, editingID int,
	form domain.DutyAssignment,
	message, notice string,
	data dutyManagementData,
) {
	h.render(w, r, status, "duty_management.html", Page{
		Title:             "График дежурств",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session) || session.IsSystemAdmin,
		CanManageAccounts: h.canManageAccounts(session),
		DutyCanManage:     true,
		DutyAssignments:   data.assignments,
		DutyHistory:       data.history,
		DutyEmployees:     data.employees,
		DutyForm:          form,
		DutyEditingID:     editingID,
		Notice:            notice,
		Error:             message,
	})
}
