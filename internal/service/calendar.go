package service

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

var (
	calendarMonthsNominative = [...]string{
		"", "Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
		"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь",
	}

	calendarMonthsGenitive = [...]string{
		"", "января", "февраля", "марта", "апреля", "мая", "июня",
		"июля", "августа", "сентября", "октября", "ноября", "декабря",
	}

	calendarWeekdaysShort = [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}
)

// calendarReminderHorizonDays matches the maximum remind_days_before value: an
// event further away than this cannot have an active reminder today.
const calendarReminderHorizonDays = 30

// CalendarEventView is one event prepared for the calendar template.
type CalendarEventView struct {
	ID           int
	Title        string
	Description  string
	DateStart    string
	DateEnd      string
	Kind         string
	KindLabel    string
	RepeatLabel  string
	Editable     bool
	SpansDays    bool
	AllDay       bool
	StartTime    string
	EndTime      string
	TimeLabel    string
	HideDetails  bool
	Hidden       bool
	StartMinutes int
	EndMinutes   int
	Top          float64
	Height       float64
	Left         float64
	Width        float64
}

// CalendarReminder is one upcoming event shown in the reminders panel.
type CalendarReminder struct {
	EventID   int
	Title     string
	Date      string
	DateLabel string
	Kind      string
	KindLabel string
	DaysLeft  int
	Editable  bool
}

// CalendarDayView is one day cell of a month, week or year grid.
type CalendarDayView struct {
	Date        string
	Day         int
	Weekday     string
	InMonth     bool
	IsToday     bool
	IsWeekend   bool
	IsHoliday   bool
	IsWorking   bool
	IsDayOff    bool
	HolidayName string
	Birthdays   []string
	Events      []CalendarEventView
	// PersonalEvents are personal records (own and colleagues' presence),
	// SharedEvents are company-wide layers. AllDayEvents and TimedEvents split
	// events for the week view sections.
	PersonalEvents []CalendarEventView
	SharedEvents   []CalendarEventView
	AllDayEvents   []CalendarEventView
	TimedEvents    []CalendarEventView
	Vacations      []CalendarVacationView
	Bookings       []CalendarBookingView
	Duties         []CalendarDutyView
	HasItems       bool
}

// CalendarDutyView is one duty shift (or a part of an overnight shift) shown
// in a calendar day cell.
type CalendarDutyView struct {
	ID           int
	DOMID        string
	EmployeeID   int
	Employee     string
	DateStart    string
	DateEnd      string
	Note         string
	StartTime    string
	EndTime      string
	TimeLabel    string
	Mode         string
	AllDay       bool
	Continuation bool
	StartMinutes int
	EndMinutes   int
	Top          float64
	Height       float64
	Left         float64
	Width        float64
}

// CalendarBookingView is one car or meeting-room booking shown in a day cell.
type CalendarBookingView struct {
	ID            int
	Date          string
	Resource      string
	ResourceLabel string
	TimeRange     string
	BookerName    string
	Goal          string
	WithCompanion bool
	Editable      bool
	StartMinutes  int
	EndMinutes    int
	Top           float64
	Height        float64
	Left          float64
	Width         float64
}

// CalendarVacationView is one vacation segment shown in a calendar cell.
type CalendarVacationView struct {
	ID          int
	Employee    string
	DateStart   string
	DateEnd     string
	Status      string
	StatusLabel string
	Own         bool
	SpansDays   bool
}

// CalendarWeekView is a single row of seven days.
type CalendarWeekView struct {
	Days []CalendarDayView
}

// CalendarMonthView is one month grid.
type CalendarMonthView struct {
	Year      int
	Month     int
	Name      string
	FirstDate string
	Weekdays  []string
	Weeks     []CalendarWeekView
}

// CalendarView is the complete data required by the calendar template.
type CalendarView struct {
	View      string
	Anchor    string
	Title     string
	PrevDate  string
	NextDate  string
	TodayDate string
	WeekStart int
	Weekdays  []string
	Month     CalendarMonthView
	Months    []CalendarMonthView
	Week      CalendarWeekView
	Reminders []CalendarReminder
	CanManage bool
	// GridStartMinutes, GridEndMinutes, GridHeight and GridHours describe the
	// week-view time grid (08:00–20:00 by default, widened for earlier or
	// later timed events).
	GridStartMinutes int
	GridEndMinutes   int
	GridHeight       int
	GridHours        []string
	// Timeline is set only for the team (Gantt) view.
	Timeline         *domain.VacationTimeline
	Departments      []domain.Department
	DepartmentFilter int
	EmployeeFilter   int
}

