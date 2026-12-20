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

func TestOrganizationCalendarModulesSaveAndToggles(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	page := renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	if page.Code != http.StatusOK {
		t.Fatalf("organization settings status = %d, want 200; body:\n%s",
			page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/calendars"`,
		`name="car_booking_enabled"`,
		`name="meeting_room_booking_enabled"`,
		`name="duties_enabled"`,
		"Сохранить календари",
		"Календарь дежурств",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page does not contain %q", fragment)
		}
	}
	for _, fragment := range []string{
		`name="car_booking_enabled" value="1" checked`,
		`name="meeting_room_booking_enabled" value="1" checked`,
		`name="duties_enabled" value="1" checked`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("organization settings page does not contain default checked %q", fragment)
		}
	}

	before, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}

	save := func(values url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(
			http.MethodPost,
			"/management/organizations/1/settings/calendars",
			strings.NewReader(values.Encode()),
		)
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		rec := httptest.NewRecorder()
		h.organizationCalendarsSave(rec, organizationSettingsRequest(
			withCompanyHost(r, 1),
			"1", admin,
		))

		return rec
	}

	rec := save(url.Values{"duties_enabled": {"1"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save calendars status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/management/organizations/1/settings?status=calendars-saved" {
		t.Errorf("Location = %q", location)
	}

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if settings.CarBookingEnabled || settings.MeetingRoomBookingEnabled || !settings.DutiesEnabled {
		t.Fatalf("saved calendar modules = car:%v room:%v duties:%v, want false/false/true",
			settings.CarBookingEnabled, settings.MeetingRoomBookingEnabled, settings.DutiesEnabled)
	}
	if settings.DailyDigestTime != before.DailyDigestTime ||
		settings.ImportMaxNew != before.ImportMaxNew ||
		settings.CarBookingStartTime != before.CarBookingStartTime ||
		settings.TelegramCodeTTLMinutes != before.TelegramCodeTTLMinutes {
		t.Fatalf("calendar modules save changed other settings: %+v", settings)
	}

	rec = save(url.Values{"car_booking_enabled": {"1"}})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("second save calendars status = %d, want 303", rec.Code)
	}
	settings, err = h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if !settings.CarBookingEnabled || settings.MeetingRoomBookingEnabled || settings.DutiesEnabled {
		t.Fatalf("second saved calendar modules = car:%v room:%v duties:%v, want true/false/false",
			settings.CarBookingEnabled, settings.MeetingRoomBookingEnabled, settings.DutiesEnabled)
	}

	page = renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings?status=calendars-saved", admin,
	)
	if page.Code != http.StatusOK {
		t.Fatalf("saved organization settings status = %d, want 200", page.Code)
	}
	body = page.Body.String()
	for _, fragment := range []string{
		"Подключение календарей сохранено.",
		`name="car_booking_enabled" value="1" checked`,
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("saved organization settings page does not contain %q", fragment)
		}
	}
}

