package http

import (
	"net/http"
	"time"

	"corporate-workspace/internal/domain"
)

const (
	directoryPrintColumns       = 2
	directoryPrintRowsPerColumn = 25
	directoryPrintMaxSheets     = 2
	directoryPrintMaxEmployees  = directoryPrintColumns * directoryPrintRowsPerColumn * directoryPrintMaxSheets
)

// DirectoryPrintColumn is one column of a printed directory sheet.
type DirectoryPrintColumn struct {
	Entries []domain.DirectoryEntry
}

// DirectoryPrintSheet is one printed A4 sheet with two columns.
type DirectoryPrintSheet struct {
	Columns []DirectoryPrintColumn
}

// buildDirectoryPrintSheets splits the entries into at most two sheets with
// two columns of directoryPrintRowsPerColumn entries each. Extra entries are
// dropped so printing never produces more than two sheets.
func buildDirectoryPrintSheets(entries []domain.DirectoryEntry) []DirectoryPrintSheet {
	if len(entries) > directoryPrintMaxEmployees {
		entries = entries[:directoryPrintMaxEmployees]
	}

	var sheets []DirectoryPrintSheet

	for len(entries) > 0 {
		sheet := DirectoryPrintSheet{
			Columns: make([]DirectoryPrintColumn, 0, directoryPrintColumns),
		}

		for column := 0; column < directoryPrintColumns; column++ {
			end := directoryPrintRowsPerColumn
			if end > len(entries) {
				end = len(entries)
			}

			sheet.Columns = append(sheet.Columns, DirectoryPrintColumn{
				Entries: entries[:end],
			})
			entries = entries[end:]
		}

		sheets = append(sheets, sheet)
	}

	return sheets
}

func (h *Handler) directoryPrint(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/directory?print=none", http.StatusSeeOther)
		return
	}

	selectedIDs := parseEmployeeIDs(r.Form["employee_ids"])
	if len(selectedIDs) == 0 {
		http.Redirect(w, r, "/directory?print=none", http.StatusSeeOther)
		return
	}

	selected := make(map[int]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		selected[id] = true
	}

	entries, _, _, _, err := h.dir.List(
		r.Context(),
		session.ActiveCompanyID,
		"",
	)
	if err != nil {
		h.logger.Printf("load directory for print: %v", err)
		http.Error(w, "directory error", http.StatusInternalServerError)
		return
	}

	filtered := make([]domain.DirectoryEntry, 0, len(selected))
	for _, entry := range entries {
		if selected[entry.Employee.ID] {
			filtered = append(filtered, entry)
		}
	}

	if len(filtered) == 0 {
		http.Redirect(w, r, "/directory?print=none", http.StatusSeeOther)
		return
	}

	sortDirectoryEntries(filtered)

	total := len(filtered)
	shown := total
	if shown > directoryPrintMaxEmployees {
		shown = directoryPrintMaxEmployees
	}

	companyName := ""
	if session.Membership != nil {
		companyName = session.Membership.CompanyName
	}

	h.render(w, r, http.StatusOK, "directory_print.html", Page{
		Title:                 msgDirectoryPrintTitle,
		ActivePage:            "directory",
		User:                  session.User,
		ActiveCompanyID:       session.ActiveCompanyID,
		CSRFToken:             h.csrfToken(r),
		CanManage:             h.canManage(session),
		CanManageAccounts:     h.canManageAccounts(session),
		DirectoryPrintSheets:  buildDirectoryPrintSheets(filtered),
		DirectoryPrintTotal:   total,
		DirectoryPrintShown:   shown,
		DirectoryPrintLimit:   directoryPrintMaxEmployees,
		DirectoryPrintCompany: companyName,
		DirectoryPrintDate: time.Now().
			In(h.calendarLocation(session)).
			Format("02.01.2006"),
	})
}
