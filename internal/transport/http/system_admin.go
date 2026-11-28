package http

import (
	"crypto/rand"
	"database/sql"
	"errors"
	"math/big"
	"net/http"
	"net/mail"
	"strconv"
	"strings"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"

	"golang.org/x/crypto/bcrypt"
)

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

	notice := ""
	switch r.URL.Query().Get("status") {
	case "created":
		notice = "Организация создана. Назначьте существующего пользователя или создайте нового администратора."
	case "admin-removed":
		notice = "Администратор снят, роль изменена."
	}

	h.renderOrganizationAdmins(w, r, session, http.StatusOK, companyID, notice, "", "")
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
			w, r, session, companyID,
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

func (h *Handler) organizationAdminCreate(w http.ResponseWriter, r *http.Request) {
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
	firstName := strings.TrimSpace(r.FormValue("first_name"))
	lastName := strings.TrimSpace(r.FormValue("last_name"))

	if email == "" || firstName == "" || lastName == "" {
		h.organizationAdminsError(w, r, session, companyID, "Укажите email, имя и фамилию.")
		return
	}

	if addr, err := mail.ParseAddress(email); err != nil || addr.Address != email {
		h.organizationAdminsError(w, r, session, companyID, "Некорректный email.")
		return
	}

	password, err := generateTemporaryPassword()
	if err != nil {
		h.logger.Printf("generate temporary password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Printf("hash temporary password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	_, err = h.store.CreateCompanyAdminUser(
		r.Context(),
		session.User.ID,
		companyID,
		email,
		firstName,
		lastName,
		string(hash),
	)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrEmailTaken):
			h.organizationAdminsError(
				w, r, session, companyID,
				"Пользователь с таким email уже существует. Назначьте его через форму «Назначить администратора».",
			)
		case errors.Is(err, sql.ErrNoRows):
			http.NotFound(w, r)
		default:
			h.logger.Printf("create company admin user: %v", err)
			h.organizationAdminsError(w, r, session, companyID, "Не удалось создать пользователя.")
		}
		return
	}

	h.renderOrganizationAdmins(
		w, r, session, http.StatusOK, companyID,
		"Пользователь создан и назначен администратором организации. Временный пароль показывается один раз.",
		"",
		password,
	)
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

func (h *Handler) organizationAdminResetPassword(w http.ResponseWriter, r *http.Request) {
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

	password, err := generateTemporaryPassword()
	if err != nil {
		h.logger.Printf("generate temporary password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		h.logger.Printf("hash temporary password: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	err = h.store.ResetCompanyAdminPassword(
		r.Context(), session.User.ID, companyID, userID, string(hash),
	)
	if err != nil {
		message := "Не удалось сбросить пароль."

		if errors.Is(err, repository.ErrNotCompanyAdmin) {
			message = "Пользователь не является администратором этой организации."
		} else {
			h.logger.Printf("reset company admin password: %v", err)
		}

		h.organizationAdminsError(w, r, session, companyID, message)
		return
	}

	h.renderOrganizationAdmins(
		w, r, session, http.StatusOK, companyID,
		"Пароль администратора сброшен, его активные сессии завершены. Временный пароль показывается один раз.",
		"",
		password,
	)
}

func (h *Handler) organizationAdminsError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	companyID int,
	message string,
) {
	h.renderOrganizationAdmins(w, r, session, http.StatusBadRequest, companyID, "", message, "")
}

func (h *Handler) renderOrganizationAdmins(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	companyID int,
	notice, message, temporaryPassword string,
) {
	company, err := h.organizations.Get(r.Context(), companyID)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	if temporaryPassword != "" {
		w.Header().Set("Cache-Control", "no-store")
	}

	h.render(w, status, "organization_admins.html", Page{
		Title:             "Администратор организации",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           &company,
		CompanyAdmins:     h.companyAdmins(r, companyID),
		RoleOptions:       removeRoleOptions(),
		Notice:            notice,
		Error:             message,
		TemporaryPassword: temporaryPassword,
		CSRFToken:         h.csrfToken(r),
		IsSystemAdmin:     true,
		CanManage:         true,
		CanManageAccounts: h.canManageAccounts(session),
	})
}

func (h *Handler) companyAdmins(r *http.Request, companyID int) []domain.User {
	admins, err := h.store.CompanyAdmins(r.Context(), companyID)
	if err != nil {
		h.logger.Printf("list company admins: %v", err)
		return nil
	}

	return admins
}

func (h *Handler) canManageOrganizations(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}

	if session.Membership == nil {
		return false
	}

	return access.CanManageOrganizations(false, session.Membership.Role)
}

const temporaryPasswordAlphabet = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func generateTemporaryPassword() (string, error) {
	const length = 16

	limit := big.NewInt(int64(len(temporaryPasswordAlphabet)))
	result := make([]byte, length)

	for i := range result {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", err
		}
		result[i] = temporaryPasswordAlphabet[n.Int64()]
	}

	return string(result), nil
}