func TestOrganizationBookingScaleFieldsFollowCalendarToggles(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()
	admin := sessionForUser(testUser())

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	settings.CarBookingEnabled = false
	settings.MeetingRoomBookingEnabled = true
	if err := h.store.SaveCompanySettings(ctx, "admin", settings); err != nil {
		t.Fatal(err)
	}

	page := renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	if page.Code != http.StatusOK {
		t.Fatalf("organization settings status = %d, want 200; body:\n%s",
			page.Code, page.Body.String())
	}
	body := page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/bookings"`,
		`name="meeting_room_booking_start_time"`,
		`name="meeting_room_booking_end_time"`,
		`name="meeting_room_booking_step_minutes"`,
		`name="meeting_room_booking_default_duration_minutes"`,
		"Переговорная комната",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page with enabled meeting room does not contain %q", fragment)
		}
	}
	for _, fragment := range []string{
		`name="car_booking_start_time"`,
		`name="car_booking_end_time"`,
		`name="car_booking_step_minutes"`,
		`name="car_booking_default_duration_minutes"`,
	} {
		if strings.Contains(body, fragment) {
			t.Errorf("settings page with disabled car still contains %q", fragment)
		}
	}

	before, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(
		http.MethodPost,
		"/management/organizations/1/settings/bookings",
		strings.NewReader(url.Values{
			"meeting_room_booking_start_time":               {"10:00"},
			"meeting_room_booking_end_time":                 {"12:00"},
			"meeting_room_booking_step_minutes":             {"30"},
			"meeting_room_booking_default_duration_minutes": {"60"},
		}.Encode()),
	)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.organizationBookingSave(rec, organizationSettingsRequest(
		withCompanyHost(r, 1), "1", admin,
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("save enabled scale status = %d, want 303; body:\n%s", rec.Code, rec.Body.String())
	}
	after, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if after.CarBookingStartTime != before.CarBookingStartTime ||
		after.CarBookingEndTime != before.CarBookingEndTime ||
		after.CarBookingStepMinutes != before.CarBookingStepMinutes ||
		after.CarBookingDefaultDurationMinutes != before.CarBookingDefaultDurationMinutes {
		t.Fatalf("disabled car scale changed: before=%+v after=%+v", before, after)
	}
	if after.MeetingRoomBookingStartTime != "10:00" ||
		after.MeetingRoomBookingEndTime != "12:00" ||
		after.MeetingRoomBookingStepMinutes != 30 ||
		after.MeetingRoomBookingDefaultDurationMinutes != 60 {
		t.Fatalf("enabled meeting room scale not saved: %+v", after)
	}

	// Disabling the meeting room hides its scale fields and keeps the car scale.
	after.CarBookingEnabled = true
	after.MeetingRoomBookingEnabled = false
	if err := h.store.SaveCompanySettings(ctx, "admin", after); err != nil {
		t.Fatal(err)
	}
	page = renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	body = page.Body.String()
	for _, fragment := range []string{
		`name="car_booking_start_time"`,
		`name="car_booking_end_time"`,
		`name="car_booking_step_minutes"`,
		`name="car_booking_default_duration_minutes"`,
		"Корпоративное авто",
	} {
		if !strings.Contains(body, fragment) {
			t.Errorf("settings page with enabled car does not contain %q", fragment)
		}
	}
	for _, fragment := range []string{
		`name="meeting_room_booking_start_time"`,
		`name="meeting_room_booking_end_time"`,
		`name="meeting_room_booking_step_minutes"`,
		`name="meeting_room_booking_default_duration_minutes"`,
	} {
		if strings.Contains(body, fragment) {
			t.Errorf("settings page with disabled meeting room still contains %q", fragment)
		}
	}

	// If both booking calendars are disabled, the whole scale form is hidden.
	after.CarBookingEnabled = false
	after.MeetingRoomBookingEnabled = false
	if err := h.store.SaveCompanySettings(ctx, "admin", after); err != nil {
		t.Fatal(err)
	}
	page = renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	body = page.Body.String()
	for _, fragment := range []string{
		`action="/management/organizations/1/settings/bookings"`,
		`name="car_booking_start_time"`,
		`name="meeting_room_booking_start_time"`,
	} {
		if strings.Contains(body, fragment) {
			t.Errorf("settings page with both booking calendars disabled still contains %q", fragment)
		}
	}
}

