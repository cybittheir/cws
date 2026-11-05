package http

import (
	"context"
	"corporate-workspace/internal/access"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	sqlstore "corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed web/templates/*.html web/static/*
var assets embed.FS

type Handler struct {
	cfg           config.Config
	logger        *log.Logger
	t             *template.Template
	store         repository.Store
	dir           *service.DirectoryService
	accounts      *service.AccountService
	organizations *service.OrganizationService
}

type Page struct {
	Title             string
	User              domain.User
	Employees         []domain.Employee
	Departments       []domain.Department
	Accounts          []domain.Account
	Account           *domain.Account
	Companies         []domain.Company
	Company           *domain.Company
	AvailableRoles    []domain.Role
	Total, Cities     int
	Employee          *domain.Employee
	Error             string
	Notice            string
	Query             string
	FormAction        string
	SubmitLabel       string
	TemporaryPassword string
	CSRFToken         string
	CanManageAccounts bool
	CanManage         bool
	MattermostEnabled bool
	MattermostBaseURL string
}

type userKey struct{}

type csrfKey struct{}

func NewHandler(c config.Config, l *log.Logger, s repository.Store, d *service.DirectoryService) (http.Handler, error) {
	t, err := template.ParseFS(assets, "web/templates/*.html")
	if err != nil {
		return nil, err
	}

	h := &Handler{
		cfg:           c,
		logger:        l,
		t:             t,
		store:         s,
		dir:           d,
		accounts:      service.NewAccountService(s),
		organizations: service.NewOrganizationService(s),
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /", h.home)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /logout", h.logout)

	mux.HandleFunc("GET /directory", h.auth(h.directory))
	mux.HandleFunc("POST /switch-company", h.auth(h.csrf(h.switchCompany)))
	mux.HandleFunc("GET /profile", h.auth(h.profile))
	mux.HandleFunc("GET /profile/edit", h.auth(h.edit))
	mux.HandleFunc("POST /profile/edit", h.auth(h.csrf(h.update)))

	mux.HandleFunc("GET /accounts", h.auth(h.accountsList))
	mux.HandleFunc("GET /accounts/new", h.auth(h.accountNew))
	mux.HandleFunc("GET /accounts/{id}/edit", h.auth(h.accountEdit))
	mux.HandleFunc("POST /accounts/new", h.auth(h.csrf(h.accountCreate)))
	mux.HandleFunc("GET /accounts/link", h.auth(h.accountLinkNew))
	mux.HandleFunc("POST /accounts/link", h.auth(h.csrf(h.accountLink)))
	mux.HandleFunc("POST /accounts/{id}/edit", h.auth(h.csrf(h.accountUpdate)))
	mux.HandleFunc("POST /accounts/{id}/reset-password", h.auth(h.csrf(h.accountResetPassword)))
	mux.HandleFunc("POST /accounts/{id}/deactivate", h.auth(h.csrf(h.accountDeactivate)))

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /management", h.auth(h.management))

	mux.HandleFunc("GET /management/organizations", h.auth(h.organizationsList))
	mux.HandleFunc("GET /management/organizations/new", h.auth(h.organizationNew))
	mux.HandleFunc("POST /management/organizations/new", h.auth(h.csrf(h.organizationCreate)))
	mux.HandleFunc("GET /management/organizations/{id}/edit", h.auth(h.organizationEdit))
	mux.HandleFunc("POST /management/organizations/{id}/edit", h.auth(h.csrf(h.organizationUpdate)))

	staticFS, err := fs.Sub(assets, "web/static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	return h.log(mux), nil
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/directory", http.StatusFound)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"version": h.cfg.App.Version,
	})
}