// CalendarInput contains everything the pure calendar builder needs.
type CalendarInput struct {
	View      string
	Anchor    time.Time
	Today     time.Time
	Location  *time.Location
	Settings  domain.CalendarSettings
	Days      []domain.CalendarDay
	Events    []domain.CalendarEvent
	Birthdays []repository.BirthdayRecord
	Vacations []domain.VacationPeriod
	Bookings  []domain.CalendarBooking
	Duties    []domain.DutyAssignment
	UserID    int
	CanManage bool
}

type preparedCalendarEvent struct {
	event domain.CalendarEvent
	start time.Time
	end   time.Time
}

type calendarBuilder struct {
	location  *time.Location
	settings  domain.CalendarSettings
	today     time.Time
	overrides map[string]domain.CalendarDay
	events    []preparedCalendarEvent
	birthdays []repository.BirthdayRecord
	vacations []domain.VacationPeriod
	bookings  []domain.CalendarBooking
	duties    []domain.DutyAssignment
	userID    int
	canManage bool
}

// NormalizeCalendarView returns a supported view, defaulting to week.
func NormalizeCalendarView(view string) string {
	switch view {
	case domain.CalendarViewYear,
		domain.CalendarViewMonth,
		domain.CalendarViewWeek,
		domain.CalendarViewTeam:
		return view
	default:
		return domain.CalendarViewWeek
	}
}

// StartOfCalendarWeek returns the first day of the week containing date.
func StartOfCalendarWeek(date time.Time, weekStart int) time.Time {
	date = dateOnly(date, date.Location())

	weekday := int(date.Weekday())
	if weekStart != domain.CalendarWeekStartSunday {
		weekStart = domain.CalendarWeekStartMonday
	}

	offset := (weekday - weekStart + 7) % 7

	return date.AddDate(0, 0, -offset)
}

// CalendarRange returns the inclusive date range that has to be loaded from
// the repository for the given view and anchor.
func CalendarRange(
	view string,
	anchor time.Time,
	weekStart int,
	location *time.Location,
) (time.Time, time.Time) {
	if location == nil {
		location = time.UTC
	}

	anchor = dateOnly(anchor, location)

	switch NormalizeCalendarView(view) {
	case domain.CalendarViewYear:
		first := time.Date(anchor.Year(), time.January, 1, 0, 0, 0, 0, location)
		last := time.Date(anchor.Year(), time.December, 31, 0, 0, 0, 0, location)

		return first.AddDate(0, 0, -7), last.AddDate(0, 0, 7)
	case domain.CalendarViewMonth:
		first := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, location)
		start, weeks := monthGridStart(first, weekStart, location)

		return start, start.AddDate(0, 0, weeks*7-1)
	default:
		start := StartOfCalendarWeek(anchor, weekStart)

		return start, start.AddDate(0, 0, 6)
	}
}

