package http

import (
	"net/http"
	"strconv"

	"corporate-workspace/internal/domain"
)

// filteredAccounts returns the accounts visible to the actor, narrowed by the
// optional ?department= query parameter (the department and its descendants).
// It is shared by the accounts page and the CSV export, so both agree.
func (h *Handler) filteredAccounts(
	r *http.Request,
	session domain.SessionContext,
) ([]domain.Account, []domain.Department, int, error) {
	accounts, err := h.accounts.List(r.Context(), session)
	if err != nil {
		return nil, nil, 0, err
	}

	departments, err := h.store.Departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		return nil, nil, 0, err
	}

	selected, _ := strconv.Atoi(r.URL.Query().Get("department"))

	allowed, selected := departmentSubtree(departments, selected)
	if allowed == nil {
		return accounts, departments, 0, nil
	}

	filtered := make([]domain.Account, 0, len(accounts))

	for _, account := range accounts {
		if allowed[account.DepartmentID] {
			filtered = append(filtered, account)
		}
	}

	return filtered, departments, selected, nil
}
