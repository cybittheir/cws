package http

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestVacationsPageRendersForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/vacations", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationsPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Мои отпуска") {
		t.Error("vacations page does not contain the title")
	}
}

func TestVacationCreateFromForm(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	// A future period is allowed either inside the annual window or as a late
	// request after the deadline.
	start := time.Now().AddDate(0, 0, 30)
	end := start.AddDate(0, 0, 7)
	startValue := start.Format("2006-01-02")
	endValue := end.Format("2006-01-02")

	form := url.Values{
		"planned_start": {startValue},
		"planned_end":   {endValue},
		"comment":       {"Летний отпуск"},
		"year":          {strconv.Itoa(start.Year())},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/vacations/new",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationCreate(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	periods, err := h.store.VacationPeriods(context.Background(), 1, start.Year(), 2)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v, want nil", err)
	}
	if len(periods) != 1 {
		t.Fatalf("periods = %d, want 1", len(periods))
	}
	if periods[0].Status != domain.VacationStatusPlanning {
		t.Errorf("status = %q, want planning", periods[0].Status)
	}
}

func TestVacationManagementForbiddenForEmployee(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationManagementPage(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestVacationManagementListsMissingAndUnfixedPlans(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	if _, err = h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	); err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations?year=2027", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationManagementPage(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}
	if !strings.Contains(body, "Без запланированного отпуска") {
		t.Error("management page does not list employees without a plan")
	}
	if !strings.Contains(body, "незафиксированными периодами") {
		t.Error("management page does not list unfixed periods")
	}
	if !strings.Contains(body, "Петров") {
		t.Error("management page does not contain the planned employee")
	}
}

func TestVacationFixMarksPeriodsApproved(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	period, err := h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	form := url.Values{
		"period_ids": {strconv.Itoa(period.ID)},
		"year":       {"2027"},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/management/vacations/fix",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationFix(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	fixed, err := h.store.VacationPeriod(context.Background(), 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v", err)
	}
	if fixed.Status != domain.VacationStatusApproved {
		t.Errorf("status = %q, want approved", fixed.Status)
	}
}