// BuildCalendar computes month, week and year grids from raw repository data.
func BuildCalendar(in CalendarInput) CalendarView {
	location := in.Location
	if location == nil {
		location = time.UTC
	}

	settings := in.Settings
	settings.WeekStart = normalizeCalendarWeekStart(settings.WeekStart)

	view := NormalizeCalendarView(in.View)
	anchor := dateOnly(in.Anchor, location)
	today := dateOnly(in.Today.In(location), location)

	overrides := make(map[string]domain.CalendarDay, len(in.Days))
	for _, day := range in.Days {
		overrides[day.Date] = day
	}

	viewFrom, viewTo := CalendarRange(view, anchor, settings.WeekStart, location)
	expandFrom := earliestDate(viewFrom, today)
	expandTo := latestDate(viewTo, today.AddDate(0, 0, calendarReminderHorizonDays))

	builder := calendarBuilder{
		location:  location,
		settings:  settings,
		today:     today,
		overrides: overrides,
		events:    prepareCalendarEvents(in.Events, location, expandFrom, expandTo),
		birthdays: in.Birthdays,
		vacations: in.Vacations,
		bookings:  in.Bookings,
		duties:    in.Duties,
		userID:    in.UserID,
		canManage: in.CanManage,
	}

	result := CalendarView{
		View:      view,
		TodayDate: domain.CalendarDateKey(today),
		WeekStart: settings.WeekStart,
		Weekdays:  settings.WeekdayLabels(),
		CanManage: in.CanManage,
	}

	switch view {
	case domain.CalendarViewYear:
		first := time.Date(anchor.Year(), time.January, 1, 0, 0, 0, 0, location)
		for month := time.January; month <= time.December; month++ {
			monthFirst := time.Date(anchor.Year(), month, 1, 0, 0, 0, 0, location)
			result.Months = append(result.Months, builder.buildMonth(monthFirst))
		}

		result.Anchor = domain.CalendarDateKey(first)
		result.Title = strconv.Itoa(anchor.Year())
		result.PrevDate = domain.CalendarDateKey(first.AddDate(-1, 0, 0))
		result.NextDate = domain.CalendarDateKey(first.AddDate(1, 0, 0))
	case domain.CalendarViewMonth:
		first := time.Date(anchor.Year(), anchor.Month(), 1, 0, 0, 0, 0, location)
		result.Month = builder.buildMonth(first)
		result.Anchor = domain.CalendarDateKey(first)
		result.Title = calendarMonthsNominative[first.Month()] + " " +
			strconv.Itoa(first.Year())
		result.PrevDate = domain.CalendarDateKey(first.AddDate(0, -1, 0))
		result.NextDate = domain.CalendarDateKey(first.AddDate(0, 1, 0))
	default:
		start := StartOfCalendarWeek(anchor, settings.WeekStart)
		result.Week = builder.buildWeek(start)
		result.Anchor = domain.CalendarDateKey(start)
		result.Title = calendarWeekTitle(start)
		result.PrevDate = domain.CalendarDateKey(start.AddDate(0, 0, -7))
		result.NextDate = domain.CalendarDateKey(start.AddDate(0, 0, 7))

		gridStart, gridEnd := weekGridBounds(result.Week)
		result.GridStartMinutes = gridStart
		result.GridEndMinutes = gridEnd
		result.GridHeight = gridEnd - gridStart
		for minutes := gridStart; minutes < gridEnd; minutes += 60 {
			result.GridHours = append(
				result.GridHours, domain.FormatBookingMinutes(minutes),
			)
		}
		layoutWeekGrid(&result.Week, gridStart, gridEnd)
	}

	result.Reminders = builder.buildReminders()

	return result
}

func (b calendarBuilder) buildWeek(start time.Time) CalendarWeekView {
	var week CalendarWeekView

	for i := 0; i < 7; i++ {
		week.Days = append(week.Days, b.buildDay(start.AddDate(0, 0, i), true))
	}

	return week
}

func (b calendarBuilder) buildMonth(first time.Time) CalendarMonthView {
	first = dateOnly(first, b.location)
	start, weeks := monthGridStart(first, b.settings.WeekStart, b.location)

	month := CalendarMonthView{
		Year:      first.Year(),
		Month:     int(first.Month()),
		Name:      calendarMonthsNominative[first.Month()],
		FirstDate: domain.CalendarDateKey(first),
		Weekdays:  b.settings.WeekdayLabels(),
	}

	for weekIndex := 0; weekIndex < weeks; weekIndex++ {
		var week CalendarWeekView

		for dayIndex := 0; dayIndex < 7; dayIndex++ {
			date := start.AddDate(0, 0, weekIndex*7+dayIndex)
			week.Days = append(week.Days, b.buildDay(date, date.Month() == first.Month()))
		}

		month.Weeks = append(month.Weeks, week)
	}

	return month
}

