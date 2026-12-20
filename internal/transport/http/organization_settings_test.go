package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

func withAdminHost(r *http.Request) *http.Request {
	ctx := context.WithValue(r.Context(), hostRouteKey{}, service.HostRoute{Scope: service.ScopeAdmin})

	return r.WithContext(ctx)
}

func organizationSettingsRequest(
	r *http.Request,
	id string,
	session domain.SessionContext,
) *http.Request {
	r.SetPathValue("id", id)

	return addTestUser(r, session, "valid-csrf")
}

func TestOrganizationSettingsAccess(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	super := sessionForUser(testUser())
	super.IsSystemAdmin = true

	employee := sessionForUser(employeeUser())

	cases := []struct {
		name string
		req  *http.Request
		want int
	}{
		{
			"company admin manages own organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", sessionForUser(testUser()),
			),
			http.StatusOK,
		},
		{
			"company admin cannot manage another organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/2/settings", nil),
					1,
				),
				"2", sessionForUser(testUser()),
			),
			http.StatusForbidden,
		},
		{
			"employee cannot manage the organization",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", employee,
			),
			http.StatusForbidden,
		},
		{
			"system admin role outside the admin host",
			organizationSettingsRequest(
				withCompanyHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil),
					1,
				),
				"1", super,
			),
			http.StatusForbidden,
		},
		{
			"super admin manages any organization",
			organizationSettingsRequest(
				withAdminHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/2/settings", nil),
				),
				"2", super,
			),
			http.StatusOK,
		},
		{
			"super admin on the admin host, bad id",
			organizationSettingsRequest(
				withAdminHost(
					httptest.NewRequest(http.MethodGet, "/management/organizations/x/settings", nil),
				),
				"x", super,
			),
			http.StatusNotFound,
		},
	}

	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.organizationSettings(rec, tc.req)

		if rec.Code != tc.want {
			t.Errorf("%s: status = %d, want %d; body:\n%s", tc.name, rec.Code, tc.want, rec.Body.String())
		}
	}
}

func TestOrganizationMailSaveStoresDigestSchedule(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := url.Values{
		"smtp_security":            {"starttls"},
		"smtp_port":                {"587"},
		"import_max_new":           {"150"},
		"birthday_digest_weekends": {"1"},
		"daily_digest_time":        {"18:30"},
	}

	r := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/1/settings/mail",
		strings.NewReader(form.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rec := httptest.NewRecorder()
	h.organizationMailSave(rec, organizationSettingsRequest(
		withCompanyHost(r, 1),
		"1", sessionForUser(testUser()),
	))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}

	if !settings.BirthdayDigestWeekends {
		t.Error("birthday digest weekends were not saved")
	}

	if settings.DailyDigestTime != "18:30" {
		t.Errorf("daily digest time = %q, want 18:30", settings.DailyDigestTime)
	}
}

func TestOrganizationBookingScalesSave(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	form := url.Values{
		"car_booking_start_time":                        {"09:00"},
		"car_booking_end_time":                          {"18:00"},
		"car_booking_step_minutes":                      {"15"},
		"car_booking_default_duration_minutes":          {"45"},
		"meeting_room_booking_start_time":               {"10:00"},
		"meeting_room_booking_end_time":                 {"12:00"},
		"meeting_room_booking_step_minutes":             {"30"},
		"meeting_room_booking_default_duration_minutes": {"60"},
	}

	save := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/bookings",
			strings.NewReader(values.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationBookingSave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1),
			"1", sessionForUser(testUser()),
		))

		return rec
	}

	rec := save(form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=booking-saved" {
		t.Errorf("Location = %q", location)
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.CarBookingStartTime != "09:00" || settings.CarBookingEndTime != "18:00" ||
		settings.CarBookingStepMinutes != 15 || settings.CarBookingDefaultDurationMinutes != 45 ||
		settings.MeetingRoomBookingStartTime != "10:00" || settings.MeetingRoomBookingEndTime != "12:00" ||
		settings.MeetingRoomBookingStepMinutes != 30 || settings.MeetingRoomBookingDefaultDurationMinutes != 60 {
		t.Fatalf("saved scales = %+v", settings)
	}

	bad := url.Values{}
	for key, values := range form {
		bad[key] = append([]string(nil), values...)
	}
	bad.Set("car_booking_end_time", "08:00")

	rec = save(bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid scale status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Шкала авто") {
		t.Error("invalid scale response does not show the validation message")
	}

	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.CarBookingEndTime != "18:00" {
		t.Errorf("invalid scale changed stored settings: %+v", settings)
	}

	settingsPage := httptest.NewRecorder()
	h.organizationSettings(settingsPage, organizationSettingsRequest(
		withCompanyHost(
			httptest.NewRequest(http.MethodGet, "/management/organizations/1/settings", nil), 1,
		),
		"1", sessionForUser(testUser()),
	))
	if settingsPage.Code != http.StatusOK {
		t.Fatalf("settings page status = %d", settingsPage.Code)
	}
	body := settingsPage.Body.String()
	for _, fragment := range []string{
		"settings/bookings",
		`name="car_booking_start_time"`,
		`name="meeting_room_booking_end_time"`,
		`value="09:00"`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}
}

