package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

type settingsCaptureStore struct {
	repository.Store

	called                         bool
	userID                         int
	theme                          string
	birthdays, holidays, vacations bool
	email, telegram, mattermost    bool
	widgets                        bool
	dutyDayBefore, dutyHourBefore  bool
	dutyDepartmentDaily            bool
}

func (s *settingsCaptureStore) UpdateUserSettings(
	_ context.Context,
	userID int,
	theme string,
	digestBirthdays, digestHolidays, digestVacations bool,
	digestEmail, digestTelegram, digestMattermost bool,
	sidebarWidgetsEnabled bool,
	dutyNotifyDayBefore, dutyNotifyHourBefore, dutyNotifyDepartmentDaily bool,
) error {
	s.called = true
	s.userID = userID
	s.theme = theme
	s.birthdays = digestBirthdays
	s.holidays = digestHolidays
	s.vacations = digestVacations
	s.email = digestEmail
	s.telegram = digestTelegram
	s.mattermost = digestMattermost
	s.widgets = sidebarWidgetsEnabled
	s.dutyDayBefore = dutyNotifyDayBefore
	s.dutyHourBefore = dutyNotifyHourBefore
	s.dutyDepartmentDaily = dutyNotifyDepartmentDaily

	return nil
}

func TestSettingsSaveStoresDigestLayers(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	form := url.Values{
		"theme":                     {"dark"},
		"calendar_digest_birthdays": {"on"},
		"calendar_digest_vacations": {"on"},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, testSession(), "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}

	if !store.called || store.userID != 1 || store.theme != "dark" {
		t.Fatalf("settings were not saved: %+v", store)
	}

	if !store.birthdays || store.holidays || !store.vacations {
		t.Fatalf("digest layers = %v/%v/%v, want true/false/true",
			store.birthdays, store.holidays, store.vacations)
	}
}

func TestSettingsSaveStoresSidebarWidgetsToggle(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	form := url.Values{
		"theme":                   {"dark"},
		"sidebar_widgets_present": {"1"},
		"sidebar_widgets_enabled": {},
	}
	req := httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	session := testSession()
	session.User.SidebarWidgetsEnabled = true
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if !store.called || store.widgets {
		t.Fatalf("sidebar widgets toggle was not saved: %+v", store)
	}

	// Without the hidden marker (an older form) the stored value is preserved.
	store = &settingsCaptureStore{}
	h = newTestHandler(store)
	form = url.Values{"theme": {"dark"}, "sidebar_widgets_enabled": {"1"}}
	req = httptest.NewRequest(http.MethodPost, "/settings", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req = addTestUser(req, session, "valid-csrf")
	rec = httptest.NewRecorder()
	h.settingsSave(rec, req)
	if !store.called || !store.widgets {
		t.Fatalf("sidebar widgets stored value was not preserved: %+v", store)
	}
}

func TestSettingsDutyNotificationCheckboxesAndSave(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	session := tagTestSession(t, h, 2)

	page := renderUserSettingsPage(t, h, session)
	if page.Code != http.StatusOK {
		t.Fatalf("settings page status = %d", page.Code)
	}
	body := page.Body.String()
	for _, fragment := range []string{
		"settings-two-columns",
		"Уведомления о дежурствах",
		`name="duty_notify_day_before"`,
		`name="duty_notify_hour_before"`,
		`name="duty_notify_department_daily"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page does not contain %q", fragment)
		}
	}
	for _, name := range []string{
		"duty_notify_day_before", "duty_notify_hour_before", "duty_notify_department_daily",
	} {
		if markup := checkboxMarkup(body, name); markup == "" || strings.Contains(markup, "checked") {
			t.Errorf("duty notification %s must be unchecked by default, got %q", name, markup)
		}
	}

	rec := postUserSettingsForm(t, h, tagTestSession(t, h, 2), url.Values{
		"theme":                        {"light"},
		"duty_notify_day_before":       {"on"},
		"duty_notify_department_daily": {"on"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save duty notifications status = %d; body:\n%s", rec.Code, rec.Body.String())
	}

	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}
	if !user.DutyNotifyDayBefore || user.DutyNotifyHourBefore || !user.DutyNotifyDepartmentDaily {
		t.Fatalf("saved duty notifications = day:%v hour:%v daily:%v, want true/false/true",
			user.DutyNotifyDayBefore, user.DutyNotifyHourBefore, user.DutyNotifyDepartmentDaily)
	}
}

func TestSettingsSaveAcceptsCompanyTheme(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	form := url.Values{"theme": {domain.CompanyThemeCode}}

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	session := testSession()
	session.Company = &domain.Company{DefaultTheme: "olive"}
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}

	if !store.called || store.theme != domain.CompanyThemeCode {
		t.Fatalf("company theme choice was not saved: %+v", store)
	}
}

func TestSettingsSaveIgnoresUnavailableDigestChannels(t *testing.T) {
	store := &settingsCaptureStore{}
	h := newTestHandler(store)

	// The handler has no settings service, so Telegram and Mattermost are not
	// available. Only the e-mail channel may be enabled from the form.
	form := url.Values{
		"theme":                            {"dark"},
		"calendar_digest_channels_present": {"1"},
		"calendar_digest_email":            {"on"},
		"calendar_digest_telegram":         {"on"},
		"calendar_digest_mattermost":       {"on"},
	}

	req := httptest.NewRequest(
		http.MethodPost,
		"/settings",
		strings.NewReader(form.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	session := testSession()
	session.User.CalendarDigestTelegram = false
	session.User.CalendarDigestMattermost = true
	req = addTestUser(req, session, "valid-csrf")

	rec := httptest.NewRecorder()
	h.settingsSave(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusSeeOther)
	}
	if !store.called {
		t.Fatal("settings were not saved")
	}
	if !store.email || store.telegram {
		t.Fatalf("email/telegram channels = %v/%v, want true/false", store.email, store.telegram)
	}
	if !store.mattermost {
		t.Fatal("unavailable Mattermost channel must keep the stored preference")
	}
}
