package http

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/service"
)

// CalendarKindOption is one option of the event-kind selector.
type CalendarKindOption struct {
	Value string
	Label string
}

// CalendarLayerOption is one switchable layer of the calendar panel.
type CalendarLayerOption struct {
	Code        string
	Label       string
	Description string
	Visible     bool
}

func (h *Handler) canManageCalendar(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}

	return session.Membership != nil &&
		session.Membership.Active &&
		session.Membership.Role == domain.RoleCompanyAdmin
}

func (h *Handler) requireCalendarAdmin(
	w http.ResponseWriter,
	r *http.Request,
) (domain.SessionContext, bool) {
	session := h.currentUser(r)

	if !h.canManageCalendar(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return session, false
	}

	return session, true
}

func (h *Handler) calendarLocation(session domain.SessionContext) *time.Location {
	if session.Company != nil {
		if location, err := time.LoadLocation(session.Company.TimeZone); err == nil {
			return location
		}
	}

	return time.UTC
}

func (h *Handler) calendarSettings(
	r *http.Request,
	companyID int,
) (domain.CalendarSettings, error) {
	settings, found, err := h.store.CalendarSettings(r.Context(), companyID)
	if err != nil {
		return domain.CalendarSettings{}, err
	}

	if !found {
		settings = domain.DefaultCalendarSettings(companyID)
		settings.WeekStart = h.cfg.Calendar.WeekStartValue()
	}

	return settings, nil
}