func TestVacationExportIncludesPlanningAndApprovedPeriods(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	approved, err := h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod(approved) = %v", err)
	}
	if _, err = h.store.FixVacationPeriods(context.Background(), 1, 1, []int{approved.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}

	if _, err = h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-08-01",
			PlannedEnd:   "2027-08-10",
		},
	); err != nil {
		t.Fatalf("CreateVacationPeriod(planning) = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations/export.csv?year=2027", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationExportCSV(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if contentType := rec.Header().Get("Content-Type"); !strings.HasPrefix(contentType, "text/csv") {
		t.Errorf("Content-Type = %q, want text/csv", contentType)
	}

	body := rec.Body.String()
	if !strings.Contains(body, "2027-06-01") {
		t.Error("export does not contain the approved period")
	}
	if !strings.Contains(body, "2027-08-01") {
		t.Error("export does not contain the planning period")
	}
	if !strings.Contains(body, "Утверждён") || !strings.Contains(body, "Планируется") {
		t.Errorf("export does not contain period statuses:\n%s", body)
	}
}

func TestVacationImportUploadCSV(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if err = writer.WriteField("year", "2027"); err != nil {
		t.Fatalf("WriteField() = %v", err)
	}

	file, err := writer.CreateFormFile("file", "vacations.csv")
	if err != nil {
		t.Fatalf("CreateFormFile() = %v", err)
	}
	if _, err = file.Write([]byte(
		"Email;Дата начала;Дата окончания\n" +
			"ivan@alpha.example;2027-06-01;2027-06-14\n" +
			"m.sokolova@alpha.example;2027-08-03;2027-08-16\n",
	)); err != nil {
		t.Fatalf("file write = %v", err)
	}
	if err = writer.Close(); err != nil {
		t.Fatalf("multipart close = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/management/vacations/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationImportUpload(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Результат импорта") {
		t.Error("import report page was not rendered")
	}

	periods, err := h.store.VacationPeriods(context.Background(), 1, 2027, 0)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v", err)
	}
	if len(periods) != 2 {
		t.Errorf("stored periods = %d, want 2", len(periods))
	}
}

func TestVacationImportPageOffersLegacyFormat(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations/import?year=2027", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationImportPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}

	body := rec.Body.String()
	if !strings.Contains(body, "Импорт из старой версии сайта") {
		t.Error("import page does not describe the legacy format")
	}
	if !strings.Contains(body, "Импортировать старый формат") {
		t.Error("import page does not contain the legacy import button")
	}
}

func TestVacationImportUploadLegacyCSV(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	if err = writer.WriteField("year", "2027"); err != nil {
		t.Fatalf("WriteField() = %v", err)
	}

	file, err := writer.CreateFormFile("file", "old-vacations.csv")
	if err != nil {
		t.Fatalf("CreateFormFile() = %v", err)
	}
	if _, err = file.Write([]byte(
		"№ Отдела;Сотрудник;Раб. дн.;Клнд. дн.;Клнд. дн.(ТК РФ);Даты (с - по)\n" +
			"13;Петров Иван;=10+10;=14+14;=14+14;05/04/2027 - 18/04/2027;11/10/2027 - 24/10/2027\n",
	)); err != nil {
		t.Fatalf("file write = %v", err)
	}
	if err = writer.Close(); err != nil {
		t.Fatalf("multipart close = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/management/vacations/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationImportUpload(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Результат импорта") {
		t.Error("import report page was not rendered")
	}
	if !strings.Contains(rec.Body.String(), "Петров") {
		t.Error("import report does not contain the matched employee")
	}

	periods, err := h.store.VacationPeriods(context.Background(), 1, 2027, 2)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v", err)
	}
	if len(periods) != 2 {
		t.Errorf("stored periods = %d, want 2", len(periods))
	}
}

func TestVacationImportRejectsUnknownFileType(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	file, err := writer.CreateFormFile("file", "vacations.txt")
	if err != nil {
		t.Fatalf("CreateFormFile() = %v", err)
	}
	_, _ = file.Write([]byte("не таблица"))
	_ = writer.Close()

	req := httptest.NewRequest(http.MethodPost, "/management/vacations/import", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationImportUpload(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body: %s", rec.Code, rec.Body.String())
	}
}

func TestCalendarTeamViewRendersVacations(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	if _, err = h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 3,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	); err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/calendar?view=team&date=2027-01-01", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}
	if !strings.Contains(body, "Диаграмма отпусков") {
		t.Error("team view does not contain the vacation chart")
	}
	if !strings.Contains(body, "m.sokolova") {
		t.Error("team view does not contain the employee vacation")
	}
}

func TestCalendarVacationLayerCanBeHidden(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	if _, err = h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 3,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	); err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	if err = h.store.UpdateUserCalendarLayers(
		context.Background(), 2, domain.CalendarLayerVacations,
	); err != nil {
		t.Fatalf("UpdateUserCalendarLayers() = %v", err)
	}

	user, err = h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID() after layer update = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/calendar?view=month&date=2027-06-10", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.calendarPage(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "m.sokolova") {
		t.Error("hidden vacation layer is still rendered")
	}
}