func (h *Handler) loginPage(w http.ResponseWriter, _ *http.Request) {
	h.render(w, http.StatusOK, "login.html", Page{Title: "Вход"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")

	u, err := h.store.Authenticate(r.Context(), email, password)
	if err != nil {
		h.render(w, http.StatusUnauthorized, "login.html", Page{
			Title: "Вход",
			Error: "Неверный email или пароль.",
		})
		return
	}

	if err := h.store.DeleteExpiredSessions(r.Context()); err != nil {
		h.logger.Printf("delete expired sessions: %v", err)
	}

	token, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	csrfToken, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	ttl := time.Duration(h.cfg.Security.SessionTTLSeconds) * time.Second
	if err := h.store.CreateSession(r.Context(), u.ID, u.ActiveCompanyID, token, csrfToken, ttl); err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   h.cfg.Security.SessionTTLSeconds,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("cw_session"); err == nil {
		_ = h.store.DeleteSession(r.Context(), c.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("cw_session")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		u, err := h.store.Session(r.Context(), c.Value)
		if err != nil {
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		csrfToken, err := h.store.CSRFToken(r.Context(), c.Value)
		if err != nil {
			h.logger.Printf("load csrf token: %v", err)
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}

		ctx := context.WithValue(r.Context(), userKey{}, u)
		ctx = context.WithValue(ctx, csrfKey{}, csrfToken)
		next(w, r.WithContext(ctx))
	}
}

func (h *Handler) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected, ok := r.Context().Value(csrfKey{}).(string)
		if !ok || expected == "" {
			http.Error(w, msgCSRFTokenMissing, http.StatusForbidden)
			return
		}

		submitted := r.FormValue("csrf_token")
		if submitted == "" || subtle.ConstantTimeCompare([]byte(submitted), []byte(expected)) != 1 {
			http.Error(w, msgCSRFTokenInvalid, http.StatusForbidden)
			return
		}

		next(w, r)
	}
}

func (h *Handler) csrfToken(r *http.Request) string {
	token, _ := r.Context().Value(csrfKey{}).(string)
	return token
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Security.CookieSecure,
	})
}

func (h *Handler) directory(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))

	employees, departments, total, cities, err := h.dir.List(r.Context(), u.ActiveCompanyID, query)
	if err != nil {
		h.logger.Printf("load directory: %v", err)
		http.Error(w, "directory error", http.StatusInternalServerError)
		return
	}

	h.render(w, http.StatusOK, "directory.html", Page{
		Title:             msgDirectoryTitle,
		User:              u,
		Employees:         employees,
		Departments:       departments,
		Total:             total,
		Cities:            cities,
		Query:             query,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(u),
		CanManageAccounts: h.canManageAccounts(u),
		MattermostEnabled: h.cfg.MattermostEnabled(),
		MattermostBaseURL: strings.TrimRight(h.cfg.Integrations.MattermostBaseURL, "/"),
	})
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	employee, err := h.dir.Employee(r.Context(), u.ActiveCompanyID, u.ID)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = msgContactsSaved
	}

	h.render(w, http.StatusOK, "profile.html", Page{
		Title:             msgProfileTitle,
		User:              u,
		Employee:          &employee,
		Notice:            notice,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(u),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) edit(w http.ResponseWriter, r *http.Request) {
	h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, "")
}

func (h *Handler) profileTemplate(w http.ResponseWriter, r *http.Request, name, title, message string) {
	u := h.currentUser(r)

	employee, err := h.dir.Employee(r.Context(), u.ActiveCompanyID, u.ID)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	h.render(w, http.StatusOK, name, Page{
		Title:             title,
		User:              u,
		Employee:          &employee,
		Error:             message,
		CSRFToken:         h.csrfToken(r),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	version, err := strconv.Atoi(r.FormValue("version"))
	if err != nil || version < 1 {
		h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, msgInvalidContactVersion)
		return
	}

	update := repository.ContactUpdate{
		MobilePhone:        strings.TrimSpace(r.FormValue("mobile_phone")),
		PersonalEmail:      strings.TrimSpace(r.FormValue("personal_email")),
		ShowPersonalEmail:  r.FormValue("show_personal_email") != "",
		TelegramUsername:   strings.TrimSpace(r.FormValue("telegram_username")),
		MattermostUsername: strings.TrimSpace(r.FormValue("mattermost_username")),
		Version:            version,
	}

	if !h.cfg.MattermostEnabled() && update.MattermostUsername != "" {
		h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, msgMattermostDisabled)
		return
	}

	if message := validateContactUpdate(update); message != "" {
		h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, message)
		return
	}

	_, err = h.dir.Update(r.Context(), u.ID, u.ActiveCompanyID, u.ID, update)
	if err != nil {
		h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, msgContactsSaveFailed)
		return
	}

	http.Redirect(w, r, "/profile?saved=1", http.StatusSeeOther)
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	id, err := strconv.Atoi(r.FormValue("company_id"))
	if err != nil || id < 1 {
		http.Error(w, "invalid company", http.StatusBadRequest)
		return
	}

	if err := h.store.SetActiveCompany(r.Context(), u.ID, id); err != nil {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	cookie, err := r.Cookie("cw_session")
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	if err := h.store.UpdateSessionCompany(r.Context(), cookie.Value, id); err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) accountsList(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	notice := ""
	if r.URL.Query().Get("linked") == "1" {
		notice = msgAccountLinked
	}

	accounts, err := h.accounts.List(r.Context(), u)
	if err != nil {
		h.accountError(w, err)
		return
	}

	h.render(w, http.StatusOK, "accounts.html", Page{
		Title:             msgAccountsTitle,
		User:              u,
		Accounts:          accounts,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(u),
		CanManageAccounts: true,
		Notice:            notice,
	})
}

