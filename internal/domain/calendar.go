package domain

import (
	"fmt"
	"strings"
	"time"
)

// Calendar views supported by the core calendar.
const (
	CalendarViewYear  = "year"
	CalendarViewMonth = "month"
	CalendarViewWeek  = "week"
	// CalendarViewTeam is a Gantt-style view of company or department vacations.
	CalendarViewTeam = "team"
)

// Calendar day kinds stored in calendar_days.
// They form the production calendar overlaying the base grid.
const (
	CalendarDayPublicHoliday = "public_holiday"
	CalendarDayMandatoryOff  = "mandatory_off"
	CalendarDayWorkingDay    = "working_day"
)

// Calendar event kinds. Personal events belong to one user, all other kinds
// are company-wide layers managed by company administrators.
const (
	CalendarEventPersonal     = "personal"
	CalendarEventCompany      = "company"
	CalendarEventProfessional = "professional"
	CalendarEventMemorable    = "memorable"
)

// Calendar event recurrence rules. A recurring event is stored once and is
// expanded into concrete dates by the calendar service.
const (
	CalendarRecurrenceNone        = "none"
	CalendarRecurrenceYearlyDate  = "yearly_date"
	CalendarRecurrenceNthWeekday  = "nth_weekday"
	CalendarRecurrenceLastWeekday = "last_weekday"
)

// Calendar week starts. Sunday is 0 to match time.Weekday.
const (
	CalendarWeekStartSunday = 0
	CalendarWeekStartMonday = 1
)

// CalendarDateLayout is the storage and URL format for calendar dates.
const CalendarDateLayout = "2006-01-02"

// Default calendar day-grid bounds. The week view uses this 08:00–20:00 grid
// for timed events and bookings unless an earlier or later event needs a
// wider range.
const (
	CalendarDayGridStartMinutes = 8 * 60
	CalendarDayGridEndMinutes   = 20 * 60
)

// CalendarSettings are per-company calendar options.
type CalendarSettings struct {
	CompanyID     int
	WeekStart     int
	ShowWeekends  bool
	ShowHolidays  bool
	ShowBirthdays bool
	ShowEvents    bool
}

// DefaultCalendarSettings returns the defaults for a company that never saved
// calendar settings: Monday first, all layers enabled.
func DefaultCalendarSettings(companyID int) CalendarSettings {
	return CalendarSettings{
		CompanyID:     companyID,
		WeekStart:     CalendarWeekStartMonday,
		ShowWeekends:  true,
		ShowHolidays:  true,
		ShowBirthdays: true,
		ShowEvents:    true,
	}
}

// WeekdayLabels returns the short weekday labels starting from WeekStart.
func (s CalendarSettings) WeekdayLabels() []string {
	full := [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}
	start := s.WeekStart
	if start != CalendarWeekStartSunday {
		start = CalendarWeekStartMonday
	}

	labels := make([]string, 0, 7)
	for i := 0; i < 7; i++ {
		labels = append(labels, full[(start+i)%7])
	}

	return labels
}

// CalendarDay is a holiday or a production-calendar override of one date.
// A working_day turns a weekend or holiday into a working day; public_holiday
// and mandatory_off turn a workday into a day off.
type CalendarDay struct {
	ID        int
	CompanyID int
	Date      string
	Kind      string
	Name      string
}

// KindLabel returns the Russian label of the day kind.
func (d CalendarDay) KindLabel() string {
	return CalendarDayKindLabel(d.Kind)
}

// CalendarDayInput is the editable part of a CalendarDay.
type CalendarDayInput struct {
	Date string
	Kind string
	Name string
}

// CalendarEvent is a company-wide or personal calendar entry. UserID is zero
// for company-wide events and the owner user ID for personal events.
//
// AllDay events occupy whole days from DateStart to DateEnd inclusively. Timed
// events last one day and use StartTime/EndTime in HH:MM. Recurring events keep
// their anchor in DateStart (and DateEnd equal to it) and are expanded by the
// service. RemindDaysBefore is the number of days before the occurrence when
// the event enters the reminders panel. HideDetails hides the title and
// description of a personal event from colleagues while keeping its busy time
// visible to everyone.
type CalendarEvent struct {
	ID                int
	CompanyID         int
	UserID            int
	Title             string
	Description       string
	DateStart         string
	DateEnd           string
	AllDay            bool
	StartTime         string
	EndTime           string
	HideDetails       bool
	Kind              string
	Recurrence        string
	RecurrenceMonth   int
	RecurrenceWeekday int
	RecurrenceNth     int
	RemindDaysBefore  int
	CreatedByUserID   int
	CreatedAt         string
	UpdatedAt         string
}

// CompanyWide reports whether the event belongs to the whole company.
func (e CalendarEvent) CompanyWide() bool {
	return e.UserID == 0
}

// Recurs reports whether the event repeats every year.
func (e CalendarEvent) Recurs() bool {
	return e.Recurrence != "" && e.Recurrence != CalendarRecurrenceNone
}