func (h *Handler) calendarPage(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	location := h.calendarLocation(session)
	now := time.Now().In(location)

	rawView := strings.TrimSpace(r.URL.Query().Get("view"))
	if rawView == "" {
		// The personal calendar opens in the familiar year overview; the more
		// detailed week and month views stay one click away.
		rawView = domain.CalendarViewYear
	}

	view := service.NormalizeCalendarView(rawView)
	anchor := now

	if raw := strings.TrimSpace(r.URL.Query().Get("date")); raw != "" {
		if parsed, err := domain.ParseCalendarDate(raw); err == nil {
			anchor = time.Date(
				parsed.Year(), parsed.Month(), parsed.Day(), 0, 0, 0, 0, location,
			)
		}
	}

	if view == domain.CalendarViewTeam {
		h.calendarTeamPage(w, r, session, location, now, anchor)
		return
	}

	settings, err := h.calendarSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar settings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	from, to := service.CalendarRange(view, anchor, settings.WeekStart, location)
	fromKey := domain.CalendarDateKey(from)
	toKey := domain.CalendarDateKey(to)

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	loadFrom := from
	if today.Before(loadFrom) {
		loadFrom = today
	}
	loadTo := to
	if horizon := today.AddDate(0, 0, 30); horizon.After(loadTo) {
		loadTo = horizon
	}
	loadFromKey := domain.CalendarDateKey(loadFrom)
	loadToKey := domain.CalendarDateKey(loadTo)

	days, err := h.store.CalendarDays(r.Context(), session.ActiveCompanyID, fromKey, toKey)
	if err != nil {
		h.logger.Printf("load calendar days: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	events, err := h.store.CalendarEvents(
		r.Context(), session.ActiveCompanyID, session.User.ID, loadFromKey, loadToKey,
	)
	if err != nil {
		h.logger.Printf("load calendar events: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	birthdays, err := h.store.Birthdays(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar birthdays: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)

	// Company settings can disable whole layers; the personal panel shows the
	// effective state so a checked layer always has an effect on the page.
	if !settings.ShowHolidays {
		hiddenLayers[domain.CalendarLayerDays] = true
	}
	if !settings.ShowBirthdays {
		hiddenLayers[domain.CalendarLayerBirthdays] = true
	}
	if !settings.ShowEvents {
		for _, code := range []string{
			domain.CalendarLayerPersonal,
			domain.CalendarLayerCompany,
			domain.CalendarLayerProfessional,
			domain.CalendarLayerMemorable,
		} {
			hiddenLayers[code] = true
		}
	}

	vacations, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, 0, 0,
	)
	if err != nil {
		h.logger.Printf("load calendar vacations: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	bookings, err := h.store.CalendarBookings(
		r.Context(), session.ActiveCompanyID, fromKey, toKey,
	)
	if err != nil {
		h.logger.Printf("load calendar bookings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if hiddenLayers[domain.CalendarLayerDays] {
		days = nil
	}
	if hiddenLayers[domain.CalendarLayerBirthdays] {
		birthdays = nil
	}
	if hiddenLayers[domain.CalendarLayerVacations] {
		vacations = nil
	}

	visibleEvents := make([]domain.CalendarEvent, 0, len(events))
	for _, event := range events {
		layer := event.Kind
		if event.Kind == domain.CalendarEventPersonal {
			layer = domain.CalendarLayerPersonal
		}
		if hiddenLayers[layer] {
			continue
		}

		visibleEvents = append(visibleEvents, event)
	}
	events = visibleEvents

	calendar := service.BuildCalendar(service.CalendarInput{
		View:      view,
		Anchor:    anchor,
		Today:     now,
		Location:  location,
		Settings:  settings,
		Days:      days,
		Events:    events,
		Birthdays: birthdays,
		Vacations: vacations,
		Bookings:  bookings,
		UserID:    session.User.ID,
		CanManage: h.canManageCalendar(session),
	})

	layers := make([]CalendarLayerOption, 0, len(domain.CalendarLayerList()))
	for _, layer := range domain.CalendarLayerList() {
		layers = append(layers, CalendarLayerOption{
			Code:        layer.Code,
			Label:       layer.Label,
			Description: layer.Description,
			Visible:     !hiddenLayers[layer.Code],
		})
	}

	returnPath := "/calendar?view=" + view + "&date=" + domain.CalendarDateKey(anchor)

	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = msgCalendarLayersSaved
	}

	h.render(w, r, http.StatusOK, "calendar.html", Page{
		Title:             "Календарь",
		ActivePage:        "calendar",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		Calendar:          &calendar,
		CalendarLayers:    layers,
		CalendarReturn:    returnPath,
		Notice:            notice,
	})
}

func (h *Handler) calendarTeamPage(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	location *time.Location,
	now, anchor time.Time,
) {
	year := anchor.Year()
	departmentID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("department")))
	if departmentID < 0 {
		departmentID = 0
	}
	tagID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("tag")))
	if tagID < 0 {
		tagID = 0
	}

	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for vacations: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	departmentName := ""
	for _, department := range departments {
		if department.ID == departmentID {
			departmentName = department.Name
			break
		}
	}
	if departmentID > 0 && departmentName == "" {
		departmentID = 0
	}

	tags, err := h.store.Tags(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load tags for vacation chart: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	tagName := ""
	if tag, ok := findTag(tags, tagID); ok {
		tagName = tag.Name
	} else {
		tagID = 0
	}

	employeeTags, err := h.store.EmployeeTagsByCompany(
		r.Context(), session.ActiveCompanyID,
	)
	if err != nil {
		h.logger.Printf("load employee tags for vacation chart: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	employees, err := h.store.VacationEmployees(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load employees for vacation chart: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	periods, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, year, 0,
	)
	if err != nil {
		h.logger.Printf("load vacations for chart: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if departmentID > 0 || tagID > 0 {
		filteredEmployees := make([]domain.VacationEmployee, 0, len(employees))
		allowed := make(map[int]bool)

		for _, employee := range employees {
			if departmentID > 0 && employee.DepartmentID != departmentID {
				continue
			}
			if !employeeHasTag(employeeTags, employee.EmployeeID, tagID) {
				continue
			}

			allowed[employee.EmployeeID] = true
			filteredEmployees = append(filteredEmployees, employee)
		}

		filteredPeriods := make([]domain.VacationPeriod, 0, len(periods))
		for _, period := range periods {
			if allowed[period.EmployeeID] {
				filteredPeriods = append(filteredPeriods, period)
			}
		}

		employees = filteredEmployees
		periods = filteredPeriods
	}

	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)

	if hiddenLayers[domain.CalendarLayerVacations] {
		periods = nil
	}

	timeline := service.BuildVacationTimeline(year, employees, periods)

	title := "Отпуска компании · " + strconv.Itoa(year)
	switch {
	case departmentName != "" && tagName != "":
		title = "Отпуска: " + departmentName + " · тег «" + tagName + "» · " + strconv.Itoa(year)
	case departmentName != "":
		title = "Отпуска: " + departmentName + " · " + strconv.Itoa(year)
	case tagName != "":
		title = "Отпуска: тег «" + tagName + "» · " + strconv.Itoa(year)
	}

	calendar := service.CalendarView{
		View:             domain.CalendarViewTeam,
		Anchor:           domain.CalendarDateKey(anchor),
		Title:            title,
		PrevDate:         strconv.Itoa(year-1) + "-01-01",
		NextDate:         strconv.Itoa(year+1) + "-01-01",
		TodayDate:        domain.CalendarDateKey(now),
		Timeline:         &timeline,
		Departments:      departments,
		DepartmentFilter: departmentID,
	}

	layers := make([]CalendarLayerOption, 0, len(domain.CalendarLayerList()))
	for _, layer := range domain.CalendarLayerList() {
		layers = append(layers, CalendarLayerOption{
			Code:        layer.Code,
			Label:       layer.Label,
			Description: layer.Description,
			Visible:     !hiddenLayers[layer.Code],
		})
	}

	returnPath := "/calendar?view=team&date=" + calendar.Anchor
	if departmentID > 0 {
		returnPath += "&department=" + strconv.Itoa(departmentID)
	}
	if tagID > 0 {
		returnPath += "&tag=" + strconv.Itoa(tagID)
	}

	h.render(w, r, http.StatusOK, "calendar_team.html", Page{
		Title:                    "Отпуска компании",
		ActivePage:               "calendar",
		User:                     session.User,
		ActiveCompanyID:          session.ActiveCompanyID,
		CSRFToken:                h.csrfToken(r),
		CanManage:                h.canManage(session),
		CanManageAccounts:        h.canManageAccounts(session),
		Calendar:                 &calendar,
		CalendarLayers:           layers,
		CalendarReturn:           returnPath,
		VacationYear:             year,
		VacationYears:            service.VacationYears(now.In(location)),
		VacationTimeline:         &timeline,
		VacationDepartments:      departments,
		VacationDepartmentFilter: departmentID,
		VacationTagFilter:        tagID,
		Tags:                     tags,
		EmployeeTags:             employeeTags,
		VacationCanManage:        h.canManageVacations(session),
	})
}

func (h *Handler) calendarLayersSave(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	selected := make(map[string]bool)
	for _, code := range r.Form["layers"] {
		if domain.ValidCalendarLayer(code) {
			selected[code] = true
		}
	}

	var hidden []string
	for _, layer := range domain.CalendarLayerList() {
		if !selected[layer.Code] {
			hidden = append(hidden, layer.Code)
		}
	}

	if err := h.store.UpdateUserCalendarLayers(
		r.Context(), session.User.ID, domain.JoinHiddenCalendarLayers(hidden),
	); err != nil {
		h.logger.Printf("save calendar layers: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	target := calendarReturnPath(r.FormValue("return"))
	separator := "?"
	if strings.Contains(target, "?") {
		separator = "&"
	}

	http.Redirect(w, r, target+separator+"saved=1", http.StatusSeeOther)
}

func calendarReturnPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "/calendar"
	}

	target, err := url.Parse(raw)
	if err != nil || target.IsAbs() || target.Host != "" || target.Path != "/calendar" {
		return "/calendar"
	}

	return target.RequestURI()
}

func (h *Handler) calendarEventNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	location := h.calendarLocation(session)
	today := time.Now().In(location)

	date := domain.CalendarDateKey(today)
	if raw := strings.TrimSpace(r.URL.Query().Get("date")); raw != "" {
		if parsed, err := domain.ParseCalendarDate(raw); err == nil {
			date = domain.CalendarDateKey(parsed)
		}
	}

	event := &domain.CalendarEvent{
		DateStart:         date,
		DateEnd:           date,
		Kind:              domain.CalendarEventPersonal,
		Recurrence:        domain.CalendarRecurrenceNone,
		RecurrenceMonth:   int(today.Month()),
		RecurrenceWeekday: 1,
		RecurrenceNth:     1,
	}

	h.renderCalendarEventForm(
		w, r, session, http.StatusOK, "Новое событие",
		"/calendar/events/new", "Создать", event, "",
	)
}