func TestCalendarOwnVacationVisibleThroughPersonalOrVacationLayer(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	own, err := h.store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	})
	if err != nil {
		t.Fatalf("create own vacation: %v", err)
	}
	colleague, err := h.store.CreateVacationPeriod(ctx, 1, 1, 3, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	})
	if err != nil {
		t.Fatalf("create colleague vacation: %v", err)
	}

	ownName := own.FullName()
	colleagueName := colleague.FullName()

	cases := []struct {
		name      string
		hidden    string
		wantOwn   bool
		wantOther bool
	}{
		{
			name:      "all layers visible",
			hidden:    "",
			wantOwn:   true,
			wantOther: true,
		},
		{
			name:      "only personal layer",
			hidden:    domain.CalendarLayerVacations,
			wantOwn:   true,
			wantOther: false,
		},
		{
			name:      "only vacations layer",
			hidden:    domain.CalendarLayerPersonal,
			wantOwn:   true,
			wantOther: true,
		},
		{
			name:      "personal and vacations hidden",
			hidden:    domain.CalendarLayerPersonal + "," + domain.CalendarLayerVacations,
			wantOwn:   false,
			wantOther: false,
		},
	}

	for _, tc := range cases {
		if err := h.store.UpdateUserCalendarLayers(ctx, user.ID, tc.hidden); err != nil {
			t.Fatalf("%s: UpdateUserCalendarLayers() = %v", tc.name, err)
		}

		updated, err := h.store.UserByID(ctx, user.ID)
		if err != nil {
			t.Fatalf("%s: UserByID() = %v", tc.name, err)
		}

		req := httptest.NewRequest(http.MethodGet, "/calendar?view=month&date=2027-06-10", nil)
		req = addTestUser(req, sessionForUser(updated), "csrf-token")

		rec := httptest.NewRecorder()
		h.calendarPage(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200; body: %s", tc.name, rec.Code, rec.Body.String())
		}

		body := rec.Body.String()
		if gotOwn := strings.Contains(body, "Мой отпуск"); gotOwn != tc.wantOwn {
			t.Errorf("%s: own vacation shown = %v, want %v", tc.name, gotOwn, tc.wantOwn)
		}
		if ownName == "" || ownName == colleagueName {
			t.Fatalf("unexpected vacation names: own=%q colleague=%q", ownName, colleagueName)
		}
		if gotOther := strings.Contains(body, colleagueName); gotOther != tc.wantOther {
			t.Errorf("%s: colleague vacation shown = %v, want %v", tc.name, gotOther, tc.wantOther)
		}
	}
}

