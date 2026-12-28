package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestVacationExportAndPrintGroupedByDepartment(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	// Employee 2 is in ИТ-служба (department 1), employee 5 is in
	// Отдел продаж (department 2). The first period stays planning (not
	// approved), so the old approved-only export returned an empty file.
	if _, err := h.store.CreateVacationPeriod(ctx, 1, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
		Comment:      "Плановый отпуск",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.CreateVacationPeriod(ctx, 1, 1, 5, domain.VacationPeriodInput{
		PlannedStart: "2027-07-04",
		PlannedEnd:   "2027-07-18",
		Comment:      "Отпуск продаж",
	}); err != nil {
		t.Fatal(err)
	}

	get := func(target string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req = addTestUser(req, admin, "csrf-token")
		rec := httptest.NewRecorder()
		switch {
		case strings.Contains(target, "/export.csv"):
			h.vacationExportCSV(rec, req)
		case strings.Contains(target, "/management/vacations/print"):
			h.vacationPrintPage(rec, req)
		default:
			h.vacationManagementPage(rec, req)
		}
		return rec
	}

	// All employees: planning and non-approved periods are present, rows are
	// grouped by department (ИТ-служба before Отдел продаж).
	csvRec := get("/management/vacations/export.csv?year=2027")
	if csvRec.Code != http.StatusOK {
		t.Fatalf("export status = %d; body:\n%s", csvRec.Code, csvRec.Body.String())
	}
	body := csvRec.Body.String()
	for _, fragment := range []string{
		"2027-06-01", "2027-07-04", "Планируется",
		"Петров Иван", "s.kim@alpha.example",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("CSV export does not contain %q:\n%s", fragment, body)
		}
	}
	if strings.Contains(body, "Отменён") {
		t.Error("CSV export must not contain cancelled periods")
	}
	if strings.Index(body, "ИТ-служба") > strings.Index(body, "Отдел продаж") {
		t.Errorf("CSV rows are not grouped by department:\n%s", body)
	}

	// Department filter limits both CSV and print to one department.
	filtered := get("/management/vacations/export.csv?year=2027&department=2")
	body = filtered.Body.String()
	if filtered.Code != http.StatusOK || !strings.Contains(body, "2027-07-04") ||
		strings.Contains(body, "2027-06-01") {
		t.Fatalf("filtered export = status %d:\n%s", filtered.Code, body)
	}

	printRec := get("/management/vacations/print?year=2027")
	if printRec.Code != http.StatusOK {
		t.Fatalf("print status = %d; body:\n%s", printRec.Code, printRec.Body.String())
	}
	printBody := printRec.Body.String()
	for _, fragment := range []string{
		"Печать отпусков 2027", "График отпусков на 2027 год",
		"ИТ-служба", "Отдел продаж", "Петров Иван", "s.kim@alpha.example",
		"2027-06-01 — 2027-06-14", "2027-07-04 — 2027-07-18",
		"Планируется", "window.print()", `class="vacation-print-table"`,
	} {
		if !strings.Contains(printBody, fragment) {
			t.Errorf("print form does not contain %q", fragment)
		}
	}
	if !strings.Contains(printBody, "Дата формирования") {
		t.Error("print form does not contain the generation date")
	}

	// Status slices: planning and approved are printable/exportable separately.
	// Approve the first employee's period so one period is approved and the
	// second stays planned.
	periods, err := h.store.VacationPeriods(ctx, 1, 2027, 0)
	if err != nil || len(periods) != 2 {
		t.Fatalf("VacationPeriods() = %+v, %v", periods, err)
	}
	var firstID int
	for _, period := range periods {
		if period.EmployeeID == 2 {
			firstID = period.ID
		}
	}
	if _, err := h.store.FixVacationPeriods(ctx, 1, 1, []int{firstID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}

	approvedCSV := get("/management/vacations/export.csv?year=2027&status=approved").Body.String()
	if !strings.Contains(approvedCSV, "2027-06-01") || strings.Contains(approvedCSV, "2027-07-04") {
		t.Errorf("approved-only export must contain only approved periods:\n%s", approvedCSV)
	}
	planningCSV := get("/management/vacations/export.csv?year=2027&status=planning").Body.String()
	if !strings.Contains(planningCSV, "2027-07-04") || strings.Contains(planningCSV, "2027-06-01") {
		t.Errorf("planning-only export must contain only planning periods:\n%s", planningCSV)
	}

	approvedPrint := get("/management/vacations/print?year=2027&status=approved").Body.String()
	if !strings.Contains(approvedPrint, "2027-06-01 — 2027-06-14") ||
		strings.Contains(approvedPrint, "2027-07-04 — 2027-07-18") ||
		!strings.Contains(approvedPrint, "Срез: <strong>Утверждённые</strong>") {
		t.Errorf("approved print form is wrong")
	}
	planningPrint := get("/management/vacations/print?year=2027&status=planning").Body.String()
	if !strings.Contains(planningPrint, "2027-07-04 — 2027-07-18") ||
		strings.Contains(planningPrint, "2027-06-01 — 2027-06-14") ||
		!strings.Contains(planningPrint, "Срез: <strong>Запланированные</strong>") {
		t.Errorf("planning print form is wrong")
	}

	mgmt := get("/management/vacations?year=2027")
	for _, fragment := range []string{
		`name="status"`, "Запланированные", "Утверждённые",
		`formaction="/management/vacations/export.csv"`,
		`formaction="/management/vacations/print"`,
	} {
		if !strings.Contains(mgmt.Body.String(), fragment) {
			t.Errorf("management page does not contain %q", fragment)
		}
	}
}

func TestVacationEmployeeDiagramShowsOnlySelectedEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	if _, err := h.store.CreateVacationPeriod(ctx, 1, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01", PlannedEnd: "2027-06-14",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.CreateVacationPeriod(ctx, 1, 1, 1, domain.VacationPeriodInput{
		PlannedStart: "2027-07-01", PlannedEnd: "2027-07-10",
	}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(
		http.MethodGet, "/calendar?view=team&date=2027-01-01&employee=1", nil,
	)
	req = addTestUser(req, admin, "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("employee diagram status = %d; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Петрова Анна") || !strings.Contains(body, "2027-07-01 – 2027-07-10") {
		t.Error("employee diagram does not contain the selected employee vacation")
	}
	if strings.Contains(body, "Петров Иван") || strings.Contains(body, "2027-06-01 – 2027-06-14") {
		t.Error("employee diagram contains another employee vacation")
	}
	if !strings.Contains(body, "Отпуска: Петрова Анна") {
		t.Error("employee diagram title does not identify the employee")
	}
	if !strings.Contains(body, "Показать всех сотрудников") {
		t.Error("employee diagram has no link back to the full chart")
	}

	// Unknown employee id falls back to the general chart.
	req = httptest.NewRequest(
		http.MethodGet, "/calendar?view=team&date=2027-01-01&employee=999999", nil,
	)
	req = addTestUser(req, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.calendarPage(rec, req)
	body = rec.Body.String()
	if rec.Code != http.StatusOK ||
		!strings.Contains(body, "Петров Иван") || !strings.Contains(body, "Петрова Анна") {
		t.Fatalf("unknown employee must show the general chart: status %d", rec.Code)
	}
}
