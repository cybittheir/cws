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
}

func (s *settingsCaptureStore) UpdateUserSettings(
	_ context.Context,
	userID int,
	theme string,
	digestBirthdays, digestHolidays, digestVacations bool,
	digestEmail, digestTelegram, digestMattermost bool,
	sidebarWidgetsEnabled bool,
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