// CalendarEventInput is the editable part of a CalendarEvent.
type CalendarEventInput struct {
	Title             string
	Description       string
	DateStart         string
	DateEnd           string
	AllDay            bool
	StartTime         string
	EndTime           string
	HideDetails       bool
	Kind              string
	Recurrence        string
	RecurrenceMonth   int
	RecurrenceWeekday int
	RecurrenceNth     int
	RemindDaysBefore  int
}

// CalendarDayKindLabel returns the Russian label of a production-calendar day.
func CalendarDayKindLabel(kind string) string {
	switch kind {
	case CalendarDayPublicHoliday:
		return "Государственный праздник"
	case CalendarDayMandatoryOff:
		return "Обязательный выходной"
	case CalendarDayWorkingDay:
		return "Рабочий день (перенос)"
	default:
		return kind
	}
}

// Calendar layer codes control which layers a user sees on the calendar page.
// Personal events are the user's own records; every other layer is shared with
// colleagues or driven by the production calendar.
const (
	CalendarLayerPersonal     = "personal"
	CalendarLayerCompany      = "company"
	CalendarLayerProfessional = "professional"
	CalendarLayerMemorable    = "memorable"
	CalendarLayerBirthdays    = "birthdays"
	CalendarLayerDays         = "days"
	CalendarLayerVacations    = "vacations"
	CalendarLayerDuties       = "duties"
)

// CalendarLayer describes one switchable calendar layer.
type CalendarLayer struct {
	Code        string
	Label       string
	Description string
}

// CalendarLayerList returns all layers in display order.
func CalendarLayerList() []CalendarLayer {
	return []CalendarLayer{
		{
			Code:        CalendarLayerPersonal,
			Label:       "Личные события",
			Description: "Ваши записи и планы",
		},
		{
			Code:        CalendarLayerCompany,
			Label:       "Корпоративные события",
			Description: "Общие события компании",
		},
		{
			Code:        CalendarLayerProfessional,
			Label:       "Профессиональные праздники",
			Description: "Праздники профессий и отраслей",
		},
		{
			Code:        CalendarLayerMemorable,
			Label:       "Памятные даты",
			Description: "Важные даты компании",
		},
		{
			Code:        CalendarLayerBirthdays,
			Label:       "Дни рождения",
			Description: "Дни рождения коллег",
		},
		{
			Code:        CalendarLayerDays,
			Label:       "Праздники и выходные",
			Description: "Производственный календарь и переносы",
		},
		{
			Code:        CalendarLayerVacations,
			Label:       "Отпуска",
			Description: "Плановые и утверждённые отпуска коллег",
		},
		{
			Code:        CalendarLayerDuties,
			Label:       "Дежурства",
			Description: "График дежурств сотрудников",
		},
	}
}

// ValidCalendarLayer reports whether a layer code is known.
func ValidCalendarLayer(code string) bool {
	for _, layer := range CalendarLayerList() {
		if layer.Code == code {
			return true
		}
	}

	return false
}

// ParseHiddenCalendarLayers turns a stored comma-separated list into a set.
// Unknown codes are ignored so old preferences cannot break the page.
func ParseHiddenCalendarLayers(raw string) map[string]bool {
	hidden := make(map[string]bool)

	for _, part := range strings.Split(raw, ",") {
		code := strings.TrimSpace(part)
		if ValidCalendarLayer(code) {
			hidden[code] = true
		}
	}

	return hidden
}

// JoinHiddenCalendarLayers stores hidden layer codes in a stable order.
func JoinHiddenCalendarLayers(hidden []string) string {
	present := make(map[string]bool, len(hidden))
	for _, code := range hidden {
		if ValidCalendarLayer(code) {
			present[code] = true
		}
	}

	var codes []string
	for _, layer := range CalendarLayerList() {
		if present[layer.Code] {
			codes = append(codes, layer.Code)
		}
	}

	return strings.Join(codes, ",")
}

// CalendarEventKindLabel returns the Russian label of an event kind.
func CalendarEventKindLabel(kind string) string {
	switch kind {
	case CalendarEventPersonal:
		return "Личное событие"
	case CalendarEventCompany:
		return "Корпоративное событие"
	case CalendarEventProfessional:
		return "Профессиональный праздник"
	case CalendarEventMemorable:
		return "Памятная дата"
	default:
		return kind
	}
}

// CalendarRecurrenceLabel returns the Russian label of a recurrence rule.
func CalendarRecurrenceLabel(kind string) string {
	switch kind {
	case CalendarRecurrenceYearlyDate:
		return "Ежегодно в эту дату"
	case CalendarRecurrenceNthWeekday:
		return "N-й день недели месяца"
	case CalendarRecurrenceLastWeekday:
		return "Последний день недели месяца"
	default:
		return "Без повтора"
	}
}

// CalendarOption is one option of a calendar select control.
type CalendarOption struct {
	Value string
	Label string
}

// CalendarWeekdayOptions returns weekday options, Monday first.
func CalendarWeekdayOptions() []CalendarOption {
	return []CalendarOption{
		{Value: "1", Label: "Понедельник"},
		{Value: "2", Label: "Вторник"},
		{Value: "3", Label: "Среда"},
		{Value: "4", Label: "Четверг"},
		{Value: "5", Label: "Пятница"},
		{Value: "6", Label: "Суббота"},
		{Value: "0", Label: "Воскресенье"},
	}
}

