package http

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
)

// filteredAccounts returns the accounts visible to the actor, narrowed by the
// optional ?q= search (full name or email) and ?department= query parameter
// (the department and its descendants). It is shared by the accounts page and
// the CSV export, so both agree.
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
	if allowed != nil {
		filtered := make([]domain.Account, 0, len(accounts))

		for _, account := range accounts {
			if allowed[account.DepartmentID] {
				filtered = append(filtered, account)
			}
		}

		accounts = filtered
	}

	accounts = filterAccountsByQuery(
		accounts,
		strings.TrimSpace(r.URL.Query().Get("q")),
	)

	return accounts, departments, selected, nil
}

// filterAccountsByQuery keeps accounts whose full name or email contains every
// whitespace-separated word of the query. Matching is case-insensitive.
func filterAccountsByQuery(
	accounts []domain.Account,
	query string,
) []domain.Account {
	words := strings.Fields(strings.ToLower(query))
	if len(words) == 0 {
		return accounts
	}

	filtered := make([]domain.Account, 0, len(accounts))

	for _, account := range accounts {
		haystack := strings.ToLower(strings.Join([]string{
			account.LastName,
			account.FirstName,
			account.MiddleName,
			account.FullName,
			account.Email,
		}, " "))

		matches := true

		for _, word := range words {
			if !strings.Contains(haystack, word) {
				matches = false
				break
			}
		}

		if matches {
			filtered = append(filtered, account)
		}
	}

	return filtered
}

func accountsExportURL(query string, department int) string {
	values := url.Values{}

	if query != "" {
		values.Set("q", query)
	}
	if department != 0 {
		values.Set("department", strconv.Itoa(department))
	}

	if len(values) == 0 {
		return "/accounts/export.csv"
	}

	return "/accounts/export.csv?" + values.Encode()
}
