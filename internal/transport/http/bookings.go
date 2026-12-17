package http

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

// BookingListView is one booking in the day list.
type BookingListView struct {
	domain.CalendarBooking
	CanEdit bool
}

// BookingBlockView is one booking positioned on the 30-minute day grid.
// Top, Height, Left and Width are percentages of the resource track.
type BookingBlockView struct {
	domain.CalendarBooking
	CanEdit bool
	Top     float64
	Height  float64
	Left    float64
	Width   float64
}

var bookingWeekdaysFull = [...]string{
	"воскресенье", "понедельник", "вторник", "среда",
	"четверг", "пятница", "суббота",
}

var bookingMonthsGenitive = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

func (h *Handler) bookingDateFromRequest(
	r *http.Request,
	location *time.Location,
	fallback time.Time,
) string {
	raw := strings.TrimSpace(r.URL.Query().Get("date"))
	if parsed, err := domain.ParseCalendarDate(raw); err == nil {
		return domain.CalendarDateKey(parsed)
	}

	return domain.CalendarDateKey(fallback.In(location))
}

func bookingTimeLabels() []string {
	labels := make([]string, 0, 24*60/domain.BookingTimeStepMinutes)
	for minutes := 0; minutes < 24*60; minutes += domain.BookingTimeStepMinutes {
		labels = append(labels, domain.FormatBookingMinutes(minutes))
	}

	return labels
}

func bookingDateLabel(date string) string {
	parsed, err := domain.ParseCalendarDate(date)
	if err != nil {
		return date
	}

	return fmt.Sprintf(
		"%d %s %d, %s",
		parsed.Day(),
		bookingMonthsGenitive[parsed.Month()],
		parsed.Year(),
		bookingWeekdaysFull[parsed.Weekday()],
	)
}

func (h *Handler) calendarBookingsPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	location := h.calendarLocation(session)
	now := time.Now().In(location)
	date := h.bookingDateFromRequest(r, location, now)

	bookings, err := h.store.CalendarBookings(
		r.Context(), session.ActiveCompanyID, date, date,
	)
	if err != nil {
		h.logger.Printf("load calendar bookings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	canManageCalendar := h.canManageCalendar(session)
	list := make([]BookingListView, 0, len(bookings))
	for _, booking := range bookings {
		list = append(list, BookingListView{
			CalendarBooking: booking,
			CanEdit:         booking.UserID == session.User.ID || canManageCalendar,
		})
	}

	carBlocks := buildBookingBlocks(bookings, domain.BookingResourceCar, session, canManageCalendar)
	meetingBlocks := buildBookingBlocks(bookings, domain.BookingResourceMeetingRoom, session, canManageCalendar)

	parsed, _ := domain.ParseCalendarDate(date)
	prevDate := domain.CalendarDateKey(parsed.AddDate(0, 0, -1))
	nextDate := domain.CalendarDateKey(parsed.AddDate(0, 0, 1))

	notice := ""
	switch r.URL.Query().Get("saved") {
	case "1":
		notice = msgCalendarBookingSaved
	}
	if r.URL.Query().Get("deleted") == "1" {
		notice = msgCalendarBookingDeleted
	}

	h.render(w, r, http.StatusOK, "calendar_bookings.html", Page{
		Title:                "Бронирования",
		ActivePage:           "calendar",
		User:                 session.User,
		ActiveCompanyID:      session.ActiveCompanyID,
		CSRFToken:            h.csrfToken(r),
		CanManage:            h.canManage(session),
		CanManageAccounts:    h.canManageAccounts(session),
		BookingDate:          date,
		BookingDateLabel:     bookingDateLabel(date),
		BookingPrevDate:      prevDate,
		BookingNextDate:      nextDate,
		BookingToday:         domain.CalendarDateKey(now),
		Bookings:             list,
		BookingCarBlocks:     carBlocks,
		BookingMeetingBlocks: meetingBlocks,
		BookingTimeLabels:    bookingTimeLabels(),
		Notice:               notice,
	})
}

func buildBookingBlocks(
	bookings []domain.CalendarBooking,
	resource string,
	session domain.SessionContext,
	canManageCalendar bool,
) []BookingBlockView {
	type blockSeed struct {
		booking domain.CalendarBooking
		start   int
		end     int
		lane    int
		cluster int
	}

	seeds := make([]blockSeed, 0, len(bookings))
	for _, booking := range bookings {
		if booking.Resource != resource {
			continue
		}

		start, okStart := domain.ParseBookingMinutes(booking.StartTime)
		end, okEnd := domain.ParseBookingMinutes(booking.EndTime)
		if !okStart || !okEnd || end <= start {
			continue
		}

		seeds = append(seeds, blockSeed{
			booking: booking,
			start:   start,
			end:     end,
		})
	}

	sort.SliceStable(seeds, func(i, j int) bool {
		if seeds[i].start != seeds[j].start {
			return seeds[i].start < seeds[j].start
		}
		if seeds[i].end != seeds[j].end {
			return seeds[i].end < seeds[j].end
		}

		return seeds[i].booking.ID < seeds[j].booking.ID
	})

	cluster := -1
	clusterEnd := -1
	var laneEnds []int
	var clusterLanes []int

	for i := range seeds {
		seed := &seeds[i]

		if cluster == -1 || seed.start >= clusterEnd {
			cluster++
			clusterEnd = seed.end
			laneEnds = nil
			clusterLanes = append(clusterLanes, 0)
		} else if seed.end > clusterEnd {
			clusterEnd = seed.end
		}

		lane := -1
		for laneIndex, laneEnd := range laneEnds {
			if laneEnd <= seed.start {
				lane = laneIndex
				break
			}
		}
		if lane == -1 {
			lane = len(laneEnds)
			laneEnds = append(laneEnds, seed.end)
		} else {
			laneEnds[lane] = seed.end
		}

		if len(laneEnds) > clusterLanes[cluster] {
			clusterLanes[cluster] = len(laneEnds)
		}

		seed.lane = lane
		seed.cluster = cluster
	}

	dayMinutes := float64(24 * 60)
	blocks := make([]BookingBlockView, 0, len(seeds))

	for _, seed := range seeds {
		lanes := clusterLanes[seed.cluster]
		if lanes < 1 {
			lanes = 1
		}

		blocks = append(blocks, BookingBlockView{
			CalendarBooking: seed.booking,
			CanEdit:         seed.booking.UserID == session.User.ID || canManageCalendar,
			Top:             float64(seed.start) / dayMinutes * 100,
			Height:          float64(seed.end-seed.start) / dayMinutes * 100,
			Left:            float64(seed.lane) / float64(lanes) * 100,
			Width:           100 / float64(lanes),
		})
	}

	return blocks
}

func (h *Handler) calendarBookingNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	location := h.calendarLocation(session)
	now := time.Now().In(location)
	date := h.bookingDateFromRequest(r, location, now)

	resource := strings.TrimSpace(r.URL.Query().Get("resource"))
	if !domain.ValidBookingResource(resource) {
		resource = domain.BookingResourceCar
	}

	start := strings.TrimSpace(r.URL.Query().Get("start_time"))
	if minutes, ok := domain.ParseBookingMinutes(start); !ok || minutes >= 24*60 {
		start = "09:00"
	}

	booking := &domain.CalendarBooking{
		Resource:    resource,
		Date:        date,
		StartTime:   start,
		EndTime:     domain.DefaultBookingEnd(start),
		UserID:      session.User.ID,
		BookerName:  bookingUserDisplayName(session.User),
		BookerEmail: session.User.Email,
	}

	h.renderCalendarBookingForm(
		w, r, session, http.StatusOK, "Новое бронирование",
		"/calendar/bookings/new", "Забронировать", booking, "",
	)
}

