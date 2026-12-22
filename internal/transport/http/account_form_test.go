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
	"corporate-workspace/internal/repository"
)

func accountFormRequest(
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

func TestAccountCardLayoutRemovedProfileFieldsAndRoleHints(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	configureCompanyMattermost(t, h, "https://mattermost.example.com")
	if _, err := h.store.CreateTag(context.Background(), 1, 1, "Топ"); err != nil {
		t.Fatal(err)
	}
	admin := tagTestSession(t, h, 1)

	req := accountFormRequest(
		http.MethodGet, "/accounts/2/edit", nil, admin, "2",
	)
	rec := httptest.NewRecorder()
	h.accountEdit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("account edit status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()

	for _, present := range []string{
		`class="form-column"`,
		`name="email"`,
		`value="ivan@alpha.example"`,
		`name="last_name"`,
		`name="first_name"`,
		`name="middle_name"`,
		`name="city"`,
		`name="role"`,
		`name="department_id"`,
		`name="position_id"`,
		`name="work_email"`,
		`name="internal_phone"`,
		`name="mattermost_username"`,
		`name="tag_ids"`,
		`id="role-hint"`,
		"data-description=",
		"Свой профиль, справочник, календарь",
		"Личный email, мобильный телефон, Telegram и их видимость сотрудник",
	} {
		if !strings.Contains(body, present) {
			t.Errorf("account edit page does not contain %q", present)
		}
	}
	if strings.Contains(body, "readonly") {
		t.Error("company administrator must be able to edit the login email")
	}
	for _, removed := range []string{
		`name="telegram_username"`,
		`name="personal_email"`,
		`name="mobile_phone"`,
		`name="show_personal_email"`,
	} {
		if strings.Contains(body, removed) {
			t.Errorf("account edit page must not contain profile-only field %q", removed)
		}
	}

	// Column 1: last, first, middle, city, role. Column 2: department,
	// position, work email, internal phone, Mattermost.
	ordered := []string{
		`name="last_name"`,
		`name="first_name"`,
		`name="middle_name"`,
		`name="city"`,
		`name="role"`,
		`name="department_id"`,
		`name="position_id"`,
		`name="work_email"`,
		`name="internal_phone"`,
		`name="mattermost_username"`,
	}
	lastPos := -1
	for _, marker := range ordered {
		pos := strings.Index(body, marker)
		if pos < 0 {
			t.Fatalf("account edit page has no %s", marker)
		}
		if lastPos >= 0 && pos <= lastPos {
			t.Errorf("account field %s is out of order", marker)
		}
		lastPos = pos
	}

	// HR keeps the login email read-only.
	hr := tagTestSession(t, h, 1)
	hr.Membership.Role = domain.RoleHR
	req = accountFormRequest(
		http.MethodGet, "/accounts/2/edit", nil, hr, "2",
	)
	rec = httptest.NewRecorder()
	h.accountEdit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("HR account edit status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "readonly") {
		t.Error("HR account form must render the login email read-only")
	}

	// New account form also omits the moved profile-only fields and keeps
	// role hints and Mattermost.
	req = accountFormRequest(http.MethodGet, "/accounts/new", nil, admin, "")
	rec = httptest.NewRecorder()
	h.accountNew(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("account new status = %d, want 200; body:\n%s", rec.Code, rec.Body.String())
	}
	body = rec.Body.String()
	for _, present := range []string{
		`class="form-column"`,
		"Рабочий email (он же логин)",
		`id="role-hint"`,
		"Свой профиль, справочник, календарь",
		`name="mattermost_username"`,
	} {
		if !strings.Contains(body, present) {
			t.Errorf("new account page does not contain %q", present)
		}
	}
	for _, removed := range []string{
		`name="telegram_username"`,
		`name="personal_email"`,
		`name="mobile_phone"`,
		`name="show_personal_email"`,
	} {
		if strings.Contains(body, removed) {
			t.Errorf("new account page must not contain profile-only field %q", removed)
		}
	}

	// Linking an existing account also has no profile visibility checkbox.
	linkReq := accountFormRequest(http.MethodGet, "/accounts/link", nil, admin, "")
	linkRec := httptest.NewRecorder()
	h.accountLinkNew(linkRec, linkReq)
	if linkRec.Code != http.StatusOK {
		t.Fatalf("account link status = %d, want 200", linkRec.Code)
	}
	if strings.Contains(linkRec.Body.String(), `name="show_personal_email"`) {
		t.Error("account link page must not contain the profile visibility checkbox")
	}
}

func TestAccountUpdateChangesLoginEmailAndPreservesProfileFields(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := tagTestSession(t, h, 1)

	entry, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.UpdateOwnContacts(
		ctx, 2, 1, 1,
		repository.ContactUpdate{
			MobilePhone:       "+7 999 111-22-33",
			PersonalEmail:     "ivan.personal@example.com",
			TelegramUsername:  "ivan_tg",
			ShowPersonalEmail: true,
			Version:           entry.Employee.Version,
		},
	); err != nil {
		t.Fatalf("UpdateOwnContacts() = %v", err)
	}

	account, err := h.store.Account(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	accountForm := func(email string) url.Values {
		return url.Values{
			"email":               {email},
			"last_name":           {"Петров"},
			"first_name":          {"Иван"},
			"middle_name":         {"Алексеевич"},
			"city":                {"Владивосток"},
			"position_id":         {strconv.Itoa(account.PositionID)},
			"work_email":          {account.WorkEmail},
			"internal_phone":      {"205"},
			"department_id":       {strconv.Itoa(account.DepartmentID)},
			"role":                {string(account.Role)},
			"active":              {"1"},
			"show_in_directory":   {"1"},
			"mattermost_username": {account.MattermostUsername},
		}
	}

	// Company administrator changes the login email; profile-only fields
	// posted by old clients or omitted from the form must stay intact.
	form := accountForm("ivan.new@alpha.example")
	form.Set("mobile_phone", "should-not-be-saved")
	form.Set("personal_email", "should-not-be-saved@example.com")
	form.Set("telegram_username", "should_not_be_saved")
	form.Set("show_personal_email", "1")

	rec := httptest.NewRecorder()
	h.accountUpdate(rec, accountFormRequest(
		http.MethodPost, "/accounts/2/edit", form, admin, "2",
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("account update status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/accounts/2/edit?updated=1" {
		t.Errorf("Location = %q, want updated account page", location)
	}

	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Email != "ivan.new@alpha.example" {
		t.Fatalf("updated login email = %q", updated.Email)
	}
	if updated.MobilePhone != "+7 999 111-22-33" ||
		updated.PersonalEmail != "ivan.personal@example.com" ||
		updated.TelegramUsername != "ivan_tg" {
		t.Fatalf("profile-only fields were overwritten: %+v", updated)
	}
	employee, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !employee.Employee.ShowPersonalEmail {
		t.Fatal("profile-only show personal email flag was overwritten")
	}
	if updated.Name != "Петров Иван Алексеевич" {
		t.Fatalf("full name after account update = %q", updated.Name)
	}
	if _, err := h.store.Authenticate(ctx, "ivan.new@alpha.example", "demo"); err != nil {
		t.Fatalf("login with the new email failed: %v", err)
	}

	// HR cannot change the login email.
	hr := tagTestSession(t, h, 1)
	hr.Membership.Role = domain.RoleHR
	rec = httptest.NewRecorder()
	h.accountUpdate(rec, accountFormRequest(
		http.MethodPost, "/accounts/2/edit", accountForm("hacked@alpha.example"), hr, "2",
	))
	if rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), msgAccountForbidden) {
		t.Fatalf("HR email change status = %d, want 400 with forbidden message; body:\n%s",
			rec.Code, rec.Body.String())
	}
	afterHR, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if afterHR.Email != "ivan.new@alpha.example" {
		t.Fatalf("HR changed login email to %q", afterHR.Email)
	}

	// Duplicate login email is rejected with a clear message.
	rec = httptest.NewRecorder()
	h.accountUpdate(rec, accountFormRequest(
		http.MethodPost, "/accounts/2/edit", accountForm("admin@alpha.example"), admin, "2",
	))
	if rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), msgLoginEmailAlreadyUsed) {
		t.Fatalf("duplicate email status = %d, want 400 with message; body:\n%s",
			rec.Code, rec.Body.String())
	}
	afterDuplicate, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if afterDuplicate.Email != "ivan.new@alpha.example" {
		t.Fatalf("duplicate email changed login email to %q", afterDuplicate.Email)
	}
}