func (b calendarBuilder) buildDay(date time.Time, inMonth bool) CalendarDayView {
	date = dateOnly(date, b.location)
	key := domain.CalendarDateKey(date)
	weekday := date.Weekday()

	day := CalendarDayView{
		Date:      key,
		Day:       date.Day(),
		Weekday:   calendarWeekdaysShort[weekday],
		InMonth:   inMonth,
		IsToday:   key == domain.CalendarDateKey(b.today),
		IsWeekend: weekday == time.Saturday || weekday == time.Sunday,
		IsDayOff:  weekday == time.Saturday || weekday == time.Sunday,
	}

	if override, ok := b.overrides[key]; ok {
		switch override.Kind {
		case domain.CalendarDayWorkingDay:
			day.IsWorking = true
			day.IsHoliday = false
			day.IsDayOff = false
		case domain.CalendarDayPublicHoliday, domain.CalendarDayMandatoryOff:
			day.IsHoliday = true
			day.IsDayOff = true

			if b.settings.ShowHolidays {
				day.HolidayName = override.Name
				if day.HolidayName == "" {
					day.HolidayName = domain.CalendarDayKindLabel(override.Kind)
				}
			}
		}
	}

	if b.settings.ShowBirthdays {
		day.Birthdays = b.birthdaysOn(date)
	}

	if b.settings.ShowEvents {
		day.Events = b.eventsOn(date)

		for _, event := range day.Events {
			if event.Kind == domain.CalendarEventPersonal {
				day.PersonalEvents = append(day.PersonalEvents, event)
			} else {
				day.SharedEvents = append(day.SharedEvents, event)
			}
			if event.AllDay {
				day.AllDayEvents = append(day.AllDayEvents, event)
			} else {
				day.TimedEvents = append(day.TimedEvents, event)
			}
		}

		sort.SliceStable(day.TimedEvents, func(i, j int) bool {
			if day.TimedEvents[i].StartMinutes != day.TimedEvents[j].StartMinutes {
				return day.TimedEvents[i].StartMinutes < day.TimedEvents[j].StartMinutes
			}
			if day.TimedEvents[i].EndMinutes != day.TimedEvents[j].EndMinutes {
				return day.TimedEvents[i].EndMinutes < day.TimedEvents[j].EndMinutes
			}

			return day.TimedEvents[i].ID < day.TimedEvents[j].ID
		})
	}

	day.Vacations = b.vacationsOn(date)
	day.Bookings = b.bookingsOn(date)
	day.Duties = b.dutiesOn(date)
	day.HasItems = len(day.Birthdays) > 0 || len(day.Events) > 0 ||
		len(day.Vacations) > 0 || len(day.Bookings) > 0 || len(day.Duties) > 0

	return day
}

func (b calendarBuilder) dutiesOn(date time.Time) []CalendarDutyView {
	key := domain.CalendarDateKey(date)
	previousKey := domain.CalendarDateKey(date.AddDate(0, 0, -1))

	var views []CalendarDutyView

	for _, assignment := range b.duties {
		if assignment.DateStart == "" || assignment.DateEnd == "" {
			continue
		}
		activeToday := key >= assignment.DateStart && key <= assignment.DateEnd
		activePrevious := previousKey >= assignment.DateStart && previousKey <= assignment.DateEnd
		if !activeToday && !activePrevious {
			continue
		}

		employee := strings.TrimSpace(assignment.EmployeeName)
		if employee == "" {
			employee = "Сотрудник"
		}

		shift := assignment.Shift()
		base := CalendarDutyView{
			ID:         assignment.ID,
			DOMID:      fmt.Sprintf("duty-%d", assignment.ID),
			EmployeeID: assignment.EmployeeID,
			Employee:   employee,
			DateStart:  assignment.DateStart,
			DateEnd:    assignment.DateEnd,
			Note:       assignment.Note,
			Mode:       shift.Mode(),
			TimeLabel:  shift.Label(),
		}

		if activeToday {
			switch shift.Mode() {
			case domain.DutyShiftModeWorkingDay:
				base.StartTime = domain.DutyWorkingDayStart
				base.EndTime = domain.DutyWorkingDayEnd
				base.StartMinutes = shift.StartMinutes()
				base.EndMinutes = shift.EndMinutes()
				views = append(views, base)
			case domain.DutyShiftModeDaily:
				base.AllDay = true
				base.StartTime = shift.Start
				switch {
				case assignment.DateStart == assignment.DateEnd:
					base.TimeLabel = "круглосуточно, с " + shift.Start + " до " + shift.Start
				case key == assignment.DateStart:
					base.TimeLabel = "круглосуточно, с " + shift.Start
				case key == assignment.DateEnd:
					base.TimeLabel = "до " + shift.Start
				default:
					base.TimeLabel = "круглосуточно"
				}
				views = append(views, base)
			default:
				start := shift.StartMinutes()
				end := shift.EndMinutes()
				base.StartTime = shift.Start
				base.EndTime = shift.End
				base.StartMinutes = start
				if shift.Overnight() {
					base.EndTime = "24:00"
					end = 24 * 60
				}
				base.EndMinutes = end
				views = append(views, base)
			}
		}

		// An overnight shift started on the previous day continues into today.
		if activePrevious && shift.Mode() == domain.DutyShiftModeTimed && shift.Overnight() {
			end := shift.EndMinutes()
			if end > 0 && end < 24*60 {
				continuation := base
				continuation.DOMID = fmt.Sprintf("duty-%d-cont-%s", assignment.ID, key)
				continuation.Continuation = true
				continuation.StartTime = "00:00"
				continuation.EndTime = shift.End
				continuation.StartMinutes = 0
				continuation.EndMinutes = end
				views = append(views, continuation)
			}
		}
	}

	return views
}

