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

func TestDepartmentDutyShiftFormAndCalendarMarking(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	// The department form exposes the duty shift fields.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/management/departments/1/edit", nil)
	req.SetPathValue("id", "1")
	req = addTestUser(req, admin, "csrf-token")
	h.departmentEdit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("department edit status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	for _, fragment := range []string{
		`name="duty_shift_start"`,
		`name="duty_shift_end"`,
		"Смена дежурства",
	} {
		if !strings.Contains(rec.Body.String(), fragment) {
			t.Errorf("department form does not contain %q", fragment)
		}
	}

	postDepartment := func(form url.Values) *httptest.ResponseRecorder {
		body := httptest.NewRequest(
			http.MethodPost,
			"/management/departments/1/edit",
			strings.NewReader(form.Encode()),
		)
		body.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		body.SetPathValue("id", "1")
		body = addTestUser(body, admin, "csrf-token")
		out := httptest.NewRecorder()
		h.departmentUpdate(out, body)
		return out
	}

	// An end time without a start time is rejected.
	rec = postDepartment(url.Values{
		"name":             {"ИТ-служба"},
		"parent_id":        {"4"},
		"sort_order":       {"1"},
		"duty_shift_end":   {"18:00"},
		"duty_shift_start": {""},
	})
	if rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Укажите время начала смены дежурства") {
		t.Fatalf("end without start status = %d; body:\n%s", rec.Code, rec.Body.String())
	}

	// Start time only: a 24 hour daily shift of the department.
	rec = postDepartment(url.Values{
		"name":             {"ИТ-служба"},
		"parent_id":        {"4"},
		"sort_order":       {"1"},
		"duty_shift_start": {"07:00"},
		"duty_shift_end":   {""},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("department update status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	departments, err := h.store.Departments(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var itDepartment domain.Department
	for _, department := range departments {
		if department.ID == 1 {
			itDepartment = department
		}
	}
	if itDepartment.DutyShiftStart != "07:00" || itDepartment.DutyShiftEnd != "" {
		t.Fatalf("saved department shift = %+v", itDepartment)
	}

	created, err := h.store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 2,
		DateStart:  "2026-12-21",
	})
	if err != nil {
		t.Fatalf("CreateDutyAssignment() = %v", err)
	}
	if created.DutyShiftLabel() != "круглосуточно, с 07:00" {
		t.Fatalf("duty assignment shift label = %q", created.DutyShiftLabel())
	}

	// The duty management page shows the department shift.
	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, admin, ""))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "круглосуточно, с 07:00") {
		t.Fatalf("duties page does not show shift time: status %d; body:\n%s", rec.Code, rec.Body.String())
	}

	// The calendar week view marks the round-the-clock duty and its start time.
	rec = httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-21", nil, admin, "",
	))
	body := rec.Body.String()
	for _, fragment := range []string{
		`id="duty-` + strconv.Itoa(created.ID) + `"`,
		"круглосуточно, с 07:00",
		"mode-daily",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("calendar page does not contain %q", fragment)
		}
	}

	// Start and end time: a timed shift shown with its interval.
	rec = postDepartment(url.Values{
		"name":             {"ИТ-служба"},
		"parent_id":        {"4"},
		"sort_order":       {"1"},
		"duty_shift_start": {"07:00"},
		"duty_shift_end":   {"19:00"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("department timed shift status = %d, want 303", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-21", nil, admin, "",
	))
	body = rec.Body.String()
	for _, fragment := range []string{"07:00–19:00", "duty-event"} {
		if !strings.Contains(body, fragment) {
			t.Errorf("calendar page does not contain timed duty %q", fragment)
		}
	}
}