func TestOrganizationSettingsLayoutMergedBlocks(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	admin := sessionForUser(testUser())

	page := renderOrganizationSettingsPage(
		t, h, "/management/organizations/1/settings", admin,
	)
	if page.Code != http.StatusOK {
		t.Fatalf("organization settings status = %d, want 200", page.Code)
	}
	body := page.Body.String()

	// Favicon and the current preview share one form card; login policy takes
	// the freed right-hand slot. Import limit and phonebook are above links.
	order := []string{
		"Favicon сайта",
		"Вход по паролю",
		"Ограничения на импорт",
		"Телефонный справочник",
		"Ссылки на внутренние сайты",
	}
	positions := make([]int, len(order))
	for i, fragment := range order {
		positions[i] = strings.Index(body, fragment)
		if positions[i] < 0 {
			t.Fatalf("organization settings page does not contain %q", fragment)
		}
	}
	for i := 1; i < len(positions); i++ {
		if positions[i-1] >= positions[i] {
			t.Errorf("%q must be before %q", order[i-1], order[i])
		}
	}
	if strings.Contains(body, "<h2>Текущий favicon</h2>") {
		t.Error("current favicon must be merged into the Favicon сайта card, not a separate card")
	}
	if !strings.Contains(body, "Текущий favicon") {
		t.Error("combined favicon card must show the current favicon preview label")
	}
	faviconEnd := strings.Index(body, `name="favicon"`)
	if faviconEnd < 0 {
		t.Fatal("favicon input not found")
	}
	if !strings.Contains(body[:faviconEnd], "Текущий favicon") {
		t.Error("favicon preview must be inside the same form before the upload input")
	}

	// Calendars are the left column of the same grid as the booking scales;
	// the duties explanation is merged into the calendars card.
	calendars := strings.Index(body, `action="/management/organizations/1/settings/calendars"`)
	scales := strings.Index(body, `action="/management/organizations/1/settings/bookings"`)
	if calendars < 0 || scales < 0 {
		t.Fatal("calendars or booking scales form is missing")
	}
	if calendars >= scales {
		t.Error("Calendars form must be the left column before the booking scales form")
	}
	if strings.Contains(body[calendars:scales], `class="settings-grid"`) {
		t.Error("Calendars and booking scales must be in one settings-grid row")
	}
	calendarsEnd := strings.Index(body[calendars:], "</form>")
	if calendarsEnd < 0 {
		t.Fatal("calendars form end not found")
	}
	calendarsForm := body[calendars : calendars+calendarsEnd]
	for _, fragment := range []string{
		"Календари бронирования",
		"Календарь дежурств",
		"Сохранить календари",
	} {
		if !strings.Contains(calendarsForm, fragment) {
			t.Errorf("calendars form does not contain merged explanation %q", fragment)
		}
	}
	if strings.Contains(body, `<h2>Календарь дежурств</h2>`) {
		t.Error("duties explanation must be merged into the Calendars card, not a separate card")
	}
}