func (b calendarBuilder) bookingsOn(date time.Time) []CalendarBookingView {
	key := domain.CalendarDateKey(date)

	var views []CalendarBookingView

	for _, booking := range b.bookings {
		if booking.Date != key {
			continue
		}

		booker := booking.BookerName
		if booker == "" {
			booker = booking.BookerEmail
		}

		startMinutes, _ := domain.ParseBookingMinutes(booking.StartTime)
		endMinutes, _ := domain.ParseBookingMinutes(booking.EndTime)

		views = append(views, CalendarBookingView{
			ID:            booking.ID,
			Date:          booking.Date,
			Resource:      booking.Resource,
			ResourceLabel: booking.ResourceLabel(),
			TimeRange:     booking.TimeRangeLabel(),
			BookerName:    booker,
			Goal:          booking.Goal,
			WithCompanion: booking.WithCompanion,
			Editable:      booking.UserID == b.userID || b.canManage,
			StartMinutes:  startMinutes,
			EndMinutes:    endMinutes,
		})
	}

	return views
}

func (b calendarBuilder) vacationsOn(date time.Time) []CalendarVacationView {
	var views []CalendarVacationView

	for _, period := range b.vacations {
		if !period.Published() {
			continue
		}

		start, err := time.ParseInLocation(
			domain.CalendarDateLayout, period.ScheduledStart(), b.location,
		)
		if err != nil {
			continue
		}
		end, err := time.ParseInLocation(
			domain.CalendarDateLayout, period.ScheduledEnd(), b.location,
		)
		if err != nil || end.Before(start) {
			continue
		}

		start = dateOnly(start, b.location)
		end = dateOnly(end, b.location)

		if date.Before(start) || date.After(end) {
			continue
		}

		name := period.FullName()
		if name == "" {
			name = "Сотрудник"
		}

		views = append(views, CalendarVacationView{
			ID:          period.ID,
			Employee:    name,
			DateStart:   period.ScheduledStart(),
			DateEnd:     period.ScheduledEnd(),
			Status:      period.Status,
			StatusLabel: domain.VacationStatusLabel(period.Status),
			Own:         period.UserID != 0 && period.UserID == b.userID,
			SpansDays:   period.ScheduledStart() != period.ScheduledEnd(),
		})
	}

	return views
}

func (b calendarBuilder) birthdaysOn(date time.Time) []string {
	var names []string

	for _, record := range b.birthdays {
		if !birthdayMatchesDate(date, record) {
			continue
		}

		name := birthdayName(record.LastName, record.FirstName)
		if name != "" {
			names = append(names, name)
		}
	}

	return names
}

func (b calendarBuilder) eventsOn(date time.Time) []CalendarEventView {
	var events []CalendarEventView

	for _, prepared := range b.events {
		if date.Before(prepared.start) || date.After(prepared.end) {
			continue
		}

		event := prepared.event
		allDay := calendarEventIsAllDay(event)
		startTime := strings.TrimSpace(event.StartTime)
		endTime := strings.TrimSpace(event.EndTime)
		startMinutes, endMinutes := 0, 0
		timeLabel := ""

		if !allDay {
			startMinutes, _ = domain.ParseBookingMinutes(startTime)
			endMinutes, _ = domain.ParseBookingMinutes(endTime)
			timeLabel = startTime + "–" + endTime
		}

		// Colleagues always see that a personal event occupies time, but its
		// title and description are hidden when the owner asked for privacy.
		hidden := event.Kind == domain.CalendarEventPersonal &&
			event.UserID != b.userID && event.HideDetails
		title := event.Title
		description := event.Description
		if hidden {
			title = "Занято"
			description = ""
		}

		events = append(events, CalendarEventView{
			ID:           event.ID,
			Title:        title,
			Description:  description,
			DateStart:    domain.CalendarDateKey(prepared.start),
			DateEnd:      domain.CalendarDateKey(prepared.end),
			Kind:         event.Kind,
			KindLabel:    domain.CalendarEventKindLabel(event.Kind),
			RepeatLabel:  repeatLabel(event),
			Editable:     b.eventEditable(event),
			SpansDays:    prepared.start != prepared.end,
			AllDay:       allDay,
			StartTime:    startTime,
			EndTime:      endTime,
			TimeLabel:    timeLabel,
			HideDetails:  event.HideDetails,
			Hidden:       hidden,
			StartMinutes: startMinutes,
			EndMinutes:   endMinutes,
		})
	}

	return events
}