func (h *Handler) calendarBookingCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	input, message := calendarBookingFromForm(r)
	booking := bookingFromInput(input, session.User)
	if message != "" {
		h.renderCalendarBookingForm(
			w, r, session, http.StatusBadRequest, "Новое бронирование",
			"/calendar/bookings/new", "Забронировать", booking, message,
		)
		return
	}

	created, err := h.store.CreateCalendarBooking(
		r.Context(), session.User.ID, session.ActiveCompanyID, input,
	)
	if err != nil {
		h.calendarBookingFormError(
			w, r, session, booking, "/calendar/bookings/new", "Забронировать", err,
		)
		return
	}

	http.Redirect(
		w, r,
		"/calendar/bookings?date="+created.Date+"&saved=1",
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarBookingEdit(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	booking, err := h.store.CalendarBooking(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarBookingNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar booking: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if !h.canEditBooking(session, booking) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderCalendarBookingForm(
		w, r, session, http.StatusOK, "Изменить бронирование",
		"/calendar/bookings/"+strconv.Itoa(booking.ID)+"/edit", "Сохранить",
		&booking, "",
	)
}

func (h *Handler) calendarBookingUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	current, err := h.store.CalendarBooking(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarBookingNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar booking: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if !h.canEditBooking(session, current) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	input, message := calendarBookingFromForm(r)
	booking := bookingFromInput(input, session.User)
	booking.ID = id
	booking.UserID = current.UserID
	booking.BookerName = current.BookerName
	booking.BookerEmail = current.BookerEmail
	booking.BookerPhone = current.BookerPhone

	action := "/calendar/bookings/" + strconv.Itoa(id) + "/edit"

	if message != "" {
		h.renderCalendarBookingForm(
			w, r, session, http.StatusBadRequest, "Изменить бронирование",
			action, "Сохранить", booking, message,
		)
		return
	}

	updated, err := h.store.UpdateCalendarBooking(
		r.Context(), session.User.ID, session.ActiveCompanyID, id, input,
	)
	if err != nil {
		h.calendarBookingFormError(
			w, r, session, booking, action, "Сохранить", err,
		)
		return
	}

	http.Redirect(
		w, r,
		"/calendar/bookings?date="+updated.Date+"&saved=1",
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarBookingDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	booking, err := h.store.CalendarBooking(r.Context(), session.ActiveCompanyID, id)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarBookingNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar booking: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if !h.canEditBooking(session, booking) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err = h.store.DeleteCalendarBooking(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
	); err != nil && !errors.Is(err, repository.ErrCalendarBookingNotFound) {
		h.logger.Printf("delete calendar booking: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	http.Redirect(
		w, r,
		"/calendar/bookings?date="+booking.Date+"&deleted=1",
		http.StatusSeeOther,
	)
}

func (h *Handler) canEditBooking(
	session domain.SessionContext,
	booking domain.CalendarBooking,
) bool {
	return booking.UserID == session.User.ID || h.canManageCalendar(session)
}

func (h *Handler) renderCalendarBookingForm(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, action, submit string,
	booking *domain.CalendarBooking,
	message string,
) {
	page := Page{
		Title:                  title,
		ActivePage:             "calendar",
		User:                   session.User,
		ActiveCompanyID:        session.ActiveCompanyID,
		CSRFToken:              h.csrfToken(r),
		CanManage:              h.canManage(session),
		CanManageAccounts:      h.canManageAccounts(session),
		Booking:                booking,
		BookingDate:            booking.Date,
		FormAction:             action,
		SubmitLabel:            submit,
		BookingResourceOptions: domain.BookingResourceOptions(),
		BookingStartOptions:    domain.BookingStartTimeOptions(),
		BookingEndOptions:      domain.BookingEndTimeOptions(),
		Error:                  message,
	}

	h.render(w, r, status, "calendar_booking_form.html", page)
}

func (h *Handler) calendarBookingFormError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	booking *domain.CalendarBooking,
	action, submit string,
	err error,
) {
	message := msgCalendarBookingSaveFailed
	status := http.StatusBadRequest

	if errors.Is(err, repository.ErrCalendarBookingInvalid) {
		message = calendarBookingInputMessage(err)
	} else {
		h.logger.Printf("save calendar booking: %v", err)
		status = http.StatusInternalServerError
	}

	h.renderCalendarBookingForm(
		w, r, session, status, "Бронирование", action, submit, booking, message,
	)
}

func calendarBookingFromForm(r *http.Request) (domain.CalendarBookingInput, string) {
	input := domain.CalendarBookingInput{
		Resource:      strings.TrimSpace(r.FormValue("resource")),
		Date:          strings.TrimSpace(r.FormValue("date")),
		StartTime:     strings.TrimSpace(r.FormValue("start_time")),
		EndTime:       strings.TrimSpace(r.FormValue("end_time")),
		WithCompanion: r.FormValue("with_companion") == "1",
		Route:         strings.Join(strings.Fields(r.FormValue("route")), " "),
	}

	if input.EndTime == "" && input.StartTime != "" {
		input.EndTime = domain.DefaultBookingEnd(input.StartTime)
	}

	if err := domain.ValidateCalendarBookingInput(input); err != nil {
		return input, calendarBookingInputMessage(err)
	}

	return input, ""
}

func calendarBookingInputMessage(err error) string {
	message := err.Error()

	switch {
	case strings.Contains(message, "invalid booking resource"):
		return msgCalendarBookingResourceInvalid
	case strings.Contains(message, "invalid booking date"):
		return msgCalendarBookingDateInvalid
	case strings.Contains(message, "invalid booking start time"),
		strings.Contains(message, "invalid booking end time"),
		strings.Contains(message, "end time is before start time"):
		return msgCalendarBookingTimeInvalid
	case strings.Contains(message, "route is required"):
		return msgCalendarBookingRouteRequired
	case strings.Contains(message, "invalid booking route"):
		return msgCalendarBookingRouteInvalid
	default:
		return msgCalendarBookingSaveFailed
	}
}

func bookingFromInput(
	input domain.CalendarBookingInput,
	user domain.User,
) *domain.CalendarBooking {
	return &domain.CalendarBooking{
		Resource:      input.Resource,
		Date:          input.Date,
		StartTime:     input.StartTime,
		EndTime:       input.EndTime,
		UserID:        user.ID,
		BookerName:    bookingUserDisplayName(user),
		BookerEmail:   user.Email,
		WithCompanion: input.WithCompanion,
		Route:         input.Route,
	}
}

func bookingUserDisplayName(user domain.User) string {
	parts := make([]string, 0, 3)
	for _, part := range []string{user.LastName, user.FirstName, user.MiddleName} {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			parts = append(parts, trimmed)
		}
	}

	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	if name := strings.TrimSpace(user.Name); name != "" {
		return name
	}

	return user.Email
}