func (h *Handler) calendarEventCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	input, message := calendarEventFromForm(r, session, h.canManageCalendar(session))
	event := calendarEventFromInput(input)

	if message != "" {
		h.renderCalendarEventForm(
			w, r, session, http.StatusBadRequest, "Новое событие",
			"/calendar/events/new", "Создать", event, message,
		)
		return
	}

	created, err := h.store.CreateCalendarEvent(
		r.Context(), session.User.ID, session.ActiveCompanyID, input,
	)
	if err != nil {
		h.calendarEventFormError(w, r, session, event, "/calendar/events/new", "Создать", err)
		return
	}

	http.Redirect(
		w, r,
		"/calendar?view=month&date="+created.DateStart,
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarEventEdit(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	event, err := h.store.CalendarEvent(
		r.Context(), session.ActiveCompanyID, session.User.ID, id,
	)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarEventNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar event: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if event.CompanyWide() && !h.canManageCalendar(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderCalendarEventForm(
		w, r, session, http.StatusOK, "Изменить событие",
		"/calendar/events/"+strconv.Itoa(event.ID)+"/edit", "Сохранить",
		&event, "",
	)
}

func (h *Handler) calendarEventUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	current, err := h.store.CalendarEvent(
		r.Context(), session.ActiveCompanyID, session.User.ID, id,
	)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarEventNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar event: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if current.CompanyWide() && !h.canManageCalendar(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	input, message := calendarEventFromForm(r, session, h.canManageCalendar(session))
	event := calendarEventFromInput(input)
	event.ID = id

	action := "/calendar/events/" + strconv.Itoa(id) + "/edit"

	if message != "" {
		h.renderCalendarEventForm(
			w, r, session, http.StatusBadRequest, "Изменить событие",
			action, "Сохранить", event, message,
		)
		return
	}

	updated, err := h.store.UpdateCalendarEvent(
		r.Context(), session.User.ID, session.ActiveCompanyID, current.UserID,
		id, input,
	)
	if err != nil {
		h.calendarEventFormError(w, r, session, event, action, "Сохранить", err)
		return
	}

	http.Redirect(
		w, r,
		"/calendar?view=month&date="+updated.DateStart,
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarEventDelete(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := calendarEventIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	event, err := h.store.CalendarEvent(
		r.Context(), session.ActiveCompanyID, session.User.ID, id,
	)
	if err != nil {
		if errors.Is(err, repository.ErrCalendarEventNotFound) {
			http.NotFound(w, r)
			return
		}

		h.logger.Printf("load calendar event: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	if event.CompanyWide() && !h.canManageCalendar(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if err = h.store.DeleteCalendarEvent(
		r.Context(), session.User.ID, session.ActiveCompanyID, session.User.ID, id,
	); err != nil && !errors.Is(err, repository.ErrCalendarEventNotFound) {
		h.logger.Printf("delete calendar event: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	http.Redirect(
		w, r,
		"/calendar?view=month&date="+event.DateStart,
		http.StatusSeeOther,
	)
}

func (h *Handler) renderCalendarEventForm(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	title, action, submit string,
	event *domain.CalendarEvent,
	message string,
) {
	page := Page{
		Title:                     title,
		ActivePage:                "calendar",
		User:                      session.User,
		ActiveCompanyID:           session.ActiveCompanyID,
		CSRFToken:                 h.csrfToken(r),
		CanManage:                 h.canManage(session),
		CanManageAccounts:         h.canManageAccounts(session),
		CalendarEvent:             event,
		CalendarKindOptions:       h.calendarKindOptions(session),
		CalendarRecurrenceOptions: calendarRecurrenceOptions(),
		CalendarWeekdays:          domain.CalendarWeekdayOptions(),
		CalendarMonths:            domain.CalendarMonthOptions(),
		FormAction:                action,
		SubmitLabel:               submit,
		Error:                     message,
	}

	h.render(w, r, status, "calendar_event_form.html", page)
}

func (h *Handler) calendarEventFormError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	event *domain.CalendarEvent,
	action, submit string,
	err error,
) {
	message := msgCalendarEventSaveFailed
	status := http.StatusBadRequest

	if !errors.Is(err, repository.ErrCalendarEventInvalid) {
		h.logger.Printf("save calendar event: %v", err)
		status = http.StatusInternalServerError
	}

	h.renderCalendarEventForm(
		w, r, session, status, "Событие", action, submit, event, message,
	)
}

func calendarEventFromForm(
	r *http.Request,
	session domain.SessionContext,
	canManage bool,
) (domain.CalendarEventInput, string) {
	kind := strings.TrimSpace(r.FormValue("kind"))
	if kind == "" {
		kind = domain.CalendarEventPersonal
	}

	if !canManage {
		kind = domain.CalendarEventPersonal
	}

	recurrence := strings.TrimSpace(r.FormValue("recurrence_kind"))
	month, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("recurrence_month")))
	weekday, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("recurrence_weekday")))
	nth, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("recurrence_nth")))
	remind, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("remind_days_before")))

	input := domain.CalendarEventInput{
		Title:             strings.TrimSpace(r.FormValue("title")),
		Description:       strings.TrimSpace(r.FormValue("description")),
		DateStart:         strings.TrimSpace(r.FormValue("date_start")),
		DateEnd:           strings.TrimSpace(r.FormValue("date_end")),
		Kind:              kind,
		Recurrence:        recurrence,
		RecurrenceMonth:   month,
		RecurrenceWeekday: weekday,
		RecurrenceNth:     nth,
		RemindDaysBefore:  remind,
	}

	if input.DateEnd == "" {
		input.DateEnd = input.DateStart
	}

	if err := domain.ValidateCalendarEventInput(input); err != nil {
		return input, calendarEventInputMessage(err)
	}

	return input, ""
}