// calendarEventIsAllDay treats legacy events without a time range as all-day.
func calendarEventIsAllDay(event domain.CalendarEvent) bool {
	if event.AllDay || event.StartTime == "" || event.EndTime == "" {
		return true
	}

	start, okStart := domain.ParseBookingMinutes(event.StartTime)
	end, okEnd := domain.ParseBookingMinutes(event.EndTime)

	return !okStart || !okEnd || end <= start
}

// buildReminders returns upcoming events whose reminder window is already open.
func (b calendarBuilder) buildReminders() []CalendarReminder {
	if !b.settings.ShowEvents {
		return nil
	}

	horizon := b.today.AddDate(0, 0, calendarReminderHorizonDays)

	var reminders []CalendarReminder

	for _, prepared := range b.events {
		event := prepared.event
		if event.Kind == domain.CalendarEventPersonal && event.UserID != b.userID {
			continue
		}
		if event.RemindDaysBefore <= 0 {
			continue
		}
		if prepared.start.Before(b.today) || prepared.start.After(horizon) {
			continue
		}

		remindFrom := prepared.start.AddDate(0, 0, -event.RemindDaysBefore)
		if b.today.Before(remindFrom) {
			continue
		}

		reminders = append(reminders, CalendarReminder{
			EventID:   event.ID,
			Title:     event.Title,
			Date:      domain.CalendarDateKey(prepared.start),
			DateLabel: calendarDateLabel(prepared.start),
			Kind:      event.Kind,
			KindLabel: domain.CalendarEventKindLabel(event.Kind),
			DaysLeft:  int(prepared.start.Sub(b.today).Hours() / 24),
			Editable:  b.eventEditable(event),
		})
	}

	sort.SliceStable(reminders, func(i, j int) bool {
		if reminders[i].Date != reminders[j].Date {
			return reminders[i].Date < reminders[j].Date
		}

		return reminders[i].Title < reminders[j].Title
	})

	if len(reminders) > 12 {
		reminders = reminders[:12]
	}

	return reminders
}

func (b calendarBuilder) eventEditable(event domain.CalendarEvent) bool {
	return (event.UserID != 0 && event.UserID == b.userID) ||
		(event.UserID == 0 && b.canManage)
}

func repeatLabel(event domain.CalendarEvent) string {
	if !event.Recurs() {
		return ""
	}

	return domain.CalendarRecurrenceLabel(event.Recurrence)
}

// prepareCalendarEvents expands recurring events into occurrences that overlap
// the requested date range.
func prepareCalendarEvents(
	events []domain.CalendarEvent,
	location *time.Location,
	from, to time.Time,
) []preparedCalendarEvent {
	prepared := make([]preparedCalendarEvent, 0, len(events))

	for _, event := range events {
		start, err := time.ParseInLocation(domain.CalendarDateLayout, event.DateStart, location)
		if err != nil {
			continue
		}

		end, err := time.ParseInLocation(domain.CalendarDateLayout, event.DateEnd, location)
		if err != nil || end.Before(start) {
			end = start
		}

		start = dateOnly(start, location)
		end = dateOnly(end, location)

		if !event.Recurs() {
			if end.Before(from) || start.After(to) {
				continue
			}

			prepared = append(prepared, preparedCalendarEvent{
				event: event,
				start: start,
				end:   end,
			})

			continue
		}

		for year := from.Year(); year <= to.Year(); year++ {
			occurrence, ok := recurringOccurrence(event, year, location)
			if !ok || occurrence.Before(from) || occurrence.After(to) {
				continue
			}

			prepared = append(prepared, preparedCalendarEvent{
				event: event,
				start: occurrence,
				end:   occurrence,
			})
		}
	}

	return prepared
}

