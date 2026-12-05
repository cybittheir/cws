package http

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
)

func (h *Handler) canViewAllServices(session domain.SessionContext) bool {
	return session.IsSystemAdmin ||
		(session.Membership != nil && access.CanManageDirectory(session.Membership.Role))
}

func (h *Handler) serviceUserPage(
	r *http.Request,
	session domain.SessionContext,
	title string,
) Page {
	return Page{
		Title:                title,
		ActivePage:           "services",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		CanManageDepartments: h.canManageDepartments(session),
		CanManagePositions:   h.canManagePositions(session),
		CanManageServices:    h.canManageServices(session),
		MattermostEnabled:    h.cfg.MattermostEnabled(),
	}
}

// accessibleServices returns every service for administrators and HR, and only
// the active services the user is responsible for otherwise.
func (h *Handler) accessibleServices(
	r *http.Request,
	session domain.SessionContext,
) ([]domain.Service, error) {
	services, err := h.store.Services(r.Context(), session.ActiveCompanyID)
	if err != nil || h.canViewAllServices(session) {
		return services, err
	}

	ids, err := h.store.ResponsibleServiceIDs(
		r.Context(), session.ActiveCompanyID, session.User.ID,
	)
	if err != nil {
		return nil, err
	}

	allowed := make(map[int]bool, len(ids))
	for _, id := range ids {
		allowed[id] = true
	}

	var result []domain.Service
	for _, service := range services {
		if service.Active && allowed[service.ID] {
			result = append(result, service)
		}
	}

	return result, nil
}

func (h *Handler) serviceForUser(
	r *http.Request,
	session domain.SessionContext,
	id int,
) (domain.Service, bool, error) {
	services, err := h.accessibleServices(r, session)
	if err != nil {
		return domain.Service{}, false, err
	}

	for _, service := range services {
		if service.ID == id {
			return service, true, nil
		}
	}

	return domain.Service{}, false, nil
}

