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

func tagTestSession(t *testing.T, h *Handler, userID int) domain.SessionContext {
	t.Helper()

	user, err := h.store.UserByID(context.Background(), userID)
	if err != nil {
		t.Fatalf("UserByID(%d) = %v", userID, err)
	}

	return sessionForUser(user)
}

func tagFormRequest(method, target string, form url.Values) *http.Request {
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

	return req
}

func TestTagManagementOnPositionsPage(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	createReq := tagFormRequest(
		http.MethodPost, "/management/positions/tags", url.Values{"name": {"топ"}},
	)
	createReq = addTestUser(createReq, admin, "csrf-token")
	rec := httptest.NewRecorder()
	h.tagCreate(rec, createReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	tags, err := h.store.Tags(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0].Name != "топ" {
		t.Fatalf("tags after create = %+v", tags)
	}

	duplicateReq := tagFormRequest(
		http.MethodPost, "/management/positions/tags", url.Values{"name": {"ТОП"}},
	)
	duplicateReq = addTestUser(duplicateReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.tagCreate(rec, duplicateReq)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("duplicate status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgTagNameTaken) {
		t.Error("duplicate response does not contain the tag name error")
	}

	listReq := httptest.NewRequest(http.MethodGet, "/management/positions", nil)
	listReq = addTestUser(listReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.positionsList(rec, listReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("positions list status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, fragment := range []string{
		`action="/management/positions/tags"`,
		"Теги сотрудников",
		"топ",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("positions page does not contain %q", fragment)
		}
	}

	renameReq := tagFormRequest(
		http.MethodPost,
		"/management/positions/tags/"+strconv.Itoa(tags[0].ID)+"/rename",
		url.Values{"name": {"ТОП-менеджеры"}},
	)
	renameReq.SetPathValue("id", strconv.Itoa(tags[0].ID))
	renameReq = addTestUser(renameReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.tagRename(rec, renameReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("rename status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	tags, err = h.store.Tags(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 1 || tags[0].Name != "ТОП-менеджеры" {
		t.Fatalf("tags after rename = %+v", tags)
	}

	employee := tagTestSession(t, h, 2)
	forbiddenReq := tagFormRequest(
		http.MethodPost, "/management/positions/tags", url.Values{"name": {"запрещённый"}},
	)
	forbiddenReq = addTestUser(forbiddenReq, employee, "csrf-token")
	rec = httptest.NewRecorder()
	h.tagCreate(rec, forbiddenReq)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("employee tag create status = %d, want 403", rec.Code)
	}

	deleteReq := httptest.NewRequest(
		http.MethodPost,
		"/management/positions/tags/"+strconv.Itoa(tags[0].ID)+"/delete",
		nil,
	)
	deleteReq.SetPathValue("id", strconv.Itoa(tags[0].ID))
	deleteReq = addTestUser(deleteReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.tagDelete(rec, deleteReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("delete status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	tags, err = h.store.Tags(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(tags) != 0 {
		t.Fatalf("tags after delete = %+v", tags)
	}
}

func TestAccountEditAssignsTags(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	tagID, err := h.store.CreateTag(ctx, 1, 1, "топ")
	if err != nil {
		t.Fatal(err)
	}

	getReq := httptest.NewRequest(http.MethodGet, "/accounts/2/edit", nil)
	getReq.SetPathValue("id", "2")
	getReq = addTestUser(getReq, admin, "csrf-token")
	rec := httptest.NewRecorder()
	h.accountEdit(rec, getReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("account edit status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if body := rec.Body.String(); !strings.Contains(body, `name="tag_ids"`) || !strings.Contains(body, "топ") {
		t.Fatal("account edit form does not render tag checkboxes")
	}

	account, err := h.store.Account(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	accountForm := func(tagIDs ...string) url.Values {
		values := url.Values{
			"email":             {account.Email},
			"first_name":        {account.FirstName},
			"last_name":         {account.LastName},
			"middle_name":       {account.MiddleName},
			"position_id":       {strconv.Itoa(account.PositionID)},
			"city":              {account.City},
			"work_email":        {account.WorkEmail},
			"internal_phone":    {account.InternalPhone},
			"mobile_phone":      {account.MobilePhone},
			"personal_email":    {account.PersonalEmail},
			"telegram_username": {account.TelegramUsername},
			"department_id":     {strconv.Itoa(account.DepartmentID)},
			"role":              {string(account.Role)},
			"active":            {"1"},
			"show_in_directory": {"1"},
		}
		if len(tagIDs) > 0 {
			values["tag_ids"] = tagIDs
		}
		return values
	}

	updateReq := tagFormRequest(
		http.MethodPost,
		"/accounts/2/edit",
		accountForm(strconv.Itoa(tagID)),
	)
	updateReq.SetPathValue("id", "2")
	updateReq = addTestUser(updateReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.accountUpdate(rec, updateReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("account update status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); strings.Contains(location, "tags=error") {
		t.Fatalf("account update reported tag failure: %q", location)
	}

	employeeTags, err := h.store.EmployeeTags(ctx, 1, account.EmployeeID)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 1 || employeeTags[0].ID != tagID {
		t.Fatalf("assigned employee tags = %+v", employeeTags)
	}

	getReq = httptest.NewRequest(http.MethodGet, "/accounts/2/edit", nil)
	getReq.SetPathValue("id", "2")
	getReq = addTestUser(getReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.accountEdit(rec, getReq)

	checked := `name="tag_ids" value="` + strconv.Itoa(tagID) + `" checked`
	if !strings.Contains(rec.Body.String(), checked) {
		t.Error("account edit form does not show the assigned tag as checked")
	}

	clearReq := tagFormRequest(http.MethodPost, "/accounts/2/edit", accountForm())
	clearReq.SetPathValue("id", "2")
	clearReq = addTestUser(clearReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.accountUpdate(rec, clearReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("clear tags status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	employeeTags, err = h.store.EmployeeTags(ctx, 1, account.EmployeeID)
	if err != nil {
		t.Fatal(err)
	}
	if len(employeeTags) != 0 {
		t.Fatalf("tags must be cleared: %+v", employeeTags)
	}
}

func TestDirectoryFiltersByTag(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	tagID, err := h.store.CreateTag(ctx, 1, 1, "топ")
	if err != nil {
		t.Fatal(err)
	}
	if err = h.store.SetEmployeeTags(ctx, 1, 1, 1, []int{tagID}); err != nil {
		t.Fatal(err)
	}

	filteredReq := httptest.NewRequest(
		http.MethodGet, "/directory?tag="+strconv.Itoa(tagID), nil,
	)
	filteredReq = addTestUser(filteredReq, admin, "csrf-token")
	rec := httptest.NewRecorder()
	h.directory(rec, filteredReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("directory status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, `href="/directory/employees/1"`) {
		t.Error("tagged employee is missing from the filtered directory")
	}
	if strings.Contains(body, `href="/directory/employees/2"`) {
		t.Error("untagged employee must be hidden by the tag filter")
	}
	if !strings.Contains(body, "#топ") || !strings.Contains(body, `name="tag"`) {
		t.Error("directory page does not render the tag filter or tag badge")
	}

	allReq := httptest.NewRequest(http.MethodGet, "/directory", nil)
	allReq = addTestUser(allReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.directory(rec, allReq)

	body = rec.Body.String()
	if !strings.Contains(body, `href="/directory/employees/1"`) ||
		!strings.Contains(body, `href="/directory/employees/2"`) {
		t.Error("directory without a tag filter must list all employees")
	}
}

func TestDirectoryHidesTagsFromNonAdminRoles(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	tagID, err := h.store.CreateTag(ctx, 1, 1, "⮯")
	if err != nil {
		t.Fatal(err)
	}
	if err = h.store.SetEmployeeTags(ctx, 1, 1, 1, []int{tagID}); err != nil {
		t.Fatal(err)
	}

	// Department manager and ordinary employee must not see tags or the tag
	// filter, and a manual ?tag= filter must not be applied for them.
	deptManagerUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	deptManagerUser.Memberships = []domain.Membership{{
		CompanyID: 1, Role: domain.RoleDepartmentManager, Active: true,
	}}
	for name, session := range map[string]domain.SessionContext{
		"department manager": sessionForUser(deptManagerUser),
		"employee":           tagTestSession(t, h, 2),
	} {
		req := httptest.NewRequest(
			http.MethodGet, "/directory?tag="+strconv.Itoa(tagID), nil,
		)
		req = addTestUser(req, session, "csrf-token")
		rec := httptest.NewRecorder()
		h.directory(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s directory status = %d, want 200", name, rec.Code)
		}
		body := rec.Body.String()
		for _, hidden := range []string{"#⮯", `name="tag"`, "Все теги"} {
			if strings.Contains(body, hidden) {
				t.Errorf("%s directory still contains hidden tag element %q", name, hidden)
			}
		}
		if !strings.Contains(body, `href="/directory/employees/1"`) ||
			!strings.Contains(body, `href="/directory/employees/2"`) {
			t.Errorf("%s directory tag query must be ignored and show all employees", name)
		}
	}

	// Administrator and manager (HR) still see tags and can filter by them.
	admin := tagTestSession(t, h, 1)
	hrUser, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	hrUser.Memberships = []domain.Membership{{
		CompanyID: 1, Role: domain.RoleHR, Active: true,
	}}
	for name, session := range map[string]domain.SessionContext{
		"administrator": admin,
		"manager":       sessionForUser(hrUser),
	} {
		req := httptest.NewRequest(
			http.MethodGet, "/directory?tag="+strconv.Itoa(tagID), nil,
		)
		req = addTestUser(req, session, "csrf-token")
		rec := httptest.NewRecorder()
		h.directory(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s directory status = %d, want 200", name, rec.Code)
		}
		body := rec.Body.String()
		for _, visible := range []string{"#⮯", `name="tag"`, "Все теги"} {
			if !strings.Contains(body, visible) {
				t.Errorf("%s directory does not contain %q", name, visible)
			}
		}
		if strings.Contains(body, `href="/directory/employees/2"`) {
			t.Errorf("%s tag filter must hide untagged employee", name)
		}
	}
}

func TestCalendarTeamFiltersByTag(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	tagID, err := h.store.CreateTag(ctx, 1, 1, "топ")
	if err != nil {
		t.Fatal(err)
	}
	if err = h.store.SetEmployeeTags(ctx, 1, 1, 1, []int{tagID}); err != nil {
		t.Fatal(err)
	}

	for _, employeeID := range []int{1, 2} {
		if _, err = h.store.CreateVacationPeriod(
			ctx, 1, 1, employeeID,
			domain.VacationPeriodInput{
				PlannedStart: "2027-06-01",
				PlannedEnd:   "2027-06-14",
			},
		); err != nil {
			t.Fatal(err)
		}
	}

	filteredReq := httptest.NewRequest(
		http.MethodGet,
		"/calendar?view=team&date=2027-06-01&tag="+strconv.Itoa(tagID),
		nil,
	)
	filteredReq = addTestUser(filteredReq, admin, "csrf-token")
	rec := httptest.NewRecorder()
	h.calendarPage(rec, filteredReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("team calendar status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "Петрова Анна") {
		t.Error("tagged employee is missing from the filtered vacation chart")
	}
	if strings.Contains(body, "Петров Иван") {
		t.Error("untagged employee must be hidden by the tag filter")
	}
	if strings.Contains(body, `class="vacation-gantt-bar status-planning overlap"`) {
		t.Error("overlap must be calculated only among employees matching the tag")
	}
	if !strings.Contains(body, `class="vacation-gantt-bar status-planning"`) {
		t.Error("tagged employee vacation bar is missing")
	}
	if !strings.Contains(body, "тег «топ»") {
		t.Error("vacation chart title does not mention the selected tag")
	}

	allReq := httptest.NewRequest(
		http.MethodGet, "/calendar?view=team&date=2027-06-01", nil,
	)
	allReq = addTestUser(allReq, admin, "csrf-token")
	rec = httptest.NewRecorder()
	h.calendarPage(rec, allReq)

	body = rec.Body.String()
	if !strings.Contains(body, "Петрова Анна") || !strings.Contains(body, "Петров Иван") {
		t.Error("unfiltered vacation chart must show all employees")
	}
	if !strings.Contains(body, `class="vacation-gantt-bar status-planning overlap"`) {
		t.Error("overlapping vacations must be marked without a tag filter")
	}
}
