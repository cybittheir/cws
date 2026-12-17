package http

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// employeeCard is available to every signed-in member of the company that
// owns the card. Personal fields are then filtered by the viewer's role and
// by the card owner's privacy settings in the directory.
func (h *Handler) employeeCard(
	w http.ResponseWriter,
	r *http.Request,
) {
	session := h.currentUser(r)

	employeeID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || employeeID <= 0 {
		http.NotFound(w, r)
		return
	}

	card, err := h.store.EmployeeCard(
		r.Context(),
		session.ActiveCompanyID,
		employeeID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.logger.Printf("load employee card: %v", err)
		http.Error(w, "employee card error", http.StatusInternalServerError)
		return
	}

	isSelf := session.User.ID > 0 && card.User.ID == session.User.ID
	canManage := h.canManageAccounts(session)

	// Colleagues only see cards that the owner keeps in the directory and
	// that belong to active employees.
	if !isSelf && !canManage &&
		(!card.Employee.ShowInDirectory || card.Employee.Status != "active") {
		http.NotFound(w, r)
		return
	}

	fullAccess := isSelf || canManage
	showPersonalEmail := fullAccess || card.Employee.ShowPersonalEmail
	showBirthday := fullAccess || card.User.ShowBirthday

	if !showPersonalEmail {
		card.User.PersonalEmail = ""
	}
	if !showBirthday {
		card.User.Birthday = ""
	}
	if !fullAccess {
		card.Employee.LastWorkDay = ""
	}

	h.render(w, r, http.StatusOK, "employeecard.html", Page{
		Title:                     "Карточка сотрудника",
		ActivePage:                "directory",
		EmployeeCard:              card,
		EmployeeCardPersonalEmail: showPersonalEmail && card.User.PersonalEmail != "",
		EmployeeCardBirthday:      showBirthday && card.User.Birthday != "",
		EmployeeCardLastWorkDay:   fullAccess && card.Employee.LastWorkDay != "",
		EmployeeCardDateHired:     fullAccess,
		EmployeeCardIsSelf:        isSelf,
		CanManage:                 h.canManage(session),
		CanManageAccounts:         canManage,
		VacationCanManage:         h.canManageVacations(session),
		MattermostEnabled:         h.cfg.MattermostEnabled(),
		MattermostBaseURL:         strings.TrimRight(h.cfg.Integrations.MattermostBaseURL, "/"),
	})
}

func (h *Handler) employeeLastWorkDaySave(
	w http.ResponseWriter,
	r *http.Request,
) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	employeeID, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || employeeID <= 0 {
		http.NotFound(w, r)
		return
	}

	lastWorkDay := r.FormValue("last_work_day")

	if lastWorkDay != "" {
		if _, err := time.Parse("2006-01-02", lastWorkDay); err != nil {
			http.Error(w, "неверная дата последнего рабочего дня", http.StatusBadRequest)
			return
		}
	}

	if err := h.store.UpdateEmployeeLastWorkDay(
		r.Context(),
		session.User.ID,
		session.ActiveCompanyID,
		employeeID,
		lastWorkDay,
	); err != nil {
		h.logger.Printf("update employee last work day: %v", err)
		http.Error(w, "employee card error", http.StatusInternalServerError)
		return
	}

	http.Redirect(
		w,
		r,
		"/directory/employees/"+strconv.Itoa(employeeID),
		http.StatusSeeOther,
	)
}

func (h *Handler) offboardingSheetTemplates(
	w http.ResponseWriter,
	r *http.Request,
) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	employeeID, err := strconv.Atoi(r.URL.Query().Get("employee_id"))
	if err != nil || employeeID <= 0 {
		http.Redirect(w, r, "/directory", http.StatusSeeOther)
		return
	}

	employee, err := h.offboardingSheetEmployee(
		r.Context(),
		session.ActiveCompanyID,
		employeeID,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	templates, err := h.offboardingTemplates.List(
		r.Context(),
		session,
	)
	if err != nil {
		h.offboardingTemplateError(w, err)
		return
	}

	h.render(w, r, http.StatusOK, "offboardingsheettemplates.html", Page{
		Title:                    "Выбор offboarding-шаблона",
		ActivePage:               "management",
		OffboardingSheetEmployee: employee,
		OffboardingTemplates:     templates,
		CSRFToken:                h.csrfToken(r),
	})
}