func (h *Handler) serviceCatalog(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	services, err := h.accessibleServices(r, session)
	if err != nil {
		h.logger.Printf("list accessible services: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}

	page := h.serviceUserPage(r, session, msgServicesTitle)
	page.Services = services

	summaries, err := h.store.ServiceSummaries(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("service summaries: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}

	page.ServiceSummaries = summaries

	h.render(w, r, http.StatusOK, "service_catalog.html", page)
}

func (h *Handler) serviceAccountsPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	service, ok := h.loadAccessibleService(w, r, session)
	if !ok {
		return
	}

	h.renderServiceAccounts(
		w, r, session, http.StatusOK, service,
		serviceNotice(r.URL.Query().Get("status")), "",
	)
}

func (h *Handler) serviceAccountAdd(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	service, ok := h.loadAccessibleService(w, r, session)
	if !ok {
		return
	}

	if !h.requireServiceEdit(w, r, session, service.ID) {
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}

	employeeID, _ := strconv.Atoi(strings.TrimSpace(r.PostFormValue("employee_id")))

	_, err := h.store.AddServiceAccount(
		r.Context(), session.User.ID, session.ActiveCompanyID, service.ID,
		employeeID, r.PostFormValue("login"), r.PostFormValue("note"),
	)
	if err != nil {
		message, known := serviceUserMessage(err)
		status := http.StatusBadRequest

		if !known {
			h.logger.Printf("add service account: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderServiceAccounts(w, r, session, status, service, "", message)
		return
	}

	http.Redirect(w, r, serviceAccountsURL(service.ID)+"?status=added", http.StatusSeeOther)
}

func (h *Handler) serviceAccountClose(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	service, ok := h.loadAccessibleService(w, r, session)
	if !ok {
		return
	}

	if !h.requireServiceEdit(w, r, session, service.ID) {
		return
	}

	accountID, err := strconv.Atoi(r.PathValue("accountId"))
	if err != nil || accountID <= 0 {
		http.NotFound(w, r)
		return
	}

	err = h.store.CloseServiceAccount(
		r.Context(), session.User.ID, session.ActiveCompanyID, service.ID, accountID,
	)
	if err != nil {
		message, known := serviceUserMessage(err)
		status := http.StatusConflict

		if !known {
			h.logger.Printf("close service account: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderServiceAccounts(w, r, session, status, service, "", message)
		return
	}

	http.Redirect(w, r, serviceAccountsURL(service.ID)+"?status=closed", http.StatusSeeOther)
}

// loadAccessibleService answers 404 for both unknown and forbidden services,
// so the response does not reveal which services exist.
func (h *Handler) loadAccessibleService(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
) (domain.Service, bool) {
	id, err := serviceIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return domain.Service{}, false
	}

	service, allowed, err := h.serviceForUser(r, session, id)
	if err != nil {
		h.logger.Printf("load service: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return domain.Service{}, false
	}
	if !allowed {
		http.NotFound(w, r)
		return domain.Service{}, false
	}

	return service, true
}

func (h *Handler) renderServiceAccounts(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	service domain.Service,
	notice, message string,
) {
	accounts, err := h.store.ServiceAccounts(
		r.Context(), session.ActiveCompanyID, service.ID,
	)
	if err != nil {
		h.logger.Printf("list service accounts: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}

	for i := range accounts {
		accounts[i].CreatedAt = formatDBTime(accounts[i].CreatedAt)
		accounts[i].ClosedAt = formatDBTime(accounts[i].ClosedAt)
	}

	total := len(accounts)
	departments := serviceAccountDepartments(accounts)

	values := r.URL.Query()
	query := strings.TrimSpace(values.Get("q"))
	departmentID, _ := strconv.Atoi(values.Get("dept"))
	state := values.Get("state")

	if state != "active" && state != "closed" {
		state = ""
	}

	accounts = filterServiceAccounts(accounts, query, departmentID, state)

	people, err := h.store.Accounts(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("list accounts: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)
		return
	}

	page := h.serviceUserPage(r, session, msgServiceAccountsTitle+": "+service.Name)
	page.Service = &service
	page.ServiceAccounts = accounts
	page.AccountsTotal = total
	page.AccountDepartments = departments
	page.AccountQuery = query
	page.AccountDepartmentID = departmentID
	page.AccountState = state
	page.Notice = notice
	page.Error = message

	for _, person := range people {
		if person.Active && person.EmployeeID > 0 {
			page.AccountCandidates = append(page.AccountCandidates, person)
		}
	}

	canEdit, err := h.canEditServiceAccounts(r, session, service.ID)
	if err != nil {
		h.logger.Printf("check service edit rights: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)

		return
	}

	page.CanEditServiceAccounts = canEdit

	h.render(w, r, status, "service_accounts.html", page)
}

func serviceAccountsURL(serviceID int) string {
	return "/services/" + strconv.Itoa(serviceID) + "/accounts"
}

// formatDBTime shows a SQLite CURRENT_TIMESTAMP value (UTC) as ДД.ММ.ГГГГ ЧЧ:ММ.
func formatDBTime(value string) string {
	if value == "" {
		return ""
	}

	parsed, err := time.Parse("2006-01-02 15:04:05", value)
	if err != nil {
		return value
	}

	return parsed.Format("02.01.2006 15:04")
}

func filterServiceAccounts(
	accounts []domain.ServiceAccount,
	query string,
	departmentID int,
	state string,
) []domain.ServiceAccount {
	needle := strings.ToLower(query)
	result := make([]domain.ServiceAccount, 0, len(accounts))

	for _, account := range accounts {
		if departmentID > 0 && account.DepartmentID != departmentID {
			continue
		}

		if state != "" && account.Status != state {
			continue
		}

		if needle != "" {
			haystack := strings.ToLower(
				account.EmployeeName + " " + account.Login + " " + account.Note,
			)
			if !strings.Contains(haystack, needle) {
				continue
			}
		}

		result = append(result, account)
	}

	return result
}

// serviceAccountDepartments lists the departments present among the accounts.
func serviceAccountDepartments(accounts []domain.ServiceAccount) []domain.DepartmentOption {
	seen := make(map[int]bool)

	var options []domain.DepartmentOption

	for _, account := range accounts {
		if account.DepartmentID == 0 || seen[account.DepartmentID] {
			continue
		}

		seen[account.DepartmentID] = true
		options = append(options, domain.DepartmentOption{
			ID:   account.DepartmentID,
			Name: account.DepartmentName,
		})
	}

	sort.Slice(options, func(i, j int) bool {
		return options[i].Name < options[j].Name
	})

	return options
}

// canEditServiceAccounts allows administrators and the service's responsible
// positions to enter and close accounts; other roles can only read.
func (h *Handler) canEditServiceAccounts(
	r *http.Request,
	session domain.SessionContext,
	serviceID int,
) (bool, error) {
	if h.canManageServices(session) {
		return true, nil
	}

	ids, err := h.store.ResponsibleServiceIDs(
		r.Context(), session.ActiveCompanyID, session.User.ID,
	)
	if err != nil {
		return false, err
	}

	for _, id := range ids {
		if id == serviceID {
			return true, nil
		}
	}

	return false, nil
}

func (h *Handler) requireServiceEdit(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	serviceID int,
) bool {
	allowed, err := h.canEditServiceAccounts(r, session, serviceID)
	if err != nil {
		h.logger.Printf("check service edit rights: %v", err)
		http.Error(w, "services error", http.StatusInternalServerError)

		return false
	}

	if !allowed {
		http.Error(w, "forbidden", http.StatusForbidden)

		return false
	}

	return true
}