func (h *Handler) management(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	if !h.canManage(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.render(w, http.StatusOK, "management.html", Page{
		Title:             msgManagementTitle,
		User:              u,
		CSRFToken:         h.csrfToken(r),
		CanManage:         true,
		CanManageAccounts: h.canManageAccounts(u),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) accountNew(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)
	if !h.canManageAccounts(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	departments, err := h.departments(r.Context(), u.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	account := &domain.Account{Active: true, Role: domain.RoleEmployee}
	h.render(w, http.StatusOK, "account_form.html", Page{
		Title:             msgAccountNewTitle,
		User:              u,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(u),
		FormAction:        "/accounts/new",
		SubmitLabel:       msgAccountCreateSubmit,
		CSRFToken:         h.csrfToken(r),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) accountLinkNew(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)
	if !h.canManageAccounts(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	departments, err := h.departments(r.Context(), u.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account link form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	account := &domain.Account{Active: true, Role: domain.RoleEmployee}
	h.render(w, http.StatusOK, "account_link.html", Page{
		Title:             msgAccountLinkTitle,
		User:              u,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(u),
		FormAction:        "/accounts/link",
		SubmitLabel:       msgAccountLinkSubmit,
		CSRFToken:         h.csrfToken(r),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) accountLink(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(w, r, u, nil, err.Error(), "/accounts/link", msgAccountLinkSubmit)
		return
	}

	if !h.cfg.MattermostEnabled() && input.MattermostUsername != "" {
		h.accountFormError(w, r, u, nil, msgMattermostDisabled, "/accounts/link", msgAccountLinkSubmit)
		return
	}

	if _, err := h.accounts.Link(r.Context(), u, input); err != nil {
		//		h.accountFormError(w, r, u, nil, accountUserMessage(err), "/accounts/link", msgAccountLinkSubmit)
		h.accountFormError(w, r, u, nil, err.Error(), "/accounts/link", msgAccountLinkSubmit)
		return
	}

	http.Redirect(w, r, "/accounts?linked=1", http.StatusSeeOther)
}

func (h *Handler) accountEdit(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	account, err := h.accounts.Get(r.Context(), u, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	departments, err := h.departments(r.Context(), u.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	notice := ""
	if r.URL.Query().Get("updated") == "1" {
		notice = msgAccountUpdated
	}

	h.render(w, http.StatusOK, "account_form.html", Page{
		Title:             msgAccountEditTitle,
		User:              u,
		Account:           &account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(u),
		FormAction:        "/accounts/" + strconv.Itoa(targetUserID) + "/edit",
		SubmitLabel:       msgAccountUpdateSubmit,
		Notice:            notice,
		CSRFToken:         h.csrfToken(r),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) accountCreate(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(w, r, u, nil, err.Error(), "/accounts/new", msgAccountCreateSubmit)
		return
	}

	if !h.cfg.MattermostEnabled() && input.MattermostUsername != "" {
		h.accountFormError(w, r, u, nil, msgMattermostDisabled, "/accounts/new", msgAccountCreateSubmit)
		return
	}

	account, temporaryPassword, err := h.accounts.Create(r.Context(), u, input)
	if err != nil {
		h.accountFormError(w, r, u, nil, accountUserMessage(err), "/accounts/new", msgAccountCreateSubmit)
		return
	}

	h.render(w, http.StatusOK, "account_password.html", Page{
		Title:             msgAccountCreatedTitle,
		User:              u,
		Account:           &account,
		Notice:            msgAccountCreated,
		TemporaryPassword: temporaryPassword,
		CSRFToken:         h.csrfToken(r),
	})
}

func (h *Handler) accountUpdate(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(w, r, u, &targetUserID, err.Error(), "/accounts/"+strconv.Itoa(targetUserID)+"/edit", msgAccountUpdateSubmit)
		return
	}

	if !h.cfg.MattermostEnabled() && input.MattermostUsername != "" {
		h.accountFormError(
			w, r, u, &targetUserID,
			msgMattermostDisabled,
			"/accounts/"+strconv.Itoa(targetUserID)+"/edit",
			msgAccountUpdateSubmit,
		)
		return
	}

	if _, err := h.accounts.Update(r.Context(), u, targetUserID, input); err != nil {
		h.accountFormError(w, r, u, &targetUserID, accountUserMessage(err), "/accounts/"+strconv.Itoa(targetUserID)+"/edit", msgAccountUpdateSubmit)
		return
	}

	http.Redirect(w, r, "/accounts/"+strconv.Itoa(targetUserID)+"/edit?updated=1", http.StatusSeeOther)
}

func (h *Handler) accountResetPassword(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	temporaryPassword, err := h.accounts.ResetPassword(r.Context(), u, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	account, err := h.accounts.Get(r.Context(), u, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	h.render(w, http.StatusOK, "account_password.html", Page{
		Title:             msgPasswordResetTitle,
		User:              u,
		Account:           &account,
		Notice:            msgPasswordReset,
		TemporaryPassword: temporaryPassword,
		CSRFToken:         h.csrfToken(r),
	})
}

func (h *Handler) accountDeactivate(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := h.accounts.Deactivate(r.Context(), u, targetUserID); err != nil {
		h.accountError(w, err)
		return
	}

	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (h *Handler) departments(ctx context.Context, companyID int) ([]domain.Department, error) {
	_, departments, _, _, err := h.dir.List(ctx, companyID, "")
	return departments, err
}

func (h *Handler) canManageAccounts(u domain.User) bool {
	for _, membership := range u.Memberships {
		if membership.CompanyID == u.ActiveCompanyID && membership.Active {
			return access.CanViewAccounts(membership.Role)
		}
	}
	return false
}

func (h *Handler) canManage(u domain.User) bool {
	return h.canManageAccounts(u)
}

func (h *Handler) availableRoles(u domain.User) []domain.Role {
	var actorRole domain.Role
	for _, membership := range u.Memberships {
		if membership.CompanyID == u.ActiveCompanyID && membership.Active {
			actorRole = membership.Role
			break
		}
	}

	candidates := []domain.Role{
		domain.RoleSystemAdmin,
		domain.RoleCompanyAdmin,
		domain.RoleHR,
		domain.RoleDepartmentManager,
		domain.RoleEmployee,
	}

	var roles []domain.Role
	for _, candidate := range candidates {
		if access.CanAssignRole(actorRole, candidate) {
			roles = append(roles, candidate)
		}
	}
	return roles
}

func accountIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		return 0, errors.New("invalid account id")
	}
	return id, nil
}

func accountInputFromForm(r *http.Request) (domain.AccountInput, error) {
	departmentID, err := strconv.Atoi(r.FormValue("department_id"))
	if err != nil || departmentID < 0 {
		return domain.AccountInput{}, errors.New(msgInvalidDepartment)
	}

	return domain.AccountInput{
		Email:              strings.TrimSpace(r.FormValue("email")),
		FirstName:          strings.TrimSpace(r.FormValue("first_name")),
		LastName:           strings.TrimSpace(r.FormValue("last_name")),
		MiddleName:         strings.TrimSpace(r.FormValue("middle_name")),
		Position:           strings.TrimSpace(r.FormValue("position")),
		City:               strings.TrimSpace(r.FormValue("city")),
		WorkEmail:          strings.TrimSpace(r.FormValue("work_email")),
		InternalPhone:      strings.TrimSpace(r.FormValue("internal_phone")),
		MobilePhone:        strings.TrimSpace(r.FormValue("mobile_phone")),
		PersonalEmail:      strings.TrimSpace(r.FormValue("personal_email")),
		ShowPersonalEmail:  r.FormValue("show_personal_email") != "",
		TelegramUsername:   strings.TrimSpace(r.FormValue("telegram_username")),
		MattermostUsername: strings.TrimSpace(r.FormValue("mattermost_username")),
		DepartmentID:       departmentID,
		Role:               domain.Role(r.FormValue("role")),
		Active:             r.FormValue("active") != "",
	}, nil
}

func (h *Handler) accountFormError(
	w http.ResponseWriter,
	r *http.Request,
	u domain.User,
	targetUserID *int,
	message, action, submitLabel string,
) {
	departments, err := h.departments(r.Context(), u.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form error: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	var account *domain.Account
	if targetUserID != nil {
		loaded, err := h.accounts.Get(r.Context(), u, *targetUserID)
		if err == nil {
			account = &loaded
		}
	}
	if account == nil {
		account = &domain.Account{Active: true, Role: domain.RoleEmployee}
	}

	h.render(w, http.StatusBadRequest, "account_form.html", Page{
		Title:             "Учётная запись",
		User:              u,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(u),
		FormAction:        action,
		SubmitLabel:       submitLabel,
		Error:             message,
		CSRFToken:         h.csrfToken(r),
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) accountError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, nil)
		return
	}
	h.logger.Printf("account handler: %v", err)
	http.Error(w, "account error", http.StatusInternalServerError)
}

func (h *Handler) currentUser(r *http.Request) domain.User {
	return r.Context().Value(userKey{}).(domain.User)
}

func (h *Handler) render(w http.ResponseWriter, status int, name string, p Page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	if err := h.t.ExecuteTemplate(w, name, p); err != nil {
		h.logger.Printf("template: %v", err)
	}
}

func (h *Handler) log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		h.logger.Printf("%s %s %s", r.Method, r.URL.Path, time.Since(started).Round(time.Millisecond))
	})
}

func validateContactUpdate(update repository.ContactUpdate) string {
	if update.PersonalEmail != "" {
		if _, err := mail.ParseAddress(update.PersonalEmail); err != nil {
			return msgInvalidPersonalEmail
		}
	}

	if err := validateMessengerUsername(update.TelegramUsername); err != nil {
		return msgInvalidTelegramUsername
	}
	if err := validateMessengerUsername(update.MattermostUsername); err != nil {
		return msgInvalidMattermostUsername
	}

	return ""
}

func validateExternalURL(raw string, telegram bool) error {
	if raw == "" {
		return nil
	}

	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return err
	}

	if telegram {
		if parsed.Scheme == "tg" {
			return nil
		}
		if parsed.Scheme == "https" && strings.EqualFold(parsed.Host, "t.me") {
			return nil
		}
		return errors.New("unsupported telegram URL")
	}

	if parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("mattermost URL must be HTTPS")
	}

	return nil
}

func validateMessengerUsername(value string) error {
	if value == "" {
		return nil
	}

	if strings.HasPrefix(value, "@") {
		return errors.New("username must not start with @")
	}
	if strings.ContainsAny(value, " \t\r\n/") {
		return errors.New("username must not contain whitespace or slash")
	}
	if len(value) < 2 || len(value) > 64 {
		return errors.New("username length must be between 2 and 64 characters")
	}

	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return errors.New("username contains unsupported character")
		}
	}

	return nil
}

func (h *Handler) organizationsList(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	if !h.canManage(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	notice := ""
	switch r.URL.Query().Get("status") {
	case "created":
		notice = msgOrganizationCreated
	case "updated":
		notice = msgOrganizationUpdated
	}

	companies, err := h.organizations.List(r.Context())
	if err != nil {
		h.logger.Printf("list organizations: %v", err)
		http.Error(w, "organizations error", http.StatusInternalServerError)
		return
	}

	h.render(w, http.StatusOK, "organizations.html", Page{
		Title:             msgOrganizationsTitle,
		User:              u,
		Companies:         companies,
		CSRFToken:         h.csrfToken(r),
		CanManage:         true,
		CanManageAccounts: h.canManageAccounts(u),
		MattermostEnabled: h.cfg.MattermostEnabled(),
		Notice:            notice,
	})
}

func (h *Handler) organizationNew(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	if !h.canManage(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.render(w, http.StatusOK, "organization_form.html", Page{
		Title:             msgOrganizationNewTitle,
		User:              u,
		Company:           &domain.Company{TimeZone: "UTC", DefaultTheme: "mist"},
		FormAction:        "/management/organizations/new",
		SubmitLabel:       msgOrganizationCreateSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManage:         true,
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) organizationCreate(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	if !h.canManage(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	company := organizationFromForm(r)
	company, err := h.organizations.Create(r.Context(), u.ID, company)
	if err != nil {
		h.organizationFormError(w, r, u, &company, err.Error(), "/management/organizations/new", msgOrganizationCreateSubmit)
		return
	}

	if err := h.store.SetActiveCompany(r.Context(), u.ID, company.ID); err != nil {
		h.logger.Printf("set active company after creation: %v", err)
		http.Error(w, "organization created, but switching failed", http.StatusInternalServerError)
		return
	}

	cookie, err := r.Cookie("cw_session")
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	if err := h.store.UpdateSessionCompany(r.Context(), cookie.Value, company.ID); err != nil {
		h.logger.Printf("update session company after creation: %v", err)
		http.Error(w, "organization created, but session update failed", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, "/management/organizations?status=created", http.StatusSeeOther)

}

func (h *Handler) organizationEdit(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	company, err := h.organizations.Get(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.render(w, http.StatusOK, "organization_form.html", Page{
		Title:             msgOrganizationEditTitle,
		User:              u,
		Company:           &company,
		FormAction:        "/management/organizations/" + strconv.Itoa(id) + "/edit",
		SubmitLabel:       msgOrganizationUpdateSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManage:         true,
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) organizationUpdate(w http.ResponseWriter, r *http.Request) {
	u := h.currentUser(r)

	if !h.canManage(u) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	company := organizationFromForm(r)
	company.ID = id

	if err := h.organizations.Update(r.Context(), company); err != nil {
		h.organizationFormError(
			w, r, u, &company,
			err.Error(),
			"/management/organizations/"+strconv.Itoa(id)+"/edit",
			msgOrganizationUpdateSubmit,
		)
		return
	}

	http.Redirect(w, r, "/management/organizations?status=updated", http.StatusSeeOther)
}

func organizationFromForm(r *http.Request) domain.Company {
	return domain.Company{
		Name:         r.FormValue("name"),
		LogoText:     r.FormValue("logo_text"),
		TimeZone:     r.FormValue("time_zone"),
		DefaultTheme: r.FormValue("default_theme"),
	}
}

func organizationIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		return 0, errors.New("invalid organization id")
	}
	return id, nil
}

func (h *Handler) organizationFormError(
	w http.ResponseWriter,
	r *http.Request,
	u domain.User,
	c *domain.Company,
	message, action, submitLabel string,
) {
	if c == nil {
		c = &domain.Company{TimeZone: "UTC", DefaultTheme: "mist"}
	}

	h.render(w, http.StatusBadRequest, "organization_form.html", Page{
		Title:             "Организация",
		User:              u,
		Company:           c,
		Error:             message,
		FormAction:        action,
		SubmitLabel:       submitLabel,
		CSRFToken:         h.csrfToken(r),
		CanManage:         true,
		MattermostEnabled: h.cfg.MattermostEnabled(),
	})
}

func (h *Handler) organizationError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, nil)
		return
	}

	h.logger.Printf("organization handler: %v", err)
	http.Error(w, "organization error", http.StatusInternalServerError)
}

func accountUserMessage(err error) string {
	if errors.Is(err, service.ErrAccountForbidden) {
		return msgAccountForbidden
	}
	if errors.Is(err, service.ErrAccountInvalid) {
		return err.Error()
	}

	message := err.Error()

	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return "Пользователь с таким email не найден."
	case errors.Is(err, repository.ErrAccountAlreadyLinked):
		return "Пользователь уже связан с этой компанией."
	case strings.Contains(message, "UNIQUE constraint failed: employees.company_id, employees.work_email"):
		return msgWorkEmailAlreadyUsed
	case strings.Contains(message, "UNIQUE constraint failed: users.email"):
		return msgLoginEmailAlreadyUsed
	case strings.Contains(message, "department does not belong to company"):
		return msgDepartmentForeignCompany
	}

	return msgAccountSaveFailed
}
