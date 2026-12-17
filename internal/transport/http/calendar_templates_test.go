package http

import (
	"bytes"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

func TestCalendarTemplatesExecuteInEveryView(t *testing.T) {
	h := newFormTestHandler(t, testConfig(t, nil))

	settings := domain.DefaultCalendarSettings(1)
	page := Page{
		Title:            "Календарь",
		User:             domain.User{ID: 1, FirstName: "Анна", LastName: "Петрова"},
		ActiveCompanyID:  1,
		CSRFToken:        "token",
		CalendarSettings: settings,
		CalendarYear:     2026,
		CalendarPrevYear: 2025,
		CalendarNextYear: 2027,
		CalendarDayKinds: calendarDayKindOptions(),
		CalendarKindOptions: []CalendarKindOption{
			{Value: domain.CalendarEventPersonal, Label: "Личное событие"},
		},
		CalendarEvent: &domain.CalendarEvent{
			DateStart: "2026-12-16",
			DateEnd:   "2026-12-16",
			Kind:      domain.CalendarEventPersonal,
		},
		Booking: &domain.CalendarBooking{
			Resource:    domain.BookingResourceCar,
			Date:        "2026-12-16",
			StartTime:   "09:00",
			EndTime:     "10:00",
			BookerName:  "Анна Петрова",
			BookerEmail: "admin@alpha.example",
			Goal:        "Аэропорт",
		},
		BookingDate:          "2026-12-16",
		BookingDateLabel:     bookingDateLabel("2026-12-16"),
		BookingPrevDate:      "2026-12-15",
		BookingNextDate:      "2026-12-17",
		BookingToday:         "2026-12-16",
		BookingResource:      domain.BookingResourceCar,
		BookingResourceSlug:  domain.BookingResourceSlug(domain.BookingResourceCar),
		BookingResourceLabel: domain.BookingResourceLabel(domain.BookingResourceCar),
		BookingCanCompanion:  true,
		BookingScale:         domain.DefaultBookingScale(),
		BookingScaleHint:     bookingScaleHint(domain.DefaultBookingScale()),
		BookingStartOptions:  domain.DefaultBookingScale().StartOptions(),
		BookingEndOptions:    domain.DefaultBookingScale().EndOptions(),
		BookingTimeLabels:    domain.DefaultBookingScale().TimeLabels(),
		BookingTrackHeight:   24 * 22,
	}
	page.CalendarDays = []domain.CalendarDay{
		{ID: 1, Date: "2026-01-01", Kind: domain.CalendarDayPublicHoliday, Name: "Новый год"},
	}

	for _, view := range []string{
		domain.CalendarViewYear,
		domain.CalendarViewMonth,
		domain.CalendarViewWeek,
	} {
		calendar := service.BuildCalendar(service.CalendarInput{
			View:     view,
			Anchor:   time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC),
			Today:    time.Date(2026, time.December, 16, 0, 0, 0, 0, time.UTC),
			Location: time.UTC,
			Settings: settings,
			UserID:   1,
		})
		page.Calendar = &calendar

		var buffer bytes.Buffer
		if err := h.t.ExecuteTemplate(&buffer, "calendar.html", page); err != nil {
			t.Fatalf("calendar.html (%s) = %v", view, err)
		}
	}

	for _, name := range []string{
		"calendar_event_form.html", "calendar_settings.html",
		"calendar_booking_form.html", "calendar_bookings.html",
	} {
		var buffer bytes.Buffer
		if err := h.t.ExecuteTemplate(&buffer, name, page); err != nil {
			t.Fatalf("%s = %v", name, err)
		}
	}
}