func TestVacationResolveAllowsDepartmentManager(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	if err := h.store.SetDepartmentHead(ctx, 1, 1, 1, 1); err != nil {
		t.Fatalf("SetDepartmentHead() = %v", err)
	}

	user, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	user.Memberships = []domain.Membership{{
		CompanyID: 1,
		Role:      domain.RoleDepartmentManager,
		Active:    true,
	}}

	period, err := h.store.CreateVacationPeriod(
		ctx, 1, 1, 3,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}
	if _, err = h.store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}
	if err = h.store.RequestVacationCancel(
		ctx, 2, 1, 3, period.ID, "отпуск",
	); err != nil {
		t.Fatalf("RequestVacationCancel() = %v", err)
	}

	form := url.Values{
		"decision": {"approve"},
		"comment":  {"Согласовано"},
		"year":     {"2027"},
	}
	req := httptest.NewRequest(
		http.MethodPost,
		"/management/vacations/"+strconv.Itoa(period.ID)+"/resolve",
		strings.NewReader(form.Encode()),
	)
	req.SetPathValue("id", strconv.Itoa(period.ID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationResolve(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	resolved, err := h.store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v", err)
	}
	if resolved.Status != domain.VacationStatusCancelled {
		t.Errorf("status = %q, want cancelled", resolved.Status)
	}
	if resolved.ManagerComment != "Согласовано" {
		t.Errorf("ManagerComment = %q, want Согласовано", resolved.ManagerComment)
	}
}

func TestVacationResolveRejectsOtherDepartmentManager(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	// Employee 4 manages department 2 and has no user account, employee 2 is
	// in department 1. A department manager must not resolve other departments.
	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	user.Memberships = []domain.Membership{{
		CompanyID: 1,
		Role:      domain.RoleDepartmentManager,
		Active:    true,
	}}
	session := sessionForUser(user)

	period, err := h.store.CreateVacationPeriod(
		context.Background(), 1, 1, 3,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}
	if _, err = h.store.FixVacationPeriods(context.Background(), 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}
	if err = h.store.RequestVacationCancel(
		context.Background(), 2, 1, 3, period.ID, "отпуск",
	); err != nil {
		t.Fatalf("RequestVacationCancel() = %v", err)
	}

	form := url.Values{"decision": {"approve"}}
	req := httptest.NewRequest(
		http.MethodPost,
		"/management/vacations/"+strconv.Itoa(period.ID)+"/resolve",
		strings.NewReader(form.Encode()),
	)
	req.SetPathValue("id", strconv.Itoa(period.ID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, session, "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationResolve(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body: %s", rec.Code, rec.Body.String())
	}
}

func TestVacationManagementShowsComments(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	user, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	ctx := context.Background()

	period, err := h.store.CreateVacationPeriod(
		ctx, 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
			Comment:      "Планирую летом",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}
	if _, err = h.store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}
	if err = h.store.RequestVacationCancel(
		ctx, 2, 1, 2, period.ID, "Нужно перенести",
	); err != nil {
		t.Fatalf("RequestVacationCancel() = %v", err)
	}
	if err = h.store.ResolveVacationRequest(
		ctx, 1, 1, period.ID, false, "Оставить как есть",
	); err != nil {
		t.Fatalf("ResolveVacationRequest() = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations?year=2027", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationManagementPage(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}
	for _, comment := range []string{
		"Планирую летом",
		"Нужно перенести",
		"Оставить как есть",
	} {
		if !strings.Contains(body, comment) {
			t.Errorf("management page does not contain comment %q", comment)
		}
	}
}

func TestVacationManagementDepartmentManagerSeesOwnDepartmentsOnly(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	if err := h.store.SetDepartmentHead(ctx, 1, 1, 1, 1); err != nil {
		t.Fatalf("SetDepartmentHead() = %v", err)
	}

	for _, employeeID := range []int{2, 5} {
		if _, err := h.store.CreateVacationPeriod(
			ctx, 1, 1, employeeID,
			domain.VacationPeriodInput{
				PlannedStart: "2027-06-01",
				PlannedEnd:   "2027-06-14",
			},
		); err != nil {
			t.Fatalf("CreateVacationPeriod(employee %d) = %v", employeeID, err)
		}
	}

	user, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	user.Memberships = []domain.Membership{{
		CompanyID: 1,
		Role:      domain.RoleDepartmentManager,
		Active:    true,
	}}

	req := httptest.NewRequest(http.MethodGet, "/management/vacations?year=2027", nil)
	req = addTestUser(req, sessionForUser(user), "csrf-token")

	rec := httptest.NewRecorder()
	h.vacationManagementPage(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", rec.Code, body)
	}
	if !strings.Contains(body, "Петров") {
		t.Error("manager page does not contain an employee of the managed department")
	}
	if strings.Contains(body, "Ким") {
		t.Error("manager page contains an employee of another department")
	}
	if !strings.Contains(body, "ИТ-служба") {
		t.Error("manager page does not list the managed department")
	}
	if strings.Contains(body, "Отдел продаж") {
		t.Error("manager page lists a department they do not manage")
	}
}

func TestVacationManagementAdminDeleteConfirmedCurrentYear(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID(admin) = %v", err)
	}
	adminSession := sessionForUser(admin)

	period, err := h.store.CreateVacationPeriod(
		ctx, 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2026-12-01",
			PlannedEnd:   "2026-12-10",
			Comment:      "ошибочный импорт",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}
	if _, err = h.store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v", err)
	}
	if err = h.store.ConfirmVacationPeriod(ctx, 2, 1, 2, period.ID); err != nil {
		t.Fatalf("ConfirmVacationPeriod() = %v", err)
	}

	deleteAction := `formaction="/management/vacations/` + strconv.Itoa(period.ID) + `/delete"`

	req := httptest.NewRequest(http.MethodGet, "/management/vacations?year=2026", nil)
	req = addTestUser(req, adminSession, "csrf-token")
	rec := httptest.NewRecorder()
	h.vacationManagementPage(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("management page status = %d, want 200; body: %s", rec.Code, body)
	}
	for _, want := range []string{deleteAction, "Удалить", "исправить ошибки импорта"} {
		if !strings.Contains(body, want) {
			t.Errorf("administrator management page does not contain %q", want)
		}
	}

	// HR and department managers do not receive the admin delete tool.
	for name, role := range map[string]domain.Role{
		"HR":                 domain.RoleHR,
		"department manager": domain.RoleDepartmentManager,
	} {
		otherSession := adminSession
		otherSession.Membership = &domain.Membership{
			CompanyID: 1, Role: role, Active: true,
		}

		req = httptest.NewRequest(http.MethodGet, "/management/vacations?year=2026", nil)
		req = addTestUser(req, otherSession, "csrf-token")
		rec = httptest.NewRecorder()
		h.vacationManagementPage(rec, req)

		body = rec.Body.String()
		if rec.Code != http.StatusOK {
			t.Fatalf("%s management page status = %d, want 200", name, rec.Code)
		}
		if strings.Contains(body, deleteAction) {
			t.Errorf("%s management page must not contain the administrator delete action", name)
		}
	}

	form := url.Values{"year": {"2026"}}
	req = httptest.NewRequest(
		http.MethodPost,
		"/management/vacations/"+strconv.Itoa(period.ID)+"/delete",
		strings.NewReader(form.Encode()),
	)
	req.SetPathValue("id", strconv.Itoa(period.ID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, adminSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.vacationAdminDelete(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("admin delete status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location !=
		"/management/vacations?year=2026&status=deleted_by_admin" {
		t.Errorf("admin delete Location = %q", location)
	}

	deleted, err := h.store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v", err)
	}
	if deleted.Status != domain.VacationStatusCancelled || deleted.Published() {
		t.Errorf("deleted period = %+v, want cancelled and unpublished", deleted)
	}
	history, err := h.store.VacationHistory(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationHistory() = %v", err)
	}
	last := history[len(history)-1]
	if last.Action != domain.VacationActionDeleted || last.ActorUserID != 1 {
		t.Errorf("last history entry = %+v, want admin deletion", last)
	}

	// Repeating the action after the period is cancelled reports a failure
	// notice instead of changing anything else.
	req = httptest.NewRequest(
		http.MethodPost,
		"/management/vacations/"+strconv.Itoa(period.ID)+"/delete",
		strings.NewReader(form.Encode()),
	)
	req.SetPathValue("id", strconv.Itoa(period.ID))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, adminSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.vacationAdminDelete(rec, req)
	if rec.Code != http.StatusSeeOther ||
		!strings.Contains(rec.Header().Get("Location"), "status=delete_failed") {
		t.Errorf("repeated admin delete response = %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestVacationAdminDeleteForbiddenForNonAdmins(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID(admin) = %v", err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee) = %v", err)
	}

	period, err := h.store.CreateVacationPeriod(
		ctx, 1, 1, 2,
		domain.VacationPeriodInput{
			PlannedStart: "2027-06-01",
			PlannedEnd:   "2027-06-14",
		},
	)
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v", err)
	}

	adminSession := sessionForUser(admin)
	sessions := map[string]domain.SessionContext{
		"HR":                 adminSession,
		"department manager": adminSession,
		"employee":           sessionForUser(employee),
	}
	for name, role := range map[string]domain.Role{
		"HR":                 domain.RoleHR,
		"department manager": domain.RoleDepartmentManager,
	} {
		session := adminSession
		session.Membership = &domain.Membership{
			CompanyID: 1, Role: role, Active: true,
		}
		sessions[name] = session
	}

	for name, session := range sessions {
		form := url.Values{"year": {"2027"}}
		req := httptest.NewRequest(
			http.MethodPost,
			"/management/vacations/"+strconv.Itoa(period.ID)+"/delete",
			strings.NewReader(form.Encode()),
		)
		req.SetPathValue("id", strconv.Itoa(period.ID))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req = addTestUser(req, session, "csrf-token")
		rec := httptest.NewRecorder()
		h.vacationAdminDelete(rec, req)

		if rec.Code != http.StatusForbidden {
			t.Errorf("%s admin delete status = %d, want 403", name, rec.Code)
		}
	}

	current, err := h.store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v", err)
	}
	if current.Status != domain.VacationStatusPlanning {
		t.Errorf("period status after forbidden requests = %q, want planning", current.Status)
	}
}
