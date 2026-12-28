package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func (h *Handler) canManageDepartments(session domain.SessionContext) bool {
	return session.Membership != nil &&
		session.Membership.Role == domain.RoleCompanyAdmin
}

func (h *Handler) requireDepartmentAdmin(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !h.canManageDepartments(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

func (h *Handler) departmentPage(
	r *http.Request,
	session domain.SessionContext,
	title string,
) Page {
	return Page{
		Title:                title,
		ActivePage:           "management",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		CanManageDepartments: true,
	}
}

func (h *Handler) departmentsList(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	h.renderDepartmentList(
		w, r, session, http.StatusOK,
		departmentNotice(r.URL.Query().Get("status")), "",
	)
}

func (h *Handler) renderDepartmentList(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	notice, message string,
) {
	departments, err := h.store.Departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list departments: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	page := h.departmentPage(r, session, msgDepartmentsTitle)
	page.Departments = departments
	page.Notice = notice
	page.Error = message

	h.render(w, r, status, "departments.html", page)
}

func (h *Handler) departmentNew(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	parentID, _ := strconv.Atoi(r.URL.Query().Get("parent"))
	if parentID < 0 {
		parentID = 0
	}

	h.renderDepartmentForm(
		w, r, session, http.StatusOK,
		msgDepartmentNewTitle,
		"/management/departments/new",
		msgDepartmentCreateSubmit,
		&domain.Department{ParentID: parentID},
		"",
	)
}

func (h *Handler) departmentCreate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd, message := departmentFromForm(r)
	department := &domain.Department{
		ParentID:       parentID,
		Name:           name,
		SortOrder:      sortOrder,
		DutyShiftStart: dutyShiftStart,
		DutyShiftEnd:   dutyShiftEnd,
	}

	renderForm := func(status int, message string) {
		h.renderDepartmentForm(
			w, r, session, status,
			msgDepartmentNewTitle,
			"/management/departments/new",
			msgDepartmentCreateSubmit,
			department,
			message,
		)
	}

	if message != "" {
		renderForm(http.StatusBadRequest, message)
		return
	}

	_, err := h.store.CreateDepartment(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd,
	)
	if err != nil {
		message, known := departmentUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("create department: %v", err)
			status = http.StatusInternalServerError
		}

		renderForm(status, message)
		return
	}

	http.Redirect(w, r, "/management/departments?status=created", http.StatusSeeOther)
}

func (h *Handler) departmentEdit(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	id, err := departmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	department, found, err := h.findDepartment(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find department: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	h.renderDepartmentForm(
		w, r, session, http.StatusOK,
		msgDepartmentEditTitle,
		departmentEditAction(id),
		msgDepartmentUpdateSubmit,
		&department,
		"",
	)
}

func (h *Handler) departmentUpdate(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	id, err := departmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	department, found, err := h.findDepartment(r, session.ActiveCompanyID, id)
	if err != nil {
		h.logger.Printf("find department: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}

	parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd, message := departmentFromForm(r)
	department.ParentID = parentID
	department.Name = name
	department.DutyShiftStart = dutyShiftStart
	department.DutyShiftEnd = dutyShiftEnd
	if sortOrder > 0 {
		department.SortOrder = sortOrder
	}

	renderForm := func(status int, message string) {
		h.renderDepartmentForm(
			w, r, session, status,
			msgDepartmentEditTitle,
			departmentEditAction(id),
			msgDepartmentUpdateSubmit,
			&department,
			message,
		)
	}

	if message != "" {
		renderForm(http.StatusBadRequest, message)
		return
	}

	err = h.store.UpdateDepartment(
		r.Context(), session.User.ID, session.ActiveCompanyID,
		id, parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd,
	)
	if err != nil {
		message, known := departmentUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("update department: %v", err)
			status = http.StatusInternalServerError
		}

		renderForm(status, message)
		return
	}

	http.Redirect(w, r, "/management/departments?status=updated", http.StatusSeeOther)
}

func (h *Handler) departmentDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	id, err := departmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	err = h.store.DeleteDepartment(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
	)
	if err != nil {
		message, known := departmentUserMessage(err)
		status := http.StatusConflict

		if !known {
			h.logger.Printf("delete department: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderDepartmentList(w, r, session, status, "", message)
		return
	}

	http.Redirect(w, r, "/management/departments?status=deleted", http.StatusSeeOther)
}

func (h *Handler) renderDepartmentForm(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, action, submit string,
	department *domain.Department,
	message string,
) {
	departments, err := h.store.Departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list departments: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	page := h.departmentPage(r, session, title)
	page.Departments = departmentParentOptions(departments, department)
	page.Department = department
	page.FormAction = action
	page.SubmitLabel = submit
	page.Error = message

	if department != nil && department.ID > 0 {
		headID, err := h.store.DepartmentHeadID(
			r.Context(), session.ActiveCompanyID, department.ID,
		)
		if err != nil {
			h.logger.Printf("department head: %v", err)
			http.Error(w, "departments error", http.StatusInternalServerError)
			return
		}

		accounts, err := h.store.Accounts(r.Context(), session.ActiveCompanyID)
		if err != nil {
			h.logger.Printf("list accounts: %v", err)
			http.Error(w, "departments error", http.StatusInternalServerError)
			return
		}

		for _, account := range accounts {
			if account.Active && account.EmployeeID > 0 {
				page.HeadCandidates = append(page.HeadCandidates, account)
			}
		}
		page.HeadEmployeeID = headID
	}

	h.render(w, r, status, "department_form.html", page)
}

func (h *Handler) findDepartment(
	r *http.Request,
	companyID, id int,
) (domain.Department, bool, error) {
	departments, err := h.store.Departments(r.Context(), companyID)
	if err != nil {
		return domain.Department{}, false, err
	}

	for _, department := range departments {
		if department.ID == id {
			return department, true, nil
		}
	}

	return domain.Department{}, false, nil
}

// departmentParentOptions hides the edited department and its descendants
// from the parent selector. The store validates the same rule on its own.
func departmentParentOptions(
	all []domain.Department,
	current *domain.Department,
) []domain.Department {
	if current == nil || current.ID == 0 {
		return all
	}

	var options []domain.Department

	for _, department := range all {
		if department.ID == current.ID ||
			strings.HasPrefix(department.Path, current.Path+" → ") {
			continue
		}

		options = append(options, department)
	}

	return options
}

func departmentFromForm(
	r *http.Request,
) (parentID int, name string, sortOrder int, dutyShiftStart, dutyShiftEnd, message string) {
	name = strings.TrimSpace(r.FormValue("name"))
	dutyShiftStart = strings.TrimSpace(r.FormValue("duty_shift_start"))
	dutyShiftEnd = strings.TrimSpace(r.FormValue("duty_shift_end"))

	if raw := strings.TrimSpace(r.FormValue("parent_id")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return 0, name, 0, dutyShiftStart, dutyShiftEnd, msgDepartmentInvalidParent
		}
		parentID = value
	}

	if raw := strings.TrimSpace(r.FormValue("sort_order")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			return parentID, name, 0, dutyShiftStart, dutyShiftEnd, msgDepartmentInvalidSort
		}
		sortOrder = value
	}

	if name == "" {
		return parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd, msgDepartmentNameInvalid
	}

	shift, err := domain.ParseDutyShift(dutyShiftStart, dutyShiftEnd)
	if err != nil {
		return parentID, name, sortOrder, dutyShiftStart, dutyShiftEnd, dutyShiftMessage(err)
	}

	return parentID, name, sortOrder, shift.Start, shift.End, ""
}

func dutyShiftMessage(err error) string {
	switch {
	case errors.Is(err, domain.ErrDutyShiftStartInvalid):
		return msgDepartmentDutyShiftStart
	case errors.Is(err, domain.ErrDutyShiftEndInvalid):
		return msgDepartmentDutyShiftEnd
	case errors.Is(err, domain.ErrDutyShiftEndWithoutStart):
		return msgDepartmentDutyShiftNoStart
	default:
		return msgDepartmentDutyShiftInvalid
	}
}

func departmentIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid department id")
	}

	return id, nil
}

