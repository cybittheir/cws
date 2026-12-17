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

func TestCalendarBookingPagesAndCreate(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(2) = %v", err)
	}

	newReq := bookingTestRequest(
		http.MethodGet,
		"/calendar/bookings/new?date=2026-12-20&resource=car&start_time=09:00",
		nil, employee, "",
	)
	rec := httptest.NewRecorder()
	h.calendarBookingNew(rec, newReq)

	if rec.Code != http.StatusOK {
		t.Fatalf("new booking form status = %d, want 200; body: %s", rec.Code, rec.Body.String())
	}
	newBody := rec.Body.String()
	for _, fragment := range []string{
		"Корпоративное авто",
		`name="route"`,
		`name="with_companion"`,
		`<option value="09:00" selected>`,
		`<option value="10:00" selected>`,
		"Петров Иван Алексеевич",
	} {
		if !strings.Contains(newBody, fragment) {
			t.Errorf("new booking form does not contain %q", fragment)
		}
	}

	createReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/new",
		url.Values{
			"resource":       {"car"},
			"date":           {"2026-12-20"},
			"start_time":     {"09:00"},
			"end_time":       {"10:00"},
			"with_companion": {"1"},
			"route":          {"Аэропорт"},
		},
		employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, createReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("create booking status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar/bookings?date=2026-12-20&saved=1" {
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
		!booking.WithCompanion || booking.Route != "Аэропорт" ||
		booking.BookerName != "Петров Иван Алексеевич" || booking.BookerPhone != "205" {
		t.Fatalf("created booking = %+v", booking)
	}

	dayReq := bookingTestRequest(
		http.MethodGet, "/calendar/bookings?date=2026-12-20", nil, employee, "",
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

	shortRouteReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/new",
		url.Values{
			"resource":   {"meeting_room"},
			"date":       {"2026-12-20"},
			"start_time": {"10:00"},
			"end_time":   {"11:00"},
			"route":      {"аб"},
		},
		employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, shortRouteReq)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("short route status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingRouteInvalid) {
		t.Error("short route response does not show the route validation message")
	}

	offGridReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/new",
		url.Values{
			"resource":   {"car"},
			"date":       {"2026-12-20"},
			"start_time": {"09:15"},
			"end_time":   {"10:00"},
			"route":      {"Офис"},
		},
		employee, "",
	)
	rec = httptest.NewRecorder()
	h.calendarBookingCreate(rec, offGridReq)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("off-grid time status = %d, want 400", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), msgCalendarBookingTimeInvalid) {
		t.Error("off-grid response does not show the time validation message")
	}

	defaultEndReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/new",
		url.Values{
			"resource":   {"meeting_room"},
			"date":       {"2026-12-20"},
			"start_time": {"11:00"},
			"route":      {"Переговорная"},
		},
		employee, "",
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
		bookings[1].StartTime != "11:00" || bookings[1].EndTime != "12:00" {
		t.Fatalf("bookings = %+v, want one-hour default end 12:00", bookings)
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
		Route:     "Аэропорт",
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
		t.Error("edit form does not contain the booking route")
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
		Route:     "Совещание",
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
			"resource":   {"meeting_room"},
			"date":       {"2026-12-20"},
			"start_time": {"12:00"},
			"end_time":   {"13:00"},
			"route":      {"Чужое"},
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

	updateReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+strconv.Itoa(created.ID)+"/edit",
		url.Values{
			"resource":       {"meeting_room"},
			"date":           {"2026-12-21"},
			"start_time":     {"12:00"},
			"end_time":       {"13:30"},
			"with_companion": {"1"},
			"route":          {"Офис"},
		},
		employee, strconv.Itoa(created.ID),
	)
	rec = httptest.NewRecorder()
	h.calendarBookingUpdate(rec, updateReq)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("own update status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/calendar/bookings?date=2026-12-21&saved=1" {
		t.Errorf("update Location = %q", location)
	}

	updated, err := h.store.CalendarBooking(ctx, 1, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Resource != domain.BookingResourceMeetingRoom || updated.Date != "2026-12-21" ||
		updated.StartTime != "12:00" || updated.EndTime != "13:30" ||
		!updated.WithCompanion || updated.Route != "Офис" || updated.UserID != employee.ID {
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
	if _, err = h.store.CalendarBooking(ctx, 1, created.ID); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("deleted booking lookup error = %v, want ErrCalendarBookingNotFound", err)
	}

	adminDeleteReq := bookingTestRequest(
		http.MethodPost,
		"/calendar/bookings/"+adminID+"/delete",
		nil, admin, adminID,
	)
	rec = httptest.NewRecorder()
	h.calendarBookingDelete(rec, adminDeleteReq)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("admin delete status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
}