// CalendarMonthOptions returns all month options.
func CalendarMonthOptions() []CalendarOption {
	names := [...]string{
		"", "Январь", "Февраль", "Март", "Апрель", "Май", "Июнь",
		"Июль", "Август", "Сентябрь", "Октябрь", "Ноябрь", "Декабрь",
	}

	options := make([]CalendarOption, 0, 12)
	for month := 1; month <= 12; month++ {
		options = append(options, CalendarOption{
			Value: fmt.Sprintf("%d", month),
			Label: names[month],
		})
	}

	return options
}

// CalendarWeekdayShort returns the short Russian weekday name for time.Weekday.
func CalendarWeekdayShort(weekday time.Weekday) string {
	return [...]string{"Вс", "Пн", "Вт", "Ср", "Чт", "Пт", "Сб"}[weekday]
}

// ParseCalendarDate parses a YYYY-MM-DD calendar date.
func ParseCalendarDate(raw string) (time.Time, error) {
	return time.Parse(CalendarDateLayout, raw)
}

// CalendarDateKey formats a date for storage and URLs.
func CalendarDateKey(date time.Time) string {
	return date.Format(CalendarDateLayout)
}

// ValidateCalendarDayInput checks a holiday or production-calendar override.
func ValidateCalendarDayInput(input CalendarDayInput) error {
	if _, err := ParseCalendarDate(input.Date); err != nil {
		return fmt.Errorf("invalid date")
	}

	switch input.Kind {
	case CalendarDayPublicHoliday, CalendarDayMandatoryOff, CalendarDayWorkingDay:
	default:
		return fmt.Errorf("invalid day kind")
	}

	if len([]rune(input.Name)) > 120 {
		return fmt.Errorf("name is too long")
	}

	return nil
}

// ValidateCalendarEventInput checks an event. All-day events may span several
// days. Timed events last exactly one day and need a valid start and end time.
func ValidateCalendarEventInput(input CalendarEventInput) error {
	title := strings.TrimSpace(input.Title)

	if title == "" {
		return fmt.Errorf("title is required")
	}

	if len([]rune(title)) > 200 {
		return fmt.Errorf("title is too long")
	}

	if len([]rune(input.Description)) > 2000 {
		return fmt.Errorf("description is too long")
	}

	start, err := ParseCalendarDate(input.DateStart)
	if err != nil {
		return fmt.Errorf("invalid start date")
	}

	end, err := ParseCalendarDate(input.DateEnd)
	if err != nil {
		return fmt.Errorf("invalid end date")
	}

	if end.Before(start) {
		return fmt.Errorf("end date is before start date")
	}

	switch input.Kind {
	case CalendarEventPersonal,
		CalendarEventCompany,
		CalendarEventProfessional,
		CalendarEventMemorable:
	default:
		return fmt.Errorf("invalid event kind")
	}

	if input.RemindDaysBefore < 0 || input.RemindDaysBefore > 30 {
		return fmt.Errorf("invalid reminder")
	}

	switch input.Recurrence {
	case "", CalendarRecurrenceNone:
	case CalendarRecurrenceYearlyDate:
		if input.DateEnd != input.DateStart {
			return fmt.Errorf("recurring event must last one day")
		}
	case CalendarRecurrenceNthWeekday:
		if input.DateEnd != input.DateStart {
			return fmt.Errorf("recurring event must last one day")
		}
		if input.RecurrenceMonth < 1 || input.RecurrenceMonth > 12 ||
			input.RecurrenceWeekday < 0 || input.RecurrenceWeekday > 6 ||
			input.RecurrenceNth < 1 || input.RecurrenceNth > 4 {
			return fmt.Errorf("invalid recurrence")
		}
	case CalendarRecurrenceLastWeekday:
		if input.DateEnd != input.DateStart {
			return fmt.Errorf("recurring event must last one day")
		}
		if input.RecurrenceMonth < 1 || input.RecurrenceMonth > 12 ||
			input.RecurrenceWeekday < 0 || input.RecurrenceWeekday > 6 {
			return fmt.Errorf("invalid recurrence")
		}
	default:
		return fmt.Errorf("invalid recurrence")
	}

	// Callers that predate timed events leave AllDay at its zero value and do
	// not send times; treat that combination as all-day for compatibility.
	allDay := input.AllDay || (strings.TrimSpace(input.StartTime) == "" &&
		strings.TrimSpace(input.EndTime) == "")

	if !allDay {
		if input.DateEnd != input.DateStart {
			return fmt.Errorf("timed event must last one day")
		}

		startMinutes, ok := ParseBookingMinutes(strings.TrimSpace(input.StartTime))
		if !ok || startMinutes >= 24*60 {
			return fmt.Errorf("invalid event start time")
		}

		endMinutes, ok := ParseBookingMinutes(strings.TrimSpace(input.EndTime))
		if !ok {
			return fmt.Errorf("invalid event end time")
		}

		if endMinutes <= startMinutes {
			return fmt.Errorf("event end time is before start time")
		}
	}

	return nil
}