// recurringOccurrence returns the single-day occurrence of a recurring event
// in the given year.
func recurringOccurrence(
	event domain.CalendarEvent,
	year int,
	location *time.Location,
) (time.Time, bool) {
	anchor, err := time.ParseInLocation(domain.CalendarDateLayout, event.DateStart, location)
	if err != nil {
		return time.Time{}, false
	}

	// A recurring event does not exist before its anchor year.
	if year < anchor.Year() {
		return time.Time{}, false
	}

	switch event.Recurrence {
	case domain.CalendarRecurrenceYearlyDate:
		day := anchor.Day()
		// 29 February is observed on 28 February in non-leap years, matching
		// birthday handling.
		if anchor.Month() == time.February && day == 29 && !isLeapYear(year) {
			day = 28
		}

		return time.Date(year, anchor.Month(), day, 0, 0, 0, 0, location), true
	case domain.CalendarRecurrenceNthWeekday:
		month := time.Month(event.RecurrenceMonth)
		if month < time.January || month > time.December {
			return time.Time{}, false
		}
		first := time.Date(year, month, 1, 0, 0, 0, 0, location)
		offset := (event.RecurrenceWeekday - int(first.Weekday()) + 7) % 7
		day := 1 + offset + (event.RecurrenceNth-1)*7
		if day > daysInMonth(year, month, location) {
			return time.Time{}, false
		}

		return time.Date(year, month, day, 0, 0, 0, 0, location), true
	case domain.CalendarRecurrenceLastWeekday:
		month := time.Month(event.RecurrenceMonth)
		if month < time.January || month > time.December {
			return time.Time{}, false
		}
		last := time.Date(year, month+1, 0, 0, 0, 0, 0, location)
		offset := (int(last.Weekday()) - event.RecurrenceWeekday + 7) % 7

		return last.AddDate(0, 0, -offset), true
	default:
		return anchor, true
	}
}

func daysInMonth(year int, month time.Month, location *time.Location) int {
	return time.Date(year, month+1, 0, 0, 0, 0, 0, location).Day()
}

func calendarDateLabel(date time.Time) string {
	return fmt.Sprintf("%d %s", date.Day(), calendarMonthsGenitive[date.Month()])
}

func earliestDate(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}

func latestDate(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}

func birthdayMatchesDate(date time.Time, record repository.BirthdayRecord) bool {
	if int(date.Month()) == record.Month && date.Day() == record.Day {
		return true
	}

	// 29 February is celebrated on 28 February in non-leap years.
	return record.Month == 2 && record.Day == 29 &&
		date.Month() == time.February && date.Day() == 28 &&
		!isLeapYear(date.Year())
}

func isLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func calendarWeekTitle(start time.Time) string {
	end := start.AddDate(0, 0, 6)

	if start.Month() == end.Month() {
		return fmt.Sprintf(
			"%d–%d %s %d",
			start.Day(), end.Day(), calendarMonthsGenitive[start.Month()], start.Year(),
		)
	}

	if start.Year() == end.Year() {
		return fmt.Sprintf(
			"%d %s – %d %s %d",
			start.Day(), calendarMonthsGenitive[start.Month()],
			end.Day(), calendarMonthsGenitive[end.Month()],
			start.Year(),
		)
	}

	return fmt.Sprintf(
		"%d %s %d – %d %s %d",
		start.Day(), calendarMonthsGenitive[start.Month()], start.Year(),
		end.Day(), calendarMonthsGenitive[end.Month()], end.Year(),
	)
}

// monthGridStart returns the first cell of the month grid and its week count.
func monthGridStart(
	first time.Time,
	weekStart int,
	location *time.Location,
) (time.Time, int) {
	first = dateOnly(first, location)

	if weekStart != domain.CalendarWeekStartSunday {
		weekStart = domain.CalendarWeekStartMonday
	}

	offset := (int(first.Weekday()) - weekStart + 7) % 7
	start := first.AddDate(0, 0, -offset)
	daysInMonth := time.Date(
		first.Year(), first.Month()+1, 0, 0, 0, 0, 0, location,
	).Day()

	total := offset + daysInMonth
	weeks := (total + 6) / 7
	if weeks < 5 {
		weeks = 5
	}

	return start, weeks
}

func dateOnly(date time.Time, location *time.Location) time.Time {
	if location == nil {
		location = time.UTC
	}

	date = date.In(location)

	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, location)
}

func normalizeCalendarWeekStart(value int) int {
	if value == domain.CalendarWeekStartSunday {
		return domain.CalendarWeekStartSunday
	}

	return domain.CalendarWeekStartMonday
}

// weekGridBounds computes the hour grid used by the week view. It starts with
// the default 08:00–20:00 window and widens it when timed events or bookings
// fall outside that window.
func weekGridBounds(week CalendarWeekView) (int, int) {
	start := domain.CalendarDayGridStartMinutes
	end := domain.CalendarDayGridEndMinutes

	consider := func(itemStart, itemEnd int) {
		if itemStart < start {
			start = itemStart
		}
		if itemEnd > end {
			end = itemEnd
		}
	}

	for _, day := range week.Days {
		for _, event := range day.TimedEvents {
			consider(event.StartMinutes, event.EndMinutes)
		}
		for _, booking := range day.Bookings {
			if booking.EndMinutes > booking.StartMinutes {
				consider(booking.StartMinutes, booking.EndMinutes)
			}
		}
		for _, duty := range day.Duties {
			if !duty.AllDay && duty.EndMinutes > duty.StartMinutes {
				consider(duty.StartMinutes, duty.EndMinutes)
			}
		}
	}

	if start < 0 {
		start = 0
	}
	if end > 24*60 {
		end = 24 * 60
	}

	start = start / 60 * 60
	if end%60 != 0 {
		end = (end/60 + 1) * 60
	}
	if start >= end {
		return domain.CalendarDayGridStartMinutes, domain.CalendarDayGridEndMinutes
	}

	return start, end
}

