package http

import (
	"bytes"
	"encoding/csv"
	"errors"
	"net/http"
	"regexp"
	"time"

	"corporate-workspace/internal/service"
)

var accountExportHeader = []string{
	"Email для входа",
	"Фамилия",
	"Имя",
	"Отчество",
	"Должность",
	"Подразделение",
	"Рабочий email",
	"Внутренний телефон",
	"Мобильный телефон",
	"Город",
	"Роль",
	"Статус",
}

// Phone-like values stay readable; everything else that could be parsed as a
// spreadsheet formula gets a leading apostrophe.
var exportPhonePattern = regexp.MustCompile(`^\+[0-9][0-9 ()\-]*$`)

func exportCell(value string) string {
	if value == "" {
		return value
	}

	switch value[0] {
	case '=', '+', '-', '@', '\t', '\r':
		if exportPhonePattern.MatchString(value) {
			return value
		}

		return "'" + value
	}

	return value
}

func (h *Handler) accountsExport(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	accounts, err := h.accounts.List(r.Context(), session)
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if err != nil {
		h.logger.Printf("export accounts: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	departments, err := h.store.Departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("export departments: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	paths := make(map[int]string, len(departments))
	for _, department := range departments {
		paths[department.ID] = department.Path
	}

	var buf bytes.Buffer
	buf.WriteString("\uFEFF")

	writer := csv.NewWriter(&buf)
	writer.Comma = ';'

	if err := writer.Write(accountExportHeader); err != nil {
		h.logger.Printf("export write header: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	for _, account := range accounts {
		department := paths[account.DepartmentID]
		if department == "" {
			department = account.Department
		}

		status := "inactive"
		if account.Active {
			status = "active"
		}

		row := []string{
			account.Email,
			account.LastName,
			account.FirstName,
			account.MiddleName,
			account.Position,
			department,
			account.WorkEmail,
			account.InternalPhone,
			account.MobilePhone,
			account.City,
			string(account.Role),
			status,
		}

		for i := range row {
			row[i] = exportCell(row[i])
		}

		if err := writer.Write(row); err != nil {
			h.logger.Printf("export write row: %v", err)
			http.Error(w, "export error", http.StatusInternalServerError)
			return
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		h.logger.Printf("export flush: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	if err := h.store.RecordAccountsExport(
		r.Context(), session.User.ID, session.ActiveCompanyID, len(accounts),
	); err != nil {
		h.logger.Printf("export audit: %v", err)
		http.Error(w, "export error", http.StatusInternalServerError)
		return
	}

	filename := "employees-" + time.Now().Format("2006-01-02") + ".csv"

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")

	_, _ = w.Write(buf.Bytes())
}
