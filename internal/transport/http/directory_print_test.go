package http

import (
	"context"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestDirectoryPrintRendersSelectedEmployeesWithoutEmail(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	form := url.Values{
		"employee_ids": {"1", "2"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/directory/print",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.directoryPrint(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}

	decoded := html.UnescapeString(body)

	for _, fragment := range []string{
		"Петров Иван Алексеевич",
		"Петрова Анна",
		"HR-менеджер",
		"Senior Go-разработчик",
		"101",
		"205",
		"+7 900 000-00-01",
		"+7 900 000-00-02",
	} {
		if !strings.Contains(decoded, fragment) {
			t.Errorf("print page does not contain %q", fragment)
		}
	}

	for _, fragment := range []string{
		"admin@alpha.example",
		"ivan@alpha.example",
		"@alpha.example",
		"Волкова",
		"Ким",
	} {
		if strings.Contains(decoded, fragment) {
			t.Errorf("print page must not contain %q", fragment)
		}
	}

	if got := strings.Count(body, `class="directory-print-column"`); got != 2 {
		t.Errorf("print columns = %d, want 2", got)
	}
	if got := strings.Count(body, `class="directory-print-sheet"`); got != 1 {
		t.Errorf("print sheets = %d, want 1", got)
	}
}

func TestDirectoryPrintWithoutSelectionRedirects(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/directory/print", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.directoryPrint(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/directory?print=none" {
		t.Errorf("Location = %q, want /directory?print=none", location)
	}
}

func TestDirectoryPageHasPrintFormAndEmptySelectionNotice(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.directory(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}
	for _, fragment := range []string{
		`action="/directory/print"`,
		`id="print-form"`,
		`id="print-recipients"`,
		"Печать списка",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("directory page does not contain %q", fragment)
		}
	}

	noticeReq := httptest.NewRequest(http.MethodGet, "/directory?print=none", nil)
	noticeReq = addTestUser(noticeReq, sessionForUser(user), "csrf-token")
	rec = httptest.NewRecorder()
	h.directory(rec, noticeReq)

	if !strings.Contains(rec.Body.String(), msgDirectoryPrintNone) {
		t.Error("directory page does not show the empty print selection message")
	}
}

func TestBuildDirectoryPrintSheetsLimitsToTwoSheets(t *testing.T) {
	makeEntries := func(count int) []domain.DirectoryEntry {
		entries := make([]domain.DirectoryEntry, count)
		for i := range entries {
			entries[i] = domain.DirectoryEntry{
				Employee: domain.Employee{ID: i + 1},
			}
		}

		return entries
	}

	tests := []struct {
		name       string
		count      int
		wantSheets int
		wantShown  int
	}{
		{name: "empty", count: 0, wantSheets: 0, wantShown: 0},
		{name: "one sheet", count: 30, wantSheets: 1, wantShown: 30},
		{name: "two sheets", count: 60, wantSheets: 2, wantShown: 60},
		{name: "capped at two sheets", count: 130, wantSheets: 2, wantShown: directoryPrintMaxEmployees},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sheets := buildDirectoryPrintSheets(makeEntries(tt.count))
			if len(sheets) != tt.wantSheets {
				t.Fatalf("sheets = %d, want %d", len(sheets), tt.wantSheets)
			}

			shown := 0
			for _, sheet := range sheets {
				if len(sheet.Columns) != directoryPrintColumns {
					t.Errorf("columns = %d, want %d", len(sheet.Columns), directoryPrintColumns)
				}
				for _, column := range sheet.Columns {
					if len(column.Entries) > directoryPrintRowsPerColumn {
						t.Errorf("column entries = %d, want at most %d", len(column.Entries), directoryPrintRowsPerColumn)
					}
					shown += len(column.Entries)
				}
			}

			if shown != tt.wantShown {
				t.Errorf("shown entries = %d, want %d", shown, tt.wantShown)
			}
		})
	}
}