func TestOrganizationMailSaveStoresNotificationRules(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	save := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/mail",
			strings.NewReader(values.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationMailSave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1),
			"1", sessionForUser(testUser()),
		))

		return rec
	}

	form := url.Values{
		"smtp_security":            {"starttls"},
		"smtp_port":                {"587"},
		"import_max_new":           {"150"},
		"daily_digest_time":        {"09:00"},
		"birthday_advance_enabled": {"1"},
		"birthday_advance_days":    {"5"},
		"birthday_advance_mode":    {"every_day"},
		"vacation_reminder_days":   {"4"},
		"vacation_reminder_mode":   {"every_day"},
	}

	rec := save(form)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.BirthdayAdvanceEnabled || settings.BirthdayAdvanceDays != 5 ||
		!settings.BirthdayAdvanceEveryDay ||
		settings.VacationReminderDays != 4 || !settings.VacationReminderEveryDay {
		t.Fatalf("saved notification rules = %+v", settings)
	}

	bad := url.Values{}
	for key, values := range form {
		bad[key] = append([]string(nil), values...)
	}
	bad.Set("birthday_advance_days", "31")
	bad.Set("birthday_advance_mode", "once")
	bad.Set("vacation_reminder_mode", "once")

	rec = save(bad)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid rules status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "дня рождения") {
		t.Error("invalid rules response does not show a validation message")
	}

	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.BirthdayAdvanceDays != 5 || !settings.BirthdayAdvanceEveryDay {
		t.Errorf("invalid rules changed stored settings: %+v", settings)
	}

	rec = save(url.Values{
		"smtp_security":             {"starttls"},
		"smtp_port":                 {"587"},
		"import_max_new":            {"150"},
		"daily_digest_time":         {"09:00"},
		"birthday_advance_days":     {"3"},
		"vacation_reminder_days":    {"0"},
		"vacation_reminder_mode":    {"once"},
		"birthday_advance_mode":     {"once"},
		"vacation_reminder_enabled": {"1"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("disabled rules save status = %d, want 303", rec.Code)
	}
	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.BirthdayAdvanceEnabled || settings.BirthdayAdvanceDays != 3 ||
		settings.VacationReminderDays != 0 || settings.VacationReminderEveryDay {
		t.Errorf("disabled rules saved = %+v", settings)
	}

	page := renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications", sessionForUser(testUser()),
	)
	if page.Code != http.StatusOK {
		t.Fatalf("notifications page status = %d", page.Code)
	}
	for _, fragment := range []string{
		`name="smtp_host"`,
		`name="birthday_advance_enabled"`,
		`name="birthday_advance_days"`,
		`name="birthday_advance_mode"`,
		`name="vacation_reminder_days"`,
		`name="vacation_reminder_mode"`,
		`name="mattermost_url"`,
		`name="mattermost_token"`,
		`name="telegram_proxy_url"`,
		`name="telegram_token"`,
		`id="notification-templates"`,
	} {
		if !strings.Contains(page.Body.String(), fragment) {
			t.Errorf("notifications page does not contain %q", fragment)
		}
	}
}

func TestOrganizationMattermostSaveEncryptsTokenAndClearsIt(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	save := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/mattermost",
			strings.NewReader(values.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationMattermostSave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1),
			"1", sessionForUser(testUser()),
		))

		return rec
	}

	rec := save(url.Values{
		"mattermost_url":   {"https://mattermost.example.com/"},
		"mattermost_token": {"bot-token-123"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/notifications?status=mattermost-saved" {
		t.Errorf("Location = %q", location)
	}

	settings, err := h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.MattermostURL != "https://mattermost.example.com" {
		t.Errorf("MattermostURL = %q", settings.MattermostURL)
	}
	if settings.MattermostTokenEnc == "" || strings.Contains(settings.MattermostTokenEnc, "bot-token-123") {
		t.Fatalf("token must be stored encrypted: %q", settings.MattermostTokenEnc)
	}

	page := renderOrganizationNotificationsPage(
		t, h, "/management/organizations/1/notifications", sessionForUser(testUser()),
	)
	if page.Code != http.StatusOK {
		t.Fatalf("notifications page status = %d", page.Code)
	}
	body := page.Body.String()
	if !strings.Contains(body, `name="clear_mattermost_token"`) {
		t.Error("saved token must offer the clear checkbox")
	}
	if strings.Contains(body, "bot-token-123") {
		t.Error("saved token must never be rendered into the page")
	}
	if !strings.Contains(body, `value="https://mattermost.example.com"`) {
		t.Error("saved URL is not shown in the form")
	}

	rec = save(url.Values{
		"mattermost_url":   {"https://mattermost.example.com"},
		"mattermost_token": {""},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("empty token status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.MattermostTokenEnc == "" {
		t.Error("empty token field must keep the saved token")
	}

	rec = save(url.Values{
		"mattermost_url":         {"http://mattermost.example.com"},
		"mattermost_token":       {"other-token"},
		"clear_mattermost_token": {""},
	})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("http URL status = %d, want 400", rec.Code)
	}
	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.MattermostURL != "https://mattermost.example.com" {
		t.Errorf("invalid URL changed stored value: %+v", settings)
	}

	rec = save(url.Values{
		"mattermost_url":         {"https://mattermost.example.com"},
		"clear_mattermost_token": {"1"},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("clear token status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	settings, err = h.store.CompanySettings(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.MattermostTokenEnc != "" {
		t.Errorf("token was not cleared: %q", settings.MattermostTokenEnc)
	}
}