func calendarEventInputMessage(err error) string {
	switch err.Error() {
	case "title is required":
		return msgCalendarEventTitleRequired
	case "invalid start date", "invalid end date":
		return msgCalendarEventDateInvalid
	case "end date is before start date":
		return msgCalendarEventDateOrder
	case "invalid event kind":
		return msgCalendarEventKindInvalid
	case "recurring event must last one day":
		return msgCalendarRecurringOneDay
	case "invalid recurrence":
		return msgCalendarRecurrenceInvalid
	case "invalid reminder":
		return msgCalendarReminderInvalid
	default:
		return msgCalendarEventSaveFailed
	}
}

func calendarEventFromInput(input domain.CalendarEventInput) *domain.CalendarEvent {
	return &domain.CalendarEvent{
		Title:             input.Title,
		Description:       input.Description,
		DateStart:         input.DateStart,
		DateEnd:           input.DateEnd,
		Kind:              input.Kind,
		Recurrence:        input.Recurrence,
		RecurrenceMonth:   input.RecurrenceMonth,
		RecurrenceWeekday: input.RecurrenceWeekday,
		RecurrenceNth:     input.RecurrenceNth,
		RemindDaysBefore:  input.RemindDaysBefore,
	}
}

func calendarEventIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		return 0, errors.New("invalid calendar event id")
	}

	return id, nil
}