func departmentEditAction(id int) string {
	return "/management/departments/" + strconv.Itoa(id) + "/edit"
}

func departmentNotice(status string) string {
	switch status {
	case "created":
		return msgDepartmentCreated
	case "updated":
		return msgDepartmentUpdated
	case "deleted":
		return msgDepartmentDeleted
	case "head_set":
		return msgDepartmentHeadSet
	default:
		return ""
	}
}

func departmentUserMessage(err error) (string, bool) {
	switch {
	case errors.Is(err, repository.ErrDepartmentNameInvalid):
		return msgDepartmentNameInvalid, true
	case errors.Is(err, repository.ErrDepartmentNameTaken):
		return msgDepartmentNameTaken, true
	case errors.Is(err, repository.ErrDepartmentInvalidParent):
		return msgDepartmentInvalidParent, true
	case errors.Is(err, repository.ErrDepartmentCycle):
		return msgDepartmentCycle, true
	case errors.Is(err, repository.ErrDepartmentNotFound):
		return msgDepartmentNotFound, true
	case errors.Is(err, repository.ErrDepartmentHasChildren):
		return msgDepartmentHasChildren, true
	case errors.Is(err, repository.ErrDepartmentHasEmployees):
		return msgDepartmentHasEmployees, true
	case errors.Is(err, repository.ErrDepartmentHeadInvalid):
		return msgDepartmentHeadInvalid, true
	case errors.Is(err, repository.ErrDepartmentDutyShift):
		return msgDepartmentDutyShiftInvalid, true
	default:
		return msgDepartmentSaveFailed, false
	}
}

func (h *Handler) departmentHeadSet(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireDepartmentAdmin(w, r)
	if !ok {
		return
	}

	id, err := departmentIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	employeeID, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("employee_id")))

	err = h.store.SetDepartmentHead(
		r.Context(), session.User.ID, session.ActiveCompanyID, id, employeeID,
	)
	if err != nil {
		message, known := departmentUserMessage(err)
		status := http.StatusConflict

		if !known {
			h.logger.Printf("set department head: %v", err)
			status = http.StatusInternalServerError
		}

		department, found, findErr := h.findDepartment(r, session.ActiveCompanyID, id)
		if findErr != nil || !found {
			http.NotFound(w, r)
			return
		}

		h.renderDepartmentForm(
			w, r, session, status,
			msgDepartmentEditTitle,
			departmentEditAction(id),
			msgDepartmentUpdateSubmit,
			&department,
			message,
		)
		return
	}

	http.Redirect(w, r, "/management/departments?status=head_set", http.StatusSeeOther)
}
