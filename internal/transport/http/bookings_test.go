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

func bookingTestRequest(
	method, target string,
	form url.Values,
	user domain.User,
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

	return addTestUser(req, sessionForUser(user), "csrf-token")
}

func bookingResourceRequest(
	method, target, resource string,
	form url.Values,
	user domain.User,
) *http.Request {
	req := bookingTestRequest(method, target, form, user, "")
	req.SetPathValue("resource", resource)

	return req
}

func TestCalendarBookingPagesAndCreate(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(2) = %v", err)
	}

	indexReq := bookingTestRequest(
		http.MethodGet, "/calendar/bookings?date=2026-12-20", nil, employee, "",
	)
	rec := httptest.NewRecorder()
	h.calendarBookingsIndex(rec, indexReq)
	if rec.Code != http.StatusFound ||
		rec.Header().Get("Location") != "/calendar/bookings/car?date=2026-12-20" {
		t.Fatalf("bookings index = %d %q, want redirect to car page",
			rec.Code, rec.Header().Get("Location"))
	}

	newReq := bookingResourceRequest(
		http.MethodGet,
		"/calendar/bookings/car/new?date=2026-12-20&start_time=09:00",
		"car", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingNew(rec, newReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("new booking form status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	newBody := rec.Body.String()
	for _, fragment := range []string{
		"Корпоративное авто",
		`name="goal"`,
		`name="with_companion"`,
		`<option value="09:00" selected>`,
		`<option value="10:00" selected>`,
		"Петров Иван Алексеевич",
		"Маршрут",
		"Например: Офис",
		`name="goal" value="" maxlength="200" required`,
	} {
		if !strings.Contains(newBody, fragment) {
			t.Errorf("new booking form does not contain %q", fragment)
		}
	}
	if strings.Contains(newBody, `name="route"`) {
		t.Error("new booking form still contains the removed route field")
	}
	if strings.Contains(newBody, "необязательно") {
		t.Error("car booking form still marks the route as optional")
	}

	meetingNewReq := bookingResourceRequest(
		http.MethodGet,
		"/calendar/bookings/meeting-room/new?date=2026-12-20",
		"meeting-room", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingNew(rec, meetingNewReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("meeting new form status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	meetingNewBody := rec.Body.String()
	if !strings.Contains(meetingNewBody, "Переговорная комната") {
		t.Error("meeting new form does not show the meeting room")
	}
	for _, fragment := range []string{
		"Цель",
		"Например: Встреча с клиентом",
		`name="goal" value="" maxlength="200" required`,
	} {
		if !strings.Contains(meetingNewBody, fragment) {
			t.Errorf("meeting new form does not contain %q", fragment)
		}
	}
	if strings.Contains(meetingNewBody, "необязательно") {
		t.Error("meeting room booking form still marks the goal as optional")
	}
	if strings.Contains(meetingNewBody, "Например: Аэропорт") {
		t.Error("meeting room booking form still contains the old placeholder")
	}
	if strings.Contains(meetingNewBody, `name="with_companion"`) {
		t.Error("meeting room form must not offer companions")
	}
	if !strings.Contains(meetingNewBody, `<option value="08:00" selected>`) ||
		!strings.Contains(meetingNewBody, `<option value="09:00" selected>`) {
		t.Error("meeting room form does not default to 08:00–09:00 on the scale")
	}

	createReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/car/new", "car",
		url.Values{
			"date":           {"2026-12-20"},
			"start_time":     {"09:00"},
			"end_time":       {"10:00"},
			"with_companion": {"1"},
			"goal":           {"Аэропорт"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, createReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create booking status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar/bookings/car?date=2026-12-20&saved=1" {
		t.Errorf("create booking Location = %q", location)
	}

	bookings, err := h.store.CalendarBookings(ctx, 1, "2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(bookings) != 1 {
		t.Fatalf("bookings = %+v, want 1", bookings)
	}
	booking := bookings[0]
	if booking.Resource != domain.BookingResourceCar || booking.UserID != 2 ||
		!booking.WithCompanion || booking.Goal != "Аэропорт" ||
		booking.BookerName != "Петров Иван Алексеевич" || booking.BookerPhone != "205" {
		t.Fatalf("created booking = %+v", booking)
	}

	dayReq := bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/car?date=2026-12-20", "car", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingsPage(rec, dayReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("bookings page status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	dayBody := rec.Body.String()
	for _, fragment := range []string{
		"booking-block",
		"09:00–10:00",
		"Аэропорт",
		"Петров Иван Алексеевич",
		"с попутчиком",
		"Записи на",
	} {
		if !strings.Contains(dayBody, fragment) {
			t.Errorf("bookings page does not contain %q", fragment)
		}
	}

	meetingDayReq := bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/meeting-room?date=2026-12-20", "meeting-room", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingsPage(rec, meetingDayReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("meeting bookings page status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "Аэропорт") {
		t.Error("meeting room page must not show the car booking")
	}

	weekReq := bookingTestRequest(
		http.MethodGet, "/calendar?view=week&date=2026-12-20", nil, employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarPage(rec, weekReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("calendar week status = %d, want 200", rec.Code)
	}
	weekBody := rec.Body.String()
	for _, fragment := range []string{"Аэропорт", "Корпоративное авто", "Бронирования"} {
		if !strings.Contains(weekBody, fragment) {
			t.Errorf("calendar week does not contain %q", fragment)
		}
	}

	monthReq := bookingTestRequest(
		http.MethodGet, "/calendar?view=month&date=2026-12-20", nil, employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarPage(rec, monthReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("calendar month status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Аэропорт") {
		t.Error("calendar month does not show the booking")
	}

	companionReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/meeting-room/new", "meeting-room",
		url.Values{
			"date":           {"2026-12-20"},
			"start_time":     {"10:00"},
			"end_time":       {"11:00"},
			"with_companion": {"1"},
			"goal":           {"Совещание"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, companionReq)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("meeting companion status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingCompanionForbidden) {
		t.Error("meeting companion response does not show the validation message")
	}

	longGoalReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/meeting-room/new", "meeting-room",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"10:00"},
			"end_time":   {"11:00"},
			"goal":       {strings.Repeat("а", domain.BookingMaxGoalLength+1)},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, longGoalReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("long goal status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingGoalTooLong) {
		t.Error("long goal response does not show the validation message")
	}

	offGridReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/car/new", "car",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"09:15"},
			"end_time":   {"10:00"},
			"goal":       {"Офис"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, offGridReq)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("off-grid time status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingTimeInvalid) {
		t.Error("off-grid response does not show the time validation message")
	}

	missingGoalReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/car/new", "car",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"10:00"},
			"end_time":   {"11:00"},
			"goal":       {"  "},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, missingGoalReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing route status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingRouteRequired) {
		t.Error("missing route response does not show the route validation message")
	}

	shortGoalReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/meeting-room/new", "meeting-room",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"10:00"},
			"end_time":   {"10:30"},
			"goal":       {"на 5"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, shortGoalReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short goal status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingGoalRequired) {
		t.Error("short goal response does not show the goal validation message")
	}

	defaultEndReq := bookingResourceRequest(
		http.MethodPost,
		"/calendar/bookings/meeting-room/new", "meeting-room",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"11:00"},
			"goal":       {"Встреча с клиентом"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, defaultEndReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("default end status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	bookings, err = h.store.CalendarBookings(ctx, 1, "2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatal(err)
	}
	if len(bookings) != 2 {
		t.Fatalf("bookings after validation failures = %+v, want 2", bookings)
	}
	if bookings[0].EndTime != "10:00" || bookings[1].Resource != domain.BookingResourceMeetingRoom ||
		bookings[1].StartTime != "11:00" || bookings[1].EndTime != "12:00" ||
		bookings[1].Goal != "Встреча с клиентом" {
		t.Fatalf("bookings = %+v, want one-hour default end 12:00 and saved goal", bookings)
	}
}

func TestCalendarBookingSeparateScales(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	settings, err := h.store.CompanySettings(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	settings.CarBookingStartTime = "09:00"
	settings.CarBookingEndTime = "18:00"
	settings.CarBookingStepMinutes = 15
	settings.CarBookingDefaultDurationMinutes = 45
	settings.MeetingRoomBookingStartTime = "10:00"
	settings.MeetingRoomBookingEndTime = "12:00"
	settings.MeetingRoomBookingStepMinutes = 30
	settings.MeetingRoomBookingDefaultDurationMinutes = 60
	if err = h.store.SaveCompanySettings(ctx, "admin@alpha.example", settings); err != nil {
		t.Fatal(err)
	}

	carReq := bookingResourceRequest(
		http.MethodPost, "/calendar/bookings/car/new", "car",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"09:15"},
			"end_time":   {"10:00"},
			"goal":       {"Встреча"},
		},
		employee,
	)
	rec := httptest.NewRecorder()
	h.calendarBookingCreate(rec, carReq)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("car booking on custom scale status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}

	meetingReq := bookingResourceRequest(
		http.MethodPost, "/calendar/bookings/meeting-room/new", "meeting-room",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"12:30"},
			"end_time":   {"13:30"},
			"goal":       {"Совещание"},
		},
		employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, meetingReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("meeting booking outside custom scale status = %d, want 400", rec.Code)
	}

	formReq := bookingResourceRequest(
		http.MethodGet, "/calendar/bookings/car/new?date=2026-12-20", "car", nil, employee,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingNew(rec, formReq)
	body := rec.Body.String()
	if !strings.Contains(body, `<option value="09:00" selected>`) ||
		!strings.Contains(body, `<option value="09:45" selected>`) ||
		!strings.Contains(body, `<option value="09:15"`) ||
		strings.Contains(body, `value="08:00"`) {
		t.Errorf("car form does not use the custom 15-minute scale; body: %s", body)
	}
}

func TestCalendarBookingEditPermissionsAndDelete(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatal(err)
	}

	created, err := h.store.CreateCalendarBooking(ctx, employee.ID, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceCar,
		Date:      "2026-12-20",
		StartTime: "09:00",
		EndTime:   "10:00",
		Goal:      "Аэропорт",
	})
	if err != nil {
		t.Fatal(err)
	}

	editReq := bookingTestRequest(
		http.MethodGet, "/calendar/bookings/"+strconv.Itoa(created.ID)+"/edit",
		nil, employee, strconv.Itoa(created.ID),
	)
	rec := httptest.NewRecorder()
	h.calendarBookingEdit(rec, editReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("own edit form status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "Аэропорт") {
		t.Error("edit form does not contain the booking goal")
	}

	adminEditReq := bookingTestRequest(
		http.MethodGet, "/calendar/bookings/"+strconv.Itoa(created.ID)+"/edit",
		nil, admin, strconv.Itoa(created.ID),
	)
	rec = httptest.NewRecorder()
	h.calendarBookingEdit(rec, adminEditReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin edit form status = %d, want 200", rec.Code)
	}

	adminBooking, err := h.store.CreateCalendarBooking(ctx, admin.ID, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "12:00",
		EndTime:   "13:00",
		Goal:      "Совещание",
	})
	if err != nil {
		t.Fatal(err)
	}
	adminID := strconv.Itoa(adminBooking.ID)

	forbiddenGet := bookingTestRequest(
		http.MethodGet, "/calendar/bookings/"+adminID+"/edit", nil, employee, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingEdit(rec, forbiddenGet)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign edit form status = %d, want 403", rec.Code)
	}

	forbiddenUpdate := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+adminID+"/edit",
		url.Values{
			"date":       {"2026-12-20"},
			"start_time": {"12:00"},
			"end_time":   {"13:00"},
			"goal":       {"Чужое"},
		},
		employee, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingUpdate(rec, forbiddenUpdate)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign update status = %d, want 403", rec.Code)
	}

	forbiddenDelete := bookingTestRequest(
		http.MethodPost, "/calendar/bookings/"+adminID+"/delete", nil, employee, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingDelete(rec, forbiddenDelete)
	if rec.Code != http.StatusForbidden {
		t.Errorf("foreign delete status = %d, want 403", rec.Code)
	}

	if _, err = h.store.CalendarBooking(ctx, 1, adminBooking.ID); err != nil {
		t.Fatalf("foreign actions modified the booking: %v", err)
	}

	companionOnUpdate := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+adminID+"/edit",
		url.Values{
			"date":           {"2026-12-21"},
			"start_time":     {"12:00"},
			"end_time":       {"13:30"},
			"with_companion": {"1"},
			"goal":           {"Офис"},
		},
		admin, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingUpdate(rec, companionOnUpdate)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("update with companion status = %d, want 400", rec.Code)
	}

	updateReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+strconv.Itoa(created.ID)+"/edit",
		url.Values{
			"date":       {"2026-12-21"},
			"start_time": {"12:00"},
			"end_time":   {"13:30"},
			"goal":       {"Офис"},
		},
		employee, strconv.Itoa(created.ID),
	)
	rec = httptest.NewRecorder()
	h.calendarBookingUpdate(rec, updateReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("own update status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar/bookings/car?date=2026-12-21&saved=1" {
		t.Errorf("update Location = %q", location)
	}

	updated, err := h.store.CalendarBooking(ctx, 1, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Resource != domain.BookingResourceCar || updated.Date != "2026-12-21" ||
		updated.StartTime != "12:00" || updated.EndTime != "13:30" ||
		updated.WithCompanion || updated.Goal != "Офис" || updated.UserID != employee.ID {
		t.Fatalf("updated booking = %+v", updated)
	}

	deleteReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+strconv.Itoa(created.ID)+"/delete",
		nil, employee, strconv.Itoa(created.ID),
	)
	rec = httptest.NewRecorder()
	h.calendarBookingDelete(rec, deleteReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("own delete status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar/bookings/car?date=2026-12-21&deleted=1" {
		t.Errorf("delete Location = %q", location)
	}
	if _, err = h.store.CalendarBooking(ctx, 1, created.ID); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("deleted booking lookup error = %v, want ErrCalendarBookingNotFound", err)
	}

	adminDeleteReq := bookingTestRequest(
		http.MethodPost, "/calendar/bookings/"+adminID+"/delete", nil, admin, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingDelete(rec, adminDeleteReq)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("admin delete status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
}