func (h *Handler) calendarKindOptions(
	session domain.SessionContext,
) []CalendarKindOption {
	options := []CalendarKindOption{
		{
			Value: domain.CalendarEventPersonal,
			Label: domain.CalendarEventKindLabel(domain.CalendarEventPersonal),
		},
	}

	if !h.canManageCalendar(session) {
		return options
	}

	for _, kind := range []string{
		domain.CalendarEventCompany,
		domain.CalendarEventProfessional,
		domain.CalendarEventMemorable,
	} {
		options = append(options, CalendarKindOption{
			Value: kind,
			Label: domain.CalendarEventKindLabel(kind),
		})
	}

	return options
}

func calendarRecurrenceOptions() []CalendarKindOption {
	return []CalendarKindOption{
		{
			Value: domain.CalendarRecurrenceNone,
			Label: domain.CalendarRecurrenceLabel(domain.CalendarRecurrenceNone),
		},
		{
			Value: domain.CalendarRecurrenceYearlyDate,
			Label: domain.CalendarRecurrenceLabel(domain.CalendarRecurrenceYearlyDate),
		},
		{
			Value: domain.CalendarRecurrenceNthWeekday,
			Label: domain.CalendarRecurrenceLabel(domain.CalendarRecurrenceNthWeekday),
		},
		{
			Value: domain.CalendarRecurrenceLastWeekday,
			Label: domain.CalendarRecurrenceLabel(domain.CalendarRecurrenceLastWeekday),
		},
	}
}

