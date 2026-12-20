package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestCalendarBookingLifecycle(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	created, err := store.CreateCalendarBooking(ctx, 1, 1, domain.CalendarBookingInput{
		Resource:      domain.BookingResourceCar,
		Date:          "2026-12-20",
		StartTime:     "09:00",
		EndTime:       "10:00",
		WithCompanion: true,
		Goal:          "  Аэропорт  ",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking() = %v", err)
	}
	if created.ID == 0 || created.UserID != 1 {
		t.Fatalf("created booking = %+v", created)
	}
	if created.BookerName != "Петрова Анна" || created.BookerEmail != "admin@alpha.example" {
		t.Errorf("booker = %q <%s>, want Петрова Анна <admin@alpha.example>", created.BookerName, created.BookerEmail)
	}
	if created.BookerPhone != "101" {
		t.Errorf("booker phone = %q, want 101", created.BookerPhone)
	}
	if !created.WithCompanion || created.Goal != "Аэропорт" {
		t.Errorf("booking flags = %+v", created)
	}

	meeting, err := store.CreateCalendarBooking(ctx, 2, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "10:00",
		EndTime:   "11:30",
		Goal:      "Переговоры",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking(meeting) = %v", err)
	}
	if meeting.BookerName != "Петров Иван Алексеевич" || meeting.BookerPhone != "205" {
		t.Errorf("meeting booker = %+v", meeting)
	}

	bookings, err := store.CalendarBookings(ctx, 1, "2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatalf("CalendarBookings() = %v", err)
	}
	if len(bookings) != 2 || bookings[0].ID != created.ID || bookings[1].ID != meeting.ID {
		t.Fatalf("bookings = %+v, want both ordered by start time", bookings)
	}

	otherDay, err := store.CalendarBookings(ctx, 1, "2026-12-21", "2026-12-21")
	if err != nil {
		t.Fatalf("CalendarBookings(other day) = %v", err)
	}
	if len(otherDay) != 0 {
		t.Fatalf("other day bookings = %+v, want none", otherDay)
	}

	foreign, err := store.CalendarBookings(ctx, 2, "2026-12-20", "2026-12-20")
	if err != nil {
		t.Fatalf("CalendarBookings(foreign) = %v", err)
	}
	if len(foreign) != 0 {
		t.Fatalf("foreign company bookings = %+v, want none", foreign)
	}

	if _, err = store.CalendarBooking(ctx, 2, created.ID); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("foreign CalendarBooking error = %v, want ErrCalendarBookingNotFound", err)
	}

	updated, err := store.UpdateCalendarBooking(ctx, 2, 1, created.ID, domain.CalendarBookingInput{
		Resource:      domain.BookingResourceMeetingRoom,
		Date:          "2026-12-21",
		StartTime:     "09:30",
		EndTime:       "11:00",
		WithCompanion: false,
		Goal:          "Офис",
	})
	if err != nil {
		t.Fatalf("UpdateCalendarBooking() = %v", err)
	}
	if updated.Resource != domain.BookingResourceMeetingRoom || updated.Date != "2026-12-21" ||
		updated.StartTime != "09:30" || updated.EndTime != "11:00" ||
		updated.WithCompanion || updated.Goal != "Офис" {
		t.Errorf("updated booking = %+v", updated)
	}
	if updated.UserID != 1 {
		t.Errorf("update changed booker from 1 to %d", updated.UserID)
	}

	if _, err = store.UpdateCalendarBooking(ctx, 1, 2, created.ID, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceCar,
		Date:      "2026-12-21",
		StartTime: "09:00",
		EndTime:   "10:00",
		Goal:      "Офис",
	}); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("foreign update error = %v, want ErrCalendarBookingNotFound", err)
	}

	if err = store.DeleteCalendarBooking(ctx, 1, 2, created.ID); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("foreign delete error = %v, want ErrCalendarBookingNotFound", err)
	}
	if err = store.DeleteCalendarBooking(ctx, 1, 1, created.ID); err != nil {
		t.Fatalf("DeleteCalendarBooking() = %v", err)
	}
	if _, err = store.CalendarBooking(ctx, 1, created.ID); !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		t.Fatalf("deleted booking lookup error = %v, want ErrCalendarBookingNotFound", err)
	}
}

func TestCalendarBookingRequiresGoalWithWord(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	for _, goal := range []string{"", "   ", "Аэ", "на 5"} {
		_, err := store.CreateCalendarBooking(ctx, 1, 1, domain.CalendarBookingInput{
			Resource:  domain.BookingResourceMeetingRoom,
			Date:      "2026-12-20",
			StartTime: "10:00",
			EndTime:   "11:00",
			Goal:      goal,
		})
		if !errors.Is(err, repository.ErrCalendarBookingInvalid) {
			t.Errorf("goal %q error = %v, want ErrCalendarBookingInvalid", goal, err)
		}
	}

	meeting, err := store.CreateCalendarBooking(ctx, 1, 1, domain.CalendarBookingInput{
		Resource:  domain.BookingResourceMeetingRoom,
		Date:      "2026-12-20",
		StartTime: "10:00",
		EndTime:   "11:00",
		Goal:      "  Встреча   с клиентом  ",
	})
	if err != nil {
		t.Fatalf("CreateCalendarBooking(with goal) = %v", err)
	}
	if meeting.Goal != "Встреча с клиентом" || meeting.WithCompanion {
		t.Errorf("meeting with goal = %+v", meeting)
	}
}

func TestCalendarBookingValidationErrors(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	invalidInputs := []domain.CalendarBookingInput{
		{
			Resource:  "helicopter",
			Date:      "2026-12-20",
			StartTime: "09:00",
			EndTime:   "10:00",
			Goal:      "Аэропорт",
		},
		{
			Resource:  domain.BookingResourceCar,
			Date:      "2026-12-20",
			StartTime: "09:15",
			EndTime:   "10:00",
			Goal:      "Аэропорт",
		},
		{
			Resource:  domain.BookingResourceCar,
			Date:      "2026-12-20",
			StartTime: "10:00",
			EndTime:   "09:00",
			Goal:      "Аэропорт",
		},
		{
			Resource:      domain.BookingResourceMeetingRoom,
			Date:          "2026-12-20",
			StartTime:     "09:00",
			EndTime:       "10:00",
			WithCompanion: true,
			Goal:          "Совещание",
		},
		{
			Resource:  domain.BookingResourceCar,
			Date:      "2026-12-20",
			StartTime: "09:00",
			EndTime:   "10:00",
			Goal:      string(make([]rune, domain.BookingMaxGoalLength+1)),
		},
		{
			Resource:  domain.BookingResourceCar,
			Date:      "2026-12-20",
			StartTime: "07:30",
			EndTime:   "08:30",
			Goal:      "Аэропорт",
		},
	}

	for _, input := range invalidInputs {
		if _, err := store.CreateCalendarBooking(ctx, 1, 1, input); !errors.Is(err, repository.ErrCalendarBookingInvalid) {
			t.Errorf("CreateCalendarBooking(%+v) error = %v, want ErrCalendarBookingInvalid", input, err)
		}
	}
}
