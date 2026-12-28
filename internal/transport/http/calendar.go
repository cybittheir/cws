package http

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"sort"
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

// DutyDepartmentOption is one department in the personal duty calendar filter.
type DutyDepartmentOption struct {
	ID       int
	Name     string
	Selected bool
	Own      bool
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

	companySettings, err := h.store.CompanySettings(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar company settings: %v", err)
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
	if !companySettings.DutiesEnabled {
		hiddenLayers[domain.CalendarLayerDuties] = true
	}

	vacations, err := h.store.VacationPeriods(
		r.Context(), session.ActiveCompanyID, 0, 0,
	)
	if err != nil {
		h.logger.Printf("load calendar vacations: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	var bookings []domain.CalendarBooking
	if companySettings.AnyBookingEnabled() {
		loadedBookings, err := h.store.CalendarBookings(
			r.Context(), session.ActiveCompanyID, fromKey, toKey,
		)
		if err != nil {
			h.logger.Printf("load calendar bookings: %v", err)
			http.Error(w, "calendar error", http.StatusInternalServerError)
			return
		}
		for _, booking := range loadedBookings {
			if companySettings.BookingEnabled(booking.Resource) {
				bookings = append(bookings, booking)
			}
		}
	}

	var duties []domain.DutyAssignment
	var dutyDepartmentOptions []DutyDepartmentOption
	if companySettings.DutiesEnabled {
		// Also load the day before the visible range so an overnight duty from
		// the previous day can continue into the first visible day.
		dutyFromKey := domain.CalendarDateKey(from.AddDate(0, 0, -1))
		allDuties, loadErr := h.store.DutyAssignments(
			r.Context(), session.ActiveCompanyID, dutyFromKey, toKey,
		)
		if loadErr != nil {
			h.logger.Printf("load calendar duties: %v", loadErr)
			http.Error(w, "calendar error", http.StatusInternalServerError)
			return
		}

		ownDepartmentID := h.employeeDepartmentID(r.Context(), session)
		selectedDepartments := domain.SelectedDutyDepartmentIDs(
			session.User.DutyDepartmentFilterSet,
			session.User.DutyDepartmentIDs,
			ownDepartmentID,
		)
		dutyDepartmentOptions = dutyDepartmentOptionsForCalendar(
			allDuties, fromKey, toKey, selectedDepartments, ownDepartmentID,
		)

		if !hiddenLayers[domain.CalendarLayerDuties] {
			for _, assignment := range allDuties {
				if assignment.DepartmentID > 0 && !selectedDepartments[assignment.DepartmentID] {
					continue
				}
				duties = append(duties, assignment)
			}
		}
	}

	if hiddenLayers[domain.CalendarLayerDays] {
		days = nil
	}
	if hiddenLayers[domain.CalendarLayerBirthdays] {
		birthdays = nil
	}

	// An employee's own vacation belongs to both the personal and the
	// vacation layers: it stays visible when either layer is enabled. When
	// only the personal layer is enabled, colleagues' vacations stay hidden.
	personalVisible := !hiddenLayers[domain.CalendarLayerPersonal]
	vacationsVisible := !hiddenLayers[domain.CalendarLayerVacations]
	switch {
	case vacationsVisible:
	case personalVisible:
		ownVacations := make([]domain.VacationPeriod, 0, len(vacations))
		for _, period := range vacations {
			if period.UserID != 0 && period.UserID == session.User.ID {
				ownVacations = append(ownVacations, period)
			}
		}
		vacations = ownVacations
	default:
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
		Duties:    duties,
		UserID:    session.User.ID,
		CanManage: h.canManageCalendar(session),
	})

	layers := make([]CalendarLayerOption, 0, len(domain.CalendarLayerList()))
	for _, layer := range domain.CalendarLayerList() {
		if layer.Code == domain.CalendarLayerDuties && !companySettings.DutiesEnabled {
			continue
		}
		layers = append(layers, CalendarLayerOption{
			Code:        layer.Code,
			Label:       layer.Label,
			Description: layer.Description,
			Visible:     !hiddenLayers[layer.Code],
		})
	}

	bookingsPath := ""
	if companySettings.CarBookingEnabled {
		bookingsPath = "/calendar/bookings/car"
	} else if companySettings.MeetingRoomBookingEnabled {
		bookingsPath = "/calendar/bookings/meeting-room"
	}

	returnPath := "/calendar?view=" + view + "&date=" + domain.CalendarDateKey(anchor)

	notice := ""
	query := r.URL.Query()
	if query.Get("saved") == "1" {
		notice = msgCalendarLayersSaved
	}
	if query.Has("imported") {
		imported, _ := strconv.Atoi(query.Get("imported"))
		skipped, _ := strconv.Atoi(query.Get("skipped"))
		if imported == 0 && skipped == 0 {
			notice = "В файле не найдено событий для импорта."
		} else if skipped > 0 {
			notice = "Импортировано событий: " + strconv.Itoa(imported) +
				". Пропущено: " + strconv.Itoa(skipped) + "."
		} else {
			notice = "Импортировано событий: " + strconv.Itoa(imported) + "."
		}
	}

	errorMessage := ""
	switch query.Get("import_error") {
	case "no_file":
		errorMessage = msgCalendarImportNoFile
	case "too_large":
		errorMessage = msgCalendarImportTooLarge
	case "bad_file":
		errorMessage = msgCalendarImportBadFile
	case "failed":
		errorMessage = msgCalendarImportFailed
	}

	h.render(w, r, http.StatusOK, "calendar.html", Page{
		Title:                     "Календарь",
		ActivePage:                "calendar",
		User:                      session.User,
		ActiveCompanyID:           session.ActiveCompanyID,
		CSRFToken:                 h.csrfToken(r),
		CanManage:                 h.canManage(session),
		CanManageAccounts:         h.canManageAccounts(session),
		Calendar:                  &calendar,
		CalendarLayers:            layers,
		DutyDepartmentOptions:     dutyDepartmentOptions,
		CalendarReturn:            returnPath,
		CalendarBookingsPath:      bookingsPath,
		CalendarBookingsEnabled:   bookingsPath != "",
		CalendarDutiesEnabled:     companySettings.DutiesEnabled,
		BookingCarEnabled:         companySettings.CarBookingEnabled,
		BookingMeetingRoomEnabled: companySettings.MeetingRoomBookingEnabled,
		DutyCanManage:             companySettings.DutiesEnabled && h.canManageDuties(session),
		Notice:                    notice,
		Error:                     errorMessage,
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
	employeeID, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("employee")))
	if employeeID < 0 {
		employeeID = 0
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

	employeeName := ""
	if employeeID > 0 {
		found := false
		for _, employee := range employees {
			if employee.EmployeeID == employeeID {
				employeeName = employee.FullName()
				found = true
				break
			}
		}
		if !found {
			employeeID = 0
		}
	}

	if employeeID > 0 || departmentID > 0 || tagID > 0 {
		filteredEmployees := make([]domain.VacationEmployee, 0, len(employees))
		allowed := make(map[int]bool)

		for _, employee := range employees {
			if employeeID > 0 && employee.EmployeeID != employeeID {
				continue
			}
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

	companySettings, err := h.store.CompanySettings(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar company settings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}

	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)

	if hiddenLayers[domain.CalendarLayerVacations] {
		periods = nil
	}

	timeline := service.BuildVacationTimeline(year, employees, periods)

	title := "Отпуска компании · " + strconv.Itoa(year)
	switch {
	case employeeName != "":
		title = "Отпуска: " + employeeName + " · " + strconv.Itoa(year)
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
		EmployeeFilter:   employeeID,
	}

	layers := make([]CalendarLayerOption, 0, len(domain.CalendarLayerList()))
	for _, layer := range domain.CalendarLayerList() {
		if layer.Code == domain.CalendarLayerDuties && !companySettings.DutiesEnabled {
			continue
		}
		layers = append(layers, CalendarLayerOption{
			Code:        layer.Code,
			Label:       layer.Label,
			Description: layer.Description,
			Visible:     !hiddenLayers[layer.Code],
		})
	}

	bookingsPath := ""
	if companySettings.CarBookingEnabled {
		bookingsPath = "/calendar/bookings/car"
	} else if companySettings.MeetingRoomBookingEnabled {
		bookingsPath = "/calendar/bookings/meeting-room"
	}

	returnPath := "/calendar?view=team&date=" + calendar.Anchor
	if departmentID > 0 {
		returnPath += "&department=" + strconv.Itoa(departmentID)
	}
	if tagID > 0 {
		returnPath += "&tag=" + strconv.Itoa(tagID)
	}
	if employeeID > 0 {
		returnPath += "&employee=" + strconv.Itoa(employeeID)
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
		CalendarBookingsPath:     bookingsPath,
		CalendarDutiesEnabled:    companySettings.DutiesEnabled,
		DutyCanManage:            companySettings.DutiesEnabled && h.canManageDuties(session),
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

func (h *Handler) employeeDepartmentID(
	ctx context.Context,
	session domain.SessionContext,
) int {
	if session.User.ID <= 0 || session.ActiveCompanyID <= 0 {
		return 0
	}

	employee, err := h.store.VacationEmployeeByUser(
		ctx, session.ActiveCompanyID, session.User.ID,
	)
	if err != nil {
		if !errors.Is(err, repository.ErrVacationEmployee) {
			h.logger.Printf("load employee department for duty filter: %v", err)
		}

		return 0
	}

	return employee.DepartmentID
}

func dutyDepartmentOptionsForCalendar(
	assignments []domain.DutyAssignment,
	fromKey, toKey string,
	selected map[int]bool,
	ownDepartmentID int,
) []DutyDepartmentOption {
	type departmentAccumulator struct {
		id   int
		name string
	}
	byID := make(map[int]departmentAccumulator)

	for _, assignment := range assignments {
		if assignment.DepartmentID <= 0 {
			continue
		}
		if assignment.DateStart > toKey || assignment.DateEnd < fromKey {
			continue
		}
		if _, ok := byID[assignment.DepartmentID]; ok {
			continue
		}
		name := strings.TrimSpace(assignment.DepartmentName)
		if name == "" {
			name = "Подразделение"
		}
		byID[assignment.DepartmentID] = departmentAccumulator{
			id:   assignment.DepartmentID,
			name: name,
		}
	}

	options := make([]DutyDepartmentOption, 0, len(byID))
	for _, department := range byID {
		options = append(options, DutyDepartmentOption{
			ID:       department.id,
			Name:     department.name,
			Selected: selected[department.id],
			Own:      department.id == ownDepartmentID,
		})
	}
	sort.SliceStable(options, func(i, j int) bool {
		left := strings.ToLower(options[i].Name)
		right := strings.ToLower(options[j].Name)
		if left != right {
			return left < right
		}

		return options[i].ID < options[j].ID
	})

	return options
}

func (h *Handler) calendarDutyDepartmentsSave(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	var departmentIDs []int
	for _, raw := range r.Form["duty_departments"] {
		id, err := strconv.Atoi(strings.TrimSpace(raw))
		if err == nil && id > 0 {
			departmentIDs = append(departmentIDs, id)
		}
	}

	if err := h.store.UpdateUserDutyDepartments(
		r.Context(), session.User.ID, departmentIDs,
	); err != nil {
		h.logger.Printf("save duty department filter: %v", err)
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

	companySettings, err := h.store.CompanySettings(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar company settings: %v", err)
		http.Error(w, "calendar error", http.StatusInternalServerError)
		return
	}
	existingHidden := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)

	var hidden []string
	for _, layer := range domain.CalendarLayerList() {
		// Keep the previous preference of a module that is not shown in the
		// layer panel right now, so enabling it later uses the saved choice.
		if layer.Code == domain.CalendarLayerDuties && !companySettings.DutiesEnabled {
			if existingHidden[layer.Code] {
				hidden = append(hidden, layer.Code)
			}
			continue
		}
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
		AllDay:            true,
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

	// Legacy forms and older clients do not send the all-day controls, so an
	// event without them stays all-day. The form adds all_day_form=1 to let an
	// unchecked "Весь день" checkbox mean a timed event.
	allDay := true
	if r.FormValue("all_day_form") == "1" {
		allDay = r.FormValue("all_day") == "1"
	}

	startTime := strings.TrimSpace(r.FormValue("start_time"))
	endTime := strings.TrimSpace(r.FormValue("end_time"))
	missingTime := false
	if allDay {
		startTime = ""
		endTime = ""
	} else if startTime == "" || endTime == "" {
		// Keep timed form submissions strict even though the domain accepts
		// legacy all-day inputs without an explicit AllDay flag.
		missingTime = true
	}

	hideDetails := kind == domain.CalendarEventPersonal &&
		r.FormValue("hide_details") == "1"

	input := domain.CalendarEventInput{
		Title:             strings.TrimSpace(r.FormValue("title")),
		Description:       strings.TrimSpace(r.FormValue("description")),
		DateStart:         strings.TrimSpace(r.FormValue("date_start")),
		DateEnd:           strings.TrimSpace(r.FormValue("date_end")),
		AllDay:            allDay,
		StartTime:         startTime,
		EndTime:           endTime,
		HideDetails:       hideDetails,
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

	if missingTime {
		return input, msgCalendarEventTimeInvalid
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
	case "title is too long":
		return msgCalendarEventTitleTooLong
	case "description is too long":
		return msgCalendarEventDescTooLong
	case "invalid start date", "invalid end date":
		return msgCalendarEventDateInvalid
	case "end date is before start date":
		return msgCalendarEventDateOrder
	case "timed event must last one day":
		return msgCalendarTimedOneDay
	case "invalid event start time", "invalid event end time",
		"event end time is before start time":
		return msgCalendarEventTimeInvalid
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
		AllDay:            input.AllDay,
		StartTime:         input.StartTime,
		EndTime:           input.EndTime,
		HideDetails:       input.HideDetails,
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

	for _, day := range domain.RussianProductionCalendar(year) {
		if _, err := h.store.SaveCalendarDay(
			r.Context(), session.User.ID, session.ActiveCompanyID, day,
		); err != nil {
			h.logger.Printf("seed production calendar: %v", err)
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
		Title:                      "Настройки календаря",
		ActivePage:                 "management",
		User:                       session.User,
		ActiveCompanyID:            session.ActiveCompanyID,
		CSRFToken:                  h.csrfToken(r),
		CanManage:                  h.canManage(session),
		CanManageAccounts:          h.canManageAccounts(session),
		CalendarSettings:           settings,
		CalendarDays:               days,
		CalendarYear:               year,
		CalendarPrevYear:           year - 1,
		CalendarNextYear:           year + 1,
		CalendarDayKinds:           calendarDayKindOptions(),
		CalendarTransfersAvailable: domain.ProductionCalendarHasTransfers(year),
		Notice:                     notice,
		Error:                      message,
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
		return msgCalendarProductionCalendarSeeded
	default:
		return ""
	}
}
