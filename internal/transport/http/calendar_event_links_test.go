package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestCalendarEventAndBookingHaveDirectLinkAnchors(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))
	ctx := context.Background()

	user, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}

	event, err := h.store.CreateCalendarEvent(ctx, user.ID, 1, domain.CalendarEventInput{
		Title:       "Встреча",
		Description: "Обсудить проект",
		DateStart:   "2026-12-17",
		DateEnd:     "2026-12-17",
		StartTime:   "10:00",
		EndTime:     "11:00",
		Kind:        domain.CalendarEventPersonal,
	})
	if err != nil {
		t.Fatalf("CreateCalendarEvent() = %v", err)
	}

	booking, err := h.store.CreateCalendarBooking(ctx, user.ID, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceCar,
		Date:      "2026-12-17",
		StartTime: "12:00",
		EndTime:   "13:00",
		Goal:      "Офис",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking() = %v", err)
	}

	for _, view := range []string{"week", "month"} {
		req := httptest.NewRequest(
			http.MethodGet,
			"/calendar?view="+view+"&date=2026-12-17",
			nil,
		)
		req = addTestUser(req, sessionForUser(user), "csrf-token")
		rec := httptest.NewRecorder()
		h.calendarPage(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200; body:\n%s", view, rec.Code, rec.Body.String())
		}

		body := rec.Body.String()
		for _, fragment := range []string{
			`id="event-` + strconv.Itoa(event.ID) + `"`,
			`id="booking-` + strconv.Itoa(booking.ID) + `"`,
		} {
			if !strings.Contains(body, fragment) {
				t.Errorf("%s: calendar page does not contain anchor %q", view, fragment)
			}
		}
	}
}
