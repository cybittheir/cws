package http

import (
	"database/sql"
	"errors"
	"html/template"
	"net/http"
	"strconv"
	"strings"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

func (h *Handler) organizationAdmins(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	companyID, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	company, err := h.organizations.Get(r.Context(), companyID)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	notice := ""
	if r.URL.Query().Get("status") == "admin-removed" {
		notice = "Администратор снят, роль изменена."
	}

	h.render(w, http.StatusOK, "organization_admins.html", Page{
		Title:             "Администратор организации",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           &company,
		CompanyAdmins:     h.companyAdmins(r, companyID),
		RoleOptions:       removeRoleOptions(),
		CSRFToken:         h.csrfToken(r),
		IsSystemAdmin:     true,
		CanManage:         true,
		CanManageAccounts: h.canManageAccounts(session),
		Notice:            notice,
	})
}

func (h *Handler) organizationAssignAdmin(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	companyID, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	email := strings.TrimSpace(r.FormValue("email"))

	if email == "" {
		h.organizationAdminsError(
			w,
			r,
			session,
			companyID,
			"Укажите email существующего пользователя.",
		)
		return
	}

	err = h.store.AssignCompanyAdminByEmail(
		r.Context(),
		session.User.ID,
		companyID,
		email,
	)
	if err != nil {
		message := "Не удалось назначить администратора."

		switch {
		case errors.Is(err, repository.ErrUserNotFound):
			message = "Пользователь с таким email не найден."
		case errors.Is(err, sql.ErrNoRows):
			message = "Организация не найдена."
		}

		h.organizationAdminsError(w, r, session, companyID, message)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/organizations?status=admin-assigned",
		http.StatusSeeOther,
	)
}

func (h *Handler) organizationAdminsError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	companyID int,
	message string,
) {
	company, err := h.organizations.Get(r.Context(), companyID)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.render(w, http.StatusBadRequest, "organization_admins.html", Page{
		Title:             "Администратор организации",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           &company,
		CompanyAdmins:     h.companyAdmins(r, companyID),
		RoleOptions:       removeRoleOptions(),
		Error:             message,
		CSRFToken:         h.csrfToken(r),
		IsSystemAdmin:     true,
		CanManage:         true,
		CanManageAccounts: h.canManageAccounts(session),
	})
}

func (h *Handler) canManageOrganizations(session domain.SessionContext) bool {
	return access.CanManageOrganizations(
		session.IsSystemAdmin,
		session.Membership.Role,
	)
}

func (h *Handler) companyAdmins(r *http.Request, companyID int) []domain.User {
	admins, err := h.store.CompanyAdmins(r.Context(), companyID)
	if err != nil {
		h.logger.Printf("list company admins: %v", err)
		return nil
	}

	return admins
}

type RoleOption struct {
	Value string
	Label string
}

func removeRoleOptions() []RoleOption {
	return []RoleOption{
		{Value: string(domain.RoleEmployee), Label: "Сотрудник"},
		{Value: string(domain.RoleHR), Label: "HR"},
		{Value: string(domain.RoleDepartmentManager), Label: "Руководитель подразделения"},
	}
}

func (h *Handler) organizationAdminRemove(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	companyID, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	userID, err := strconv.Atoi(r.PathValue("userID"))
	if err != nil || userID <= 0 {
		http.NotFound(w, r)
		return
	}

	newRole := domain.Role(r.FormValue("role"))

	err = h.store.RemoveCompanyAdmin(r.Context(), session.User.ID, companyID, userID, newRole)
	if err != nil {
		message := "Не удалось снять администратора."

		switch {
		case errors.Is(err, repository.ErrLastCompanyAdmin):
			message = "Нельзя снять последнего администратора организации. Сначала назначьте другого."
		case errors.Is(err, repository.ErrNotCompanyAdmin):
			message = "Пользователь не является администратором этой организации."
		case errors.Is(err, repository.ErrInvalidNewRole):
			message = "Выберите допустимую роль."
		}

		h.organizationAdminsError(w, r, session, companyID, message)
		return
	}

	http.Redirect(
		w,
		r,
		"/management/organizations/"+strconv.Itoa(companyID)+"/admins?status=admin-removed",
		http.StatusSeeOther,
	)
}

var _ = template.HTMLEscapeString
var _ = service.ErrAccountForbidden