func (h *Handler) calendarSettingsPage(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireCalendarAdmin(w, r)
	if !ok {
		return
	}

	year := h.calendarYearFromRequest(r)
	h.renderCalendarSettings(
		w, r, session, http.StatusOK, year,
		calendarSettingsNotice(r.URL.Query().Get("status")), "",
	)
}

func (h *Handler) calendarSettingsSave(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireCalendarAdmin(w, r)
	if !ok {
		return
	}

	year := h.calendarYearFromRequest(r)

	weekStart, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("week_start")))
	if weekStart != domain.CalendarWeekStartSunday {
		weekStart = domain.CalendarWeekStartMonday
	}

	settings := domain.CalendarSettings{
		CompanyID:     session.ActiveCompanyID,
		WeekStart:     weekStart,
		ShowWeekends:  r.FormValue("show_weekends") == "1",
		ShowHolidays:  r.FormValue("show_holidays") == "1",
		ShowBirthdays: r.FormValue("show_birthdays") == "1",
		ShowEvents:    r.FormValue("show_events") == "1",
	}

	if err := h.store.SaveCalendarSettings(
		r.Context(), session.User.ID, settings,
	); err != nil {
		h.logger.Printf("save calendar settings: %v", err)
		h.renderCalendarSettings(
			w, r, session, http.StatusInternalServerError, year, "",
			msgCalendarSettingsSaveFailed,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/calendar?status=saved&year="+strconv.Itoa(year),
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarDaySave(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireCalendarAdmin(w, r)
	if !ok {
		return
	}

	input := domain.CalendarDayInput{
		Date: strings.TrimSpace(r.FormValue("date")),
		Kind: strings.TrimSpace(r.FormValue("kind")),
		Name: strings.TrimSpace(r.FormValue("name")),
	}

	year := h.calendarYearFromRequest(r)

	if _, err := h.store.SaveCalendarDay(
		r.Context(), session.User.ID, session.ActiveCompanyID, input,
	); err != nil {
		message := msgCalendarDaySaveFailed
		status := http.StatusBadRequest

		if !errors.Is(err, repository.ErrCalendarDayInvalid) {
			h.logger.Printf("save calendar day: %v", err)
			status = http.StatusInternalServerError
		}

		h.renderCalendarSettings(w, r, session, status, year, "", message)
		return
	}

	parsed, _ := domain.ParseCalendarDate(input.Date)
	if parsed.Year() > 0 {
		year = parsed.Year()
	}

	http.Redirect(
		w, r,
		"/management/calendar?status=day_saved&year="+strconv.Itoa(year),
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarDayDelete(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireCalendarAdmin(w, r)
	if !ok {
		return
	}

	year := h.calendarYearFromRequest(r)
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}

	if err = h.store.DeleteCalendarDay(
		r.Context(), session.User.ID, session.ActiveCompanyID, id,
	); err != nil && !errors.Is(err, repository.ErrCalendarDayNotFound) {
		h.logger.Printf("delete calendar day: %v", err)
		h.renderCalendarSettings(
			w, r, session, http.StatusInternalServerError, year, "",
			msgCalendarDayDeleteFailed,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/calendar?status=day_deleted&year="+strconv.Itoa(year),
		http.StatusSeeOther,
	)
}

func (h *Handler) calendarYearSeed(w http.ResponseWriter, r *http.Request) {
	session, ok := h.requireCalendarAdmin(w, r)
	if !ok {
		return
	}

	year := h.calendarYearFromRequest(r)

	for _, day := range russianHolidays(year) {
		if _, err := h.store.SaveCalendarDay(
			r.Context(), session.User.ID, session.ActiveCompanyID, day,
		); err != nil {
			h.logger.Printf("seed calendar holidays: %v", err)
			h.renderCalendarSettings(
				w, r, session, http.StatusInternalServerError, year, "",
				msgCalendarDaySaveFailed,
			)
			return
		}
	}

	http.Redirect(
		w, r,
		"/management/calendar?status=seeded&year="+strconv.Itoa(year),
		http.StatusSeeOther,
	)
}

func (h *Handler) renderCalendarSettings(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status, year int,
	notice, message string,
) {
	settings, err := h.calendarSettings(r, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar settings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)

	days, err := h.store.CalendarDays(
		r.Context(), session.ActiveCompanyID,
		domain.CalendarDateKey(from), domain.CalendarDateKey(to),
	)
	if err != nil {
		h.logger.Printf("load calendar days: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	page := Page{
		Title:             "Настройки календаря",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
		CalendarSettings:  settings,
		CalendarDays:      days,
		CalendarYear:      year,
		CalendarPrevYear:  year - 1,
		CalendarNextYear:  year + 1,
		CalendarDayKinds:  calendarDayKindOptions(),
		Notice:            notice,
		Error:             message,
	}

	h.render(w, r, status, "calendar_settings.html", page)
}

func (h *Handler) calendarYearFromRequest(r *http.Request) int {
	raw := strings.TrimSpace(r.FormValue("year"))
	if raw == "" {
		raw = strings.TrimSpace(r.URL.Query().Get("year"))
	}

	year, err := strconv.Atoi(raw)
	if err != nil || year < 1900 || year > 2200 {
		return time.Now().Year()
	}

	return year
}

func calendarDayKindOptions() []CalendarKindOption {
	return []CalendarKindOption{
		{
			Value: domain.CalendarDayPublicHoliday,
			Label: domain.CalendarDayKindLabel(domain.CalendarDayPublicHoliday),
		},
		{
			Value: domain.CalendarDayMandatoryOff,
			Label: domain.CalendarDayKindLabel(domain.CalendarDayMandatoryOff),
		},
		{
			Value: domain.CalendarDayWorkingDay,
			Label: domain.CalendarDayKindLabel(domain.CalendarDayWorkingDay),
		},
	}
}

func calendarSettingsNotice(status string) string {
	switch status {
	case "saved":
		return msgCalendarSettingsSaved
	case "day_saved":
		return msgCalendarDaySaved
	case "day_deleted":
		return msgCalendarDayDeleted
	case "seeded":
		return msgCalendarHolidaysSeeded
	default:
		return ""
	}
}

func russianHolidays(year int) []domain.CalendarDayInput {
	holidays := []struct {
		month time.Month
		day   int
		name  string
	}{
		{time.January, 1, "Новогодние каникулы"},
		{time.January, 2, "Новогодние каникулы"},
		{time.January, 3, "Новогодние каникулы"},
		{time.January, 4, "Новогодние каникулы"},
		{time.January, 5, "Новогодние каникулы"},
		{time.January, 6, "Новогодние каникулы"},
		{time.January, 7, "Рождество Христово"},
		{time.January, 8, "Новогодние каникулы"},
		{time.February, 23, "День защитника Отечества"},
		{time.March, 8, "Международный женский день"},
		{time.May, 1, "Праздник Весны и Труда"},
		{time.May, 9, "День Победы"},
		{time.June, 12, "День России"},
		{time.November, 4, "День народного единства"},
	}

	result := make([]domain.CalendarDayInput, 0, len(holidays))

	for _, holiday := range holidays {
		date := time.Date(year, holiday.month, holiday.day, 0, 0, 0, 0, time.UTC)
		result = append(result, domain.CalendarDayInput{
			Date: domain.CalendarDateKey(date),
			Kind: domain.CalendarDayPublicHoliday,
			Name: holiday.name,
		})
	}

	return result
}
