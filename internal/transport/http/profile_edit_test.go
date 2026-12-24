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
	"corporate-workspace/internal/service"
)

func profileEditPost(
	t *testing.T,
	h *Handler,
	session domain.SessionContext,
	form url.Values,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(
		http.MethodPost,
		"/profile/edit",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, session, "valid-csrf")
	rec := httptest.NewRecorder()
	h.update(rec, req)

	return rec
}

func TestProfileEditAllowsChangingFullName(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	session := tagTestSession(t, h, 2)

	getReq := httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	getReq = addTestUser(getReq, session, "valid-csrf")
	getRec := httptest.NewRecorder()
	h.edit(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("profile edit status = %d, want 200; body:\n%s", getRec.Code, getRec.Body.String())
	}
	body := getRec.Body.String()
	for _, fragment := range []string{
		"Личные данные",
		"Контакты",
		"не обязательно",
		"Показывать коллегам, когда у меня день рождения",
		"Показывать личный email в справочнике",
		`name="last_name"`,
		`value="Петров"`,
		`name="first_name"`,
		`value="Иван"`,
		`name="middle_name"`,
		`value="Алексеевич"`,
		`name="birthday"`,
		`name="show_birthday"`,
		`name="mobile_phone"`,
		`name="personal_email"`,
		`name="show_personal_email"`,
		`name="telegram_username"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("profile edit form does not contain %q", fragment)
		}
	}
	if strings.Contains(body, `name="mattermost_username"`) {
		t.Error("profile edit form must not contain Mattermost, it is edited in the account card")
	}

	ordered := []string{
		`name="last_name"`,
		`name="first_name"`,
		`name="middle_name"`,
		`name="birthday"`,
		`name="show_birthday"`,
		`name="mobile_phone"`,
		`name="personal_email"`,
		`name="show_personal_email"`,
		`name="telegram_username"`,
	}
	lastPos := -1
	for _, marker := range ordered {
		pos := strings.Index(body, marker)
		if pos < 0 || pos <= lastPos {
			t.Fatalf("profile edit field %s is missing or out of order", marker)
		}
		lastPos = pos
	}

	entry, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	rec := profileEditPost(t, h, session, url.Values{
		"version":     {strconv.Itoa(entry.Employee.Version)},
		"last_name":   {"  Новиков  "},
		"first_name":  {" Пётр "},
		"middle_name": {" Сергеевич "},
	})
	if rec.Code != http.StatusSeeOther ||
		rec.Header().Get("Location") != "/profile?saved=1" {
		t.Fatalf("profile update status = %d Location = %q; body:\n%s",
			rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}

	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if updated.LastName != "Новиков" || updated.FirstName != "Пётр" ||
		updated.MiddleName != "Сергеевич" ||
		updated.Name != "Новиков Пётр Сергеевич" {
		t.Fatalf("updated user name = %+v", updated)
	}

	// The new name is reflected in the profile and directory card.
	profileReq := httptest.NewRequest(http.MethodGet, "/profile", nil)
	profileReq = addTestUser(profileReq, tagTestSession(t, h, 2), "valid-csrf")
	profileRec := httptest.NewRecorder()
	h.profile(profileRec, profileReq)
	if profileRec.Code != http.StatusOK ||
		!strings.Contains(profileRec.Body.String(), "Новиков Пётр Сергеевич") {
		t.Fatalf("profile page does not show the updated name: status=%d body:\n%s",
			profileRec.Code, profileRec.Body.String())
	}

	entry, err = h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	// Empty surname or name is rejected and does not change the stored name.
	for _, invalid := range []map[string]string{
		{"last_name": "", "first_name": "Пётр", "middle_name": ""},
		{"last_name": "Новиков", "first_name": "   ", "middle_name": ""},
		{"last_name": "Новиков", "first_name": "Пётр", "middle_name": strings.Repeat("а", 101)},
	} {
		form := url.Values{"version": {strconv.Itoa(entry.Employee.Version)}}
		for key, value := range invalid {
			form.Set(key, value)
		}
		rec = profileEditPost(t, h, tagTestSession(t, h, 2), form)
		if rec.Code != http.StatusOK {
			t.Fatalf("invalid name %v status = %d, want 200; body:\n%s", invalid, rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "Данные не сохранены") {
			t.Errorf("invalid name %v response does not show validation message", invalid)
		}
		user, err := h.store.UserByID(ctx, 2)
		if err != nil {
			t.Fatal(err)
		}
		if user.LastName != "Новиков" || user.FirstName != "Пётр" || user.MiddleName != "Сергеевич" {
			t.Fatalf("invalid name %v changed stored user: %+v", invalid, user)
		}
	}

	// Older forms without name fields still update contacts and keep the name.
	rec = profileEditPost(t, h, tagTestSession(t, h, 2), url.Values{
		"version":           {strconv.Itoa(entry.Employee.Version)},
		"telegram_username": {"ivan_new"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("contacts-only update status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.LastName != "Новиков" || user.FirstName != "Пётр" || user.MiddleName != "Сергеевич" {
		t.Fatalf("contacts-only update changed name: %+v", user)
	}
	if user.TelegramUsername != "ivan_new" {
		t.Fatalf("contacts-only update did not save Telegram: %q", user.TelegramUsername)
	}
}

func TestProfileEditFallsBackToStoredNameForPartialOldForms(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	entry, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	// A form that posts only one name field keeps the other stored fields.
	rec := profileEditPost(t, h, tagTestSession(t, h, 2), url.Values{
		"version":    {strconv.Itoa(entry.Employee.Version)},
		"first_name": {"Пётр"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("partial name update status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if user.FirstName != "Пётр" || user.LastName != "Петров" || user.MiddleName != "Алексеевич" {
		t.Fatalf("partial name update user = %+v", user)
	}
}

func TestProfileSavePreservesMattermostAndShowsFieldInProfile(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	if err := h.settings.UpdateMattermost(ctx, 1, "admin", service.MattermostInput{
		URL:   "https://mattermost.example.com",
		Token: "bot-token",
	}); err != nil {
		t.Fatalf("UpdateMattermost() = %v", err)
	}
	setTestMattermostUsername(t, h, 2, "ivan_mm")

	// The profile now offers the Mattermost nickname when configured.
	getReq := httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	getReq = addTestUser(getReq, tagTestSession(t, h, 2), "valid-csrf")
	getRec := httptest.NewRecorder()
	h.edit(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("profile edit status = %d", getRec.Code)
	}
	body := getRec.Body.String()
	if !strings.Contains(body, `name="mattermost_username"`) ||
		!strings.Contains(body, `value="ivan_mm"`) {
		t.Fatal("profile edit page does not show the configured Mattermost nickname")
	}

	entry, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}

	// Saving the profile without Mattermost/Telegram fields (for example from
	// an older cached page) must not erase the stored messenger settings.
	rec := profileEditPost(t, h, tagTestSession(t, h, 2), url.Values{
		"version":        {strconv.Itoa(entry.Employee.Version)},
		"mobile_phone":   {"+7 900 111-22-33"},
		"personal_email": {"personal@example.com"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("profile save status = %d; body: %s", rec.Code, rec.Body.String())
	}
	after, err := h.store.EmployeeByUser(ctx, 1, 2)
	if err != nil {
		t.Fatal(err)
	}
	if after.Employee.MattermostUsername != "ivan_mm" {
		t.Fatalf("Mattermost nickname after profile save = %q, want ivan_mm", after.Employee.MattermostUsername)
	}
	if after.User.TelegramUsername != entry.User.TelegramUsername {
		t.Fatalf("Telegram nickname after profile save = %q, want %q",
			after.User.TelegramUsername, entry.User.TelegramUsername)
	}

	// Mattermost digest channel becomes available in settings after restoring
	// the nickname.
	request := httptest.NewRequest(http.MethodGet, "/settings", nil)
	request = addTestUser(request, tagTestSession(t, h, 2), "valid-csrf")
	settingsRec := httptest.NewRecorder()
	h.settingsPage(settingsRec, request)
	if settingsRec.Code != http.StatusOK ||
		!strings.Contains(settingsRec.Body.String(), `name="calendar_digest_mattermost"`) {
		t.Fatal("Mattermost digest channel must be available after nickname is set")
	}
}