func TestDisabledBookingResourcesHiddenAndBlocked(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	car, err := h.store.CreateCalendarBooking(ctx, employee.ID, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceCar,
		Date:      "2026-12-20",
		StartTime: "09:00",
		EndTime:   "10:00",
		Goal:      "Аэропорт",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking(car) = %v", err)
	}
	room, err := h.store.CreateCalendarBooking(ctx, employee.ID, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "11:00",
		EndTime:   "12:00",
		Goal:      "Совещание",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking(room) = %v", err)
	}

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	settings.CarBookingEnabled = false
	settings.MeetingRoomBookingEnabled = true
	if err := h.store.SaveCompanySettings(ctx, "admin", settings); err != nil {
		t.Fatal(err)
	}

	indexReq := bookingTestRequest(
		http.MethodGet, "/calendar/bookings?date=2026-12-20", nil, employee, "",
	)
	rec := httptest.NewRecorder()
	h.calendarBookingsIndex(rec, indexReq)
	if rec.Code != http.StatusFound ||
		rec.Header().Get("Location") != "/calendar/bookings/meeting-room?date=2026-12-20" {
		t.Fatalf("bookings index with car disabled = %d %q, want redirect to meeting room",
			rec.Code, rec.Header().Get("Location"))
	}

	rec = httptest.NewRecorder()
	h.calendarBookingsPage(rec, bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/car?date=2026-12-20", "car", nil, employee,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled car bookings page status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.calendarBookingNew(rec, bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/car/new?date=2026-12-20", "car", nil, employee,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled car new form status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, bookingResourceRequest(
		http.MethodPost, "/calendar/bookings/car/new", "car", url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"13:00"},
			"end_time":   {"14:00"},
			"goal":       {"Поездка"},
		}, employee,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled car create status = %d, want 404", rec.Code)
	}

	carID := strconv.Itoa(car.ID)
	rec = httptest.NewRecorder()
	h.calendarBookingEdit(rec, bookingTestRequest(
		http.MethodGet, "/calendar/bookings/"+carID+"/edit", nil, employee, carID,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled car edit form status = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.calendarBookingDelete(rec, bookingTestRequest(
		http.MethodPost, "/calendar/bookings/"+carID+"/delete", nil, employee, carID,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled car delete status = %d, want 404", rec.Code)
	}
	if _, err := h.store.CalendarBooking(ctx, 1, car.ID); err != nil {
		t.Fatalf("disabled resource booking was deleted: %v", err)
	}

	roomReq := bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/meeting-room?date=2026-12-20", "meeting-room", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingsPage(rec, roomReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("enabled meeting room page status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `href="/calendar/bookings/car`) {
		t.Error("meeting room page still links the disabled car")
	}
	if strings.Contains(body, ">Авто<") {
		t.Error("meeting room page still shows the disabled car tab")
	}

	weekReq := bookingTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil, employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarPage(rec, weekReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("calendar page status = %d, want 200", rec.Code)
	}
	body = rec.Body.String()
	if !strings.Contains(body, "Совещание") {
		t.Error("calendar does not show the enabled meeting room booking")
	}
	if strings.Contains(body, "Аэропорт") {
		t.Error("calendar still shows the disabled car booking")
	}
	if strings.Contains(body, "/calendar/bookings/car") {
		t.Error("calendar still links the disabled car")
	}
	if !strings.Contains(body, "/calendar/bookings/meeting-room") {
		t.Error("calendar does not link the enabled meeting room")
	}
	if strings.Contains(body, "legend-swatch booking-car") {
		t.Error("calendar legend still shows the disabled car")
	}
	if !strings.Contains(body, "legend-swatch booking-room") {
		t.Error("calendar legend does not show the enabled meeting room")
	}

	// Disabling the last booking resource hides the bookings calendar too.
	settings.CarBookingEnabled = false
	settings.MeetingRoomBookingEnabled = false
	if err := h.store.SaveCompanySettings(ctx, "admin", settings); err != nil {
		t.Fatal(err)
	}
	rec = httptest.NewRecorder()
	h.calendarBookingsIndex(rec, bookingTestRequest(
		http.MethodGet, "/calendar/bookings", nil, employee, "",
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bookings index with all resources disabled = %d, want 404", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.calendarBookingsPage(rec, bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/meeting-room", "meeting-room", nil, employee,
	))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("disabled meeting room page status = %d, want 404", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.calendarPage(rec, weekReq)
	body = rec.Body.String()
	if strings.Contains(body, "Совещание") || strings.Contains(body, "Аэропорт") {
		t.Error("calendar still shows bookings when all booking resources are disabled")
	}
	if strings.Contains(body, "/calendar/bookings") || strings.Contains(body, "legend-swatch booking-") {
		t.Error("calendar still shows bookings controls when all resources are disabled")
	}

	// Calendar bookings links on the team page are hidden too.
	teamReq := bookingTestRequest(
		http.MethodGet, "/calendar?view=team&date=2026-12-20", nil, employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarPage(rec, teamReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("calendar team page status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), `/calendar/bookings`) {
		t.Error("team calendar still links bookings when all resources are disabled")
	}

	if room.ID == 0 || car.ID == 0 {
		t.Fatalf("test bookings were not created: car=%+v room=%+v", car, room)
	}
}
