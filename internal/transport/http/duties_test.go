package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func dutyTestRequest(
	method, target string,
	form url.Values,
	session domain.SessionContext,
	pathID string,
) *http.Request {
	var body *strings.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	} else {
		body = strings.NewReader("")
	}

	req := httptest.NewRequest(method, target, body)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if pathID != "" {
		req.SetPathValue("id", pathID)
	}

	return addTestUser(req, session, "valid-csrf")
}

func TestDutyManagementCRUDHistoryAndRoles(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	rec := httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, admin, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("duties page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, fragment := range []string{
		"График дежурств",
		`action="/management/duties/new"`,
		"Дежурства сотрудников",
		"История действий",
		"Дежурства ещё не добавлены.",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("duties page does not contain %q", fragment)
		}
	}

	// Validation errors are shown on the page and do not create a duty.
	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"date_start": {"2026-12-20"},
	}, admin, ""))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "Выберите сотрудника.") {
		t.Fatalf("missing employee status = %d, want 400 with message; body:\n%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"2"},
		"date_start":  {"2026-12-22"},
		"date_end":    {"2026-12-20"},
	}, admin, ""))
	if rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), "Дата окончания дежурства не может быть раньше даты начала.") {
		t.Fatalf("invalid range status = %d, want 400 with message", rec.Code)
	}
	assignments, err := h.store.DutyAssignmentsManagement(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(assignments) != 0 {
		t.Fatalf("invalid duty forms created assignments: %+v", assignments)
	}

	// Company admin creates a single-day duty; empty end date becomes the start date.
	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"2"},
		"date_start":  {"2026-12-20"},
		"note":        {"Офис"},
	}, admin, ""))
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/management/duties?status=created" {
		t.Fatalf("create duty status = %d Location = %q; body:\n%s",
			rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}

	assignments, err = h.store.DutyAssignmentsManagement(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(assignments) != 1 {
		t.Fatalf("assignments after create = %+v, want 1", assignments)
	}
	created := assignments[0]
	if created.EmployeeID != 2 || created.DateStart != "2026-12-20" ||
		created.DateEnd != "2026-12-20" || created.Note != "Офис" ||
		created.CreatedByUserID != 1 {
		t.Fatalf("created duty = %+v", created)
	}

	history, err := h.store.DutyHistory(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 1 || history[0].Action != "created" ||
		!strings.Contains(history[0].Details, "Офис") || history[0].ActorName == "" {
		t.Fatalf("history after create = %+v", history)
	}

	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(
		http.MethodGet, "/management/duties?status=created", nil, admin, "",
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("duties page after create status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	for _, fragment := range []string{
		"Дежурство добавлено.",
		"Петров Иван Алексеевич",
		"20.12.2026",
		"Офис",
		"Создано",
		`href="/management/duties/` + strconv.Itoa(created.ID) + `/edit"`,
		`action="/management/duties/` + strconv.Itoa(created.ID) + `/delete"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("duties page after create does not contain %q", fragment)
		}
	}

	// Edit page prefills the duty and uses the update action.
	rec = httptest.NewRecorder()
	h.dutyAssignmentEditPage(rec, dutyTestRequest(
		http.MethodGet, "/management/duties/"+strconv.Itoa(created.ID)+"/edit", nil,
		admin, strconv.Itoa(created.ID),
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("edit duty page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body = rec.Body.String()
	for _, fragment := range []string{
		"Изменить дежурство",
		`action="/management/duties/` + strconv.Itoa(created.ID) + `/edit"`,
		`value="2026-12-20"`,
		`value="Офис"`,
		"Петров Иван Алексеевич",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("edit duty page does not contain %q", fragment)
		}
	}

	rec = httptest.NewRecorder()
	h.dutyAssignmentUpdate(rec, dutyTestRequest(
		http.MethodPost, "/management/duties/"+strconv.Itoa(created.ID)+"/edit",
		url.Values{
			"employee_id": {"2"},
			"date_start":  {"2026-12-21"},
			"date_end":    {"2026-12-22"},
			"note":        {"Ночное"},
		},
		admin, strconv.Itoa(created.ID),
	))
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/management/duties?status=updated" {
		t.Fatalf("update duty status = %d Location = %q", rec.Code, rec.Header().Get("Location"))
	}
	updated, err := h.store.DutyAssignment(ctx, 1, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DateStart != "2026-12-21" || updated.DateEnd != "2026-12-22" ||
		updated.Note != "Ночное" || updated.UpdatedByUserID != 1 {
		t.Fatalf("updated duty = %+v", updated)
	}

	history, err = h.store.DutyHistory(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(history) != 2 || history[0].Action != "updated" ||
		!strings.Contains(history[0].Details, "2026-12-21 — 2026-12-22") {
		t.Fatalf("history after update = %+v", history)
	}

	rec = httptest.NewRecorder()
	h.dutyAssignmentDelete(rec, dutyTestRequest(
		http.MethodPost, "/management/duties/"+strconv.Itoa(created.ID)+"/delete", nil,
		admin, strconv.Itoa(created.ID),
	))
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/management/duties?status=deleted" {
		t.Fatalf("delete duty status = %d Location = %q", rec.Code, rec.Header().Get("Location"))
	}
	if _, err := h.store.DutyAssignment(ctx, 1, created.ID); !errors.Is(err, repository.ErrDutyAssignmentNotFound) {
		t.Fatalf("deleted duty lookup error = %v, want ErrDutyAssignmentNotFound", err)
	}

	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(
		http.MethodGet, "/management/duties?status=deleted", nil, admin, "",
	))
	body = rec.Body.String()
	for _, fragment := range []string{
		"Дежурство удалено.",
		"Удалено",
		"Ночное",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("duties page after delete does not contain %q", fragment)
		}
	}

	// An ordinary employee cannot access the duty schedule management.
	employee := tagTestSession(t, h, 2)
	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, employee, ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee duties page status = %d, want 403", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"2"},
		"date_start":  {"2026-12-20"},
	}, employee, ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee create duty status = %d, want 403", rec.Code)
	}

	// HR role (the interface calls this role «Менеджер») manages all employees.
	hrUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	hrUser.Memberships = []domain.Membership{{
		CompanyID: 1, Role: domain.RoleHR, Active: true,
	}}
	hr := sessionForUser(hrUser)
	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, hr, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("HR duties page status = %d, want 200", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"5"},
		"date_start":  {"2026-12-27"},
	}, hr, ""))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("HR create duty status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	hrAssignments, err := h.store.DutyAssignmentsManagement(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	var outside domain.DutyAssignment
	for _, assignment := range hrAssignments {
		if assignment.EmployeeID == 5 {
			outside = assignment
			break
		}
	}
	if outside.ID == 0 {
		t.Fatalf("HR-created duty for employee 5 not found: %+v", hrAssignments)
	}

	// A department manager manages only employees of the department they head
	// (and themselves), and never employees of another department.
	if err := h.store.SetDepartmentHead(ctx, 1, 1, 1, 1); err != nil {
		t.Fatalf("SetDepartmentHead() = %v", err)
	}
	managerUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	managerUser.Memberships = []domain.Membership{{
		CompanyID: 1, Role: domain.RoleDepartmentManager, Active: true,
	}}
	manager := sessionForUser(managerUser)
	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, manager, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("department manager duties page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Петров Иван Алексеевич") {
		t.Error("department manager page does not contain an employee of the managed department")
	}
	if strings.Contains(body, "s.kim@alpha.example") {
		t.Error("department manager page contains an employee of another department")
	}
	if strings.Contains(body, "27.12.2026") {
		t.Error("department manager page contains another department's duty")
	}

	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"5"},
		"date_start":  {"2026-12-28"},
	}, manager, ""))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("manager create for other department status = %d, want 403", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"2"},
		"date_start":  {"2026-12-29"},
		"note":        {"Дежурство отдела"},
	}, manager, ""))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("manager create for own department status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}

	// Another department's duty cannot be edited or deleted by this manager.
	outsideID := strconv.Itoa(outside.ID)
	for name, request := range map[string]*http.Request{
		"edit page": dutyTestRequest(
			http.MethodGet, "/management/duties/"+outsideID+"/edit", nil,
			manager, outsideID,
		),
		"update": dutyTestRequest(
			http.MethodPost, "/management/duties/"+outsideID+"/edit",
			url.Values{"employee_id": {"5"}, "date_start": {"2026-12-28"}},
			manager, outsideID,
		),
		"delete": dutyTestRequest(
			http.MethodPost, "/management/duties/"+outsideID+"/delete", nil,
			manager, outsideID,
		),
	} {
		rec = httptest.NewRecorder()
		switch name {
		case "edit page":
			h.dutyAssignmentEditPage(rec, request)
		case "update":
			h.dutyAssignmentUpdate(rec, request)
		case "delete":
			h.dutyAssignmentDelete(rec, request)
		}
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s for other department status = %d, want 403", name, rec.Code)
		}
	}
	if _, err := h.store.DutyAssignment(ctx, 1, outside.ID); err != nil {
		t.Fatalf("other department's duty was modified: %v", err)
	}
}

func TestDutiesModuleToggleControlsCalendarAndManagement(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	created, err := h.store.CreateDutyAssignment(ctx, 1, 1, domain.DutyAssignmentInput{
		EmployeeID: 2,
		DateStart:  "2026-12-20",
		Note:       "Офис",
	})
	if err != nil {
		t.Fatalf("CreateDutyAssignment() = %v", err)
	}

	rec := httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil, admin, "",
	))
	if rec.Code != http.StatusOK {
		t.Fatalf("calendar page status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, fragment := range []string{
		`id="duty-` + strconv.Itoa(created.ID) + `"`,
		"Дежурство: Петров Иван Алексеевич",
		`value="duties"`,
		`href="/management/duties"`,
		"legend-swatch duty",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("calendar page does not contain %q", fragment)
		}
	}

	// An employee sees the duties layer, but not the management link.
	rec = httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil,
		tagTestSession(t, h, 2), "",
	))
	body = rec.Body.String()
	if !strings.Contains(body, `id="duty-`+strconv.Itoa(created.ID)+`"`) {
		t.Error("employee calendar does not show the duty")
	}
	if strings.Contains(body, `href="/management/duties"`) {
		t.Error("employee calendar must not link duty management")
	}

	// Hiding the duties layer removes the duty from the calendar.
	if err := h.store.UpdateUserCalendarLayers(ctx, 2, domain.CalendarLayerDuties); err != nil {
		t.Fatalf("UpdateUserCalendarLayers() = %v", err)
	}
	rec = httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil,
		tagTestSession(t, h, 2), "",
	))
	body = rec.Body.String()
	if strings.Contains(body, `id="duty-`+strconv.Itoa(created.ID)+`"`) {
		t.Error("hidden duties layer still renders the duty")
	}
	if !strings.Contains(body, `value="duties"`) {
		t.Error("duties layer option disappeared from the layers panel")
	}

	// Disabling the duties module in the organization hides it from the
	// calendar, layer panel, management card and blocks direct management URLs.
	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	settings.DutiesEnabled = false
	if err := h.store.SaveCompanySettings(ctx, "admin", settings); err != nil {
		t.Fatal(err)
	}

	rec = httptest.NewRecorder()
	h.calendarPage(rec, dutyTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil, admin, "",
	))
	body = rec.Body.String()
	for _, fragment := range []string{
		`value="duties"`,
		`id="duty-` + strconv.Itoa(created.ID) + `"`,
		`href="/management/duties"`,
		"legend-swatch duty",
	} {
		if strings.Contains(body, fragment) {
			t.Errorf("calendar page still contains %q when duties are disabled", fragment)
		}
	}

	rec = httptest.NewRecorder()
	h.management(rec, dutyTestRequest(http.MethodGet, "/management", nil, admin, ""))
	if rec.Code != http.StatusOK {
		t.Fatalf("management page status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `href="/management/duties"`) {
		t.Error("management page still links duties when the module is disabled")
	}

	rec = httptest.NewRecorder()
	h.dutyManagementPage(rec, dutyTestRequest(http.MethodGet, "/management/duties", nil, admin, ""))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled duties page status = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.dutyAssignmentCreate(rec, dutyTestRequest(http.MethodPost, "/management/duties/new", url.Values{
		"employee_id": {"2"},
		"date_start":  {"2026-12-21"},
	}, admin, ""))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled duty create status = %d, want 404", rec.Code)
	}
}