// layoutWeekGrid positions timed events and bookings on each day track and
// spreads overlapping items across lanes.
func layoutWeekGrid(week *CalendarWeekView, startMinutes, endMinutes int) {
	if endMinutes <= startMinutes {
		return
	}
	total := float64(endMinutes - startMinutes)

	type gridSeed struct {
		start        int
		end          int
		lane         int
		cluster      int
		eventIndex   int
		bookingIndex int
		dutyIndex    int
	}

	for dayIndex := range week.Days {
		day := &week.Days[dayIndex]
		seeds := make([]gridSeed, 0, len(day.TimedEvents)+len(day.Bookings)+len(day.Duties))

		for eventIndex := range day.TimedEvents {
			event := &day.TimedEvents[eventIndex]
			start, end := event.StartMinutes, event.EndMinutes
			if start < startMinutes {
				start = startMinutes
			}
			if end > endMinutes {
				end = endMinutes
			}
			if end <= start {
				continue
			}

			seeds = append(seeds, gridSeed{
				start:        start,
				end:          end,
				eventIndex:   eventIndex,
				bookingIndex: -1,
				dutyIndex:    -1,
			})
		}

		for bookingIndex := range day.Bookings {
			booking := &day.Bookings[bookingIndex]
			start, end := booking.StartMinutes, booking.EndMinutes
			if start < startMinutes {
				start = startMinutes
			}
			if end > endMinutes {
				end = endMinutes
			}
			if end <= start {
				continue
			}

			seeds = append(seeds, gridSeed{
				start:        start,
				end:          end,
				eventIndex:   -1,
				bookingIndex: bookingIndex,
				dutyIndex:    -1,
			})
		}

		for dutyIndex := range day.Duties {
			duty := &day.Duties[dutyIndex]
			if duty.AllDay {
				continue
			}
			start, end := duty.StartMinutes, duty.EndMinutes
			if start < startMinutes {
				start = startMinutes
			}
			if end > endMinutes {
				end = endMinutes
			}
			if end <= start {
				continue
			}

			seeds = append(seeds, gridSeed{
				start:        start,
				end:          end,
				eventIndex:   -1,
				bookingIndex: -1,
				dutyIndex:    dutyIndex,
			})
		}

		sort.SliceStable(seeds, func(i, j int) bool {
			if seeds[i].start != seeds[j].start {
				return seeds[i].start < seeds[j].start
			}
			if seeds[i].end != seeds[j].end {
				return seeds[i].end > seeds[j].end
			}
			if seeds[i].eventIndex != seeds[j].eventIndex {
				return seeds[i].eventIndex > seeds[j].eventIndex
			}
			if seeds[i].bookingIndex != seeds[j].bookingIndex {
				return seeds[i].bookingIndex > seeds[j].bookingIndex
			}

			return seeds[i].dutyIndex < seeds[j].dutyIndex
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

		for _, seed := range seeds {
			lanes := clusterLanes[seed.cluster]
			if lanes < 1 {
				lanes = 1
			}

			top := float64(seed.start-startMinutes) / total * 100
			height := float64(seed.end-seed.start) / total * 100
			left := float64(seed.lane) / float64(lanes) * 100
			width := 100 / float64(lanes)

			if seed.eventIndex >= 0 {
				event := &day.TimedEvents[seed.eventIndex]
				event.Top = top
				event.Height = height
				event.Left = left
				event.Width = width
				continue
			}
			if seed.bookingIndex >= 0 {
				booking := &day.Bookings[seed.bookingIndex]
				booking.Top = top
				booking.Height = height
				booking.Left = left
				booking.Width = width
				continue
			}
			if seed.dutyIndex >= 0 {
				duty := &day.Duties[seed.dutyIndex]
				duty.Top = top
				duty.Height = height
				duty.Left = left
				duty.Width = width
			}
		}
	}
}
