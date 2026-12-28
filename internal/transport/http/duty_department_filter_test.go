package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func dutyDepartmentCheckbox(body string, id int) string {
	marker := `name="duty_departments" value="` + strconv.Itoa(id) + `"`
	index := strings.Index(body, marker)
	if index < 0 {
		return ""
	}
	end := strings.Index(body[index:], ">")
	if end < 0 {
		return body[index:]
	}

	return body[index : index+end+1]
}

func TestCalendarDutyDepartmentFilter(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	first, err := h.store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 2, DateStart: "2026-12-21", Note: "Дежурство ИТ",
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := h.store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 5, DateStart: "2026-12-21", Note: "Дежурство продаж",
	})
	if err != nil {
		t.Fatal(err)
	}
	later, err := h.store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 5, DateStart: "2027-01-12", Note: "Дежурство января",
	})
	if err != nil {
		t.Fatal(err)
	}

	renderWeek := func(date string, session domain.SessionContext) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.calendarPage(rec, dutyTestRequest(
			http.MethodGet, "/calendar?view=week&date="+date, nil, session, "",
		))
		if rec.Code != http.StatusOK {
			t.Fatalf("calendar %s status = %d; body:\n%s", date, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}

	// By default the user's own department (ИТ-служба, ID 1) is selected.
	body := renderWeek("2026-12-21", admin)
	if !strings.Contains(body, `action="/calendar/duty-departments"`) ||
		!strings.Contains(body, "Показывать дежурства подразделений") {
		t.Fatal("calendar does not render the duty department filter form")
	}
	if box := dutyDepartmentCheckbox(body, 1); box == "" || !strings.Contains(box, "checked") {
		t.Fatalf("own department checkbox must be checked by default, got %q", box)
	}
	if box := dutyDepartmentCheckbox(body, 2); box == "" || strings.Contains(box, "checked") {
		t.Fatalf("other department checkbox must exist and be unchecked by default, got %q", box)
	}
	if !strings.Contains(body, "ИТ-служба") || !strings.Contains(body, "Отдел продаж") {
		t.Fatal("loop options must list both departments that have duties in the range")
	}
	if box := dutyDepartmentCheckbox(body, 4); box != "" {
		t.Fatalf("department without duties must not be listed, got %q", box)
	}
	if !strings.Contains(body, `id="duty-`+strconv.Itoa(first.ID)+`"`) {
		t.Fatal("own department duty must be shown by default")
	}
	if strings.Contains(body, `id="duty-`+strconv.Itoa(second.ID)+`"`) {
		t.Fatal("other department duty must be hidden by default")
	}

	// Select only the other department and save.
	save := func(values url.Values) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(
			http.MethodPost, "/calendar/duty-departments", strings.NewReader(values.Encode()),
		)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = addTestUser(req, admin, "valid-csrf")
		rec := httptest.NewRecorder()
		h.calendarDutyDepartmentsSave(rec, req)
		return rec
	}

	rec := save(url.Values{
		"duty_departments": {"2"},
		"return":           {"/calendar?view=week&date=2026-12-21"},
	})
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/calendar?view=week&date=2026-12-21&saved=1" {
		t.Fatalf("save filter status = %d Location = %q", rec.Code, rec.Header().Get("Location"))
	}

	body = renderWeek("2026-12-21", tagTestSession(t, h, 1))
	if strings.Contains(body, `id="duty-`+strconv.Itoa(first.ID)+`"`) {
		t.Fatal("deselected department duty is still shown")
	}
	if !strings.Contains(body, `id="duty-`+strconv.Itoa(second.ID)+`"`) {
		t.Fatal("selected department duty is not shown")
	}
	if box := dutyDepartmentCheckbox(body, 1); box == "" || strings.Contains(box, "checked") {
		t.Fatalf("own department checkbox must stay visible and unchecked, got %q", box)
	}
	if box := dutyDepartmentCheckbox(body, 2); box == "" || !strings.Contains(box, "checked") {
		t.Fatalf("selected department checkbox must be checked, got %q", box)
	}

	// Explicit empty selection hides all duties and is remembered.
	rec = save(url.Values{
		"return": {"/calendar?view=week&date=2026-12-21"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save empty filter status = %d", rec.Code)
	}
	body = renderWeek("2026-12-21", tagTestSession(t, h, 1))
	if strings.Contains(body, `id="duty-`+strconv.Itoa(first.ID)+`"`) ||
		strings.Contains(body, `id="duty-`+strconv.Itoa(second.ID)+`"`) {
		t.Fatal("explicit empty selection must hide all duties")
	}
	if box := dutyDepartmentCheckbox(body, 1); box == "" || strings.Contains(box, "checked") {
		t.Fatalf("explicit empty selection must uncheck department 1, got %q", box)
	}

	// The option list follows the selected calendar period: only departments
	// with duties in that week are listed.
	body = renderWeek("2027-01-11", tagTestSession(t, h, 1))
	if box := dutyDepartmentCheckbox(body, 2); box == "" || strings.Contains(box, "checked") {
		t.Fatalf("department with a January duty must be listed unchecked, got %q", box)
	}
	if box := dutyDepartmentCheckbox(body, 1); box != "" {
		t.Fatalf("department without duties in January must not be listed, got %q", box)
	}
	if strings.Contains(body, `id="duty-`+strconv.Itoa(later.ID)+`"`) {
		t.Fatal("unchecked January duty must not be shown")
	}
}
