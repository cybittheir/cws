package http

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

var monthsGenitive = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

// SidebarWidget is a small block under the navigation. A widget without
// items must not be added: the sidebar shows exactly what sidebarWidgets returns.
type SidebarWidget struct {
	Title string
	Items []string
	Links []SidebarWidgetLink
}

// SidebarWidgetLink is a clickable item of the Links widget.
type SidebarWidgetLink struct {
	Title string
	URL   string
}

// sidebarWidgets collects the widgets that have something to show.
// Add a new widget as one more block that appends only when it has data.
func (h *Handler) sidebarWidgets(ctx context.Context, session domain.SessionContext) []SidebarWidget {
	var widgets []SidebarWidget

	if widget, ok := h.birthdayWidget(ctx, session); ok {
		widgets = append(widgets, widget)
	}

	if widget, ok := h.vacationWidget(ctx, session); ok {
		widgets = append(widgets, widget)
	}

	if widget, ok := h.linksWidget(ctx, session); ok {
		widgets = append(widgets, widget)
	}

	return widgets
}

// widgetNotificationSettings reads the organization notification rules used
// by the birthday and vacation widgets. Widgets still work when delivery
// (SMTP/Mattermost) is off: the rules only define the displayed time window.
func (h *Handler) widgetNotificationSettings(
	ctx context.Context,
	companyID int,
) domain.CompanySettings {
	settings, err := h.store.CompanySettings(ctx, companyID)
	if err != nil {
		h.logger.Printf("load widget notification settings: %v", err)

		return domain.DefaultCompanySettings(companyID)
	}

	return settings
}

func (h *Handler) sidebarLocation(session domain.SessionContext) *time.Location {
	if session.Company != nil && session.Company.TimeZone != "" {
		if location, err := time.LoadLocation(session.Company.TimeZone); err == nil {
			return location
		}
	}

	return time.UTC
}

func (h *Handler) birthdayWidget(ctx context.Context, session domain.SessionContext) (SidebarWidget, bool) {
	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)
	if hiddenLayers[domain.CalendarLayerBirthdays] {
		return SidebarWidget{}, false
	}

	settings, found, err := h.store.CalendarSettings(ctx, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load calendar settings: %v", err)

		return SidebarWidget{}, false
	}
	if !found {
		settings = domain.DefaultCalendarSettings(session.ActiveCompanyID)
		settings.WeekStart = h.cfg.Calendar.WeekStartValue()
	}
	if !settings.ShowBirthdays {
		return SidebarWidget{}, false
	}

	records, err := h.store.Birthdays(ctx, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load birthdays: %v", err)

		return SidebarWidget{}, false
	}

	location := h.sidebarLocation(session)
	rules := h.widgetNotificationSettings(ctx, session.ActiveCompanyID)
	upcoming := service.UpcomingBirthdays(
		records,
		h.loginTime().In(location),
		rules.BirthdayWidgetHorizonDays(),
	)
	if len(upcoming) == 0 {
		return SidebarWidget{}, false
	}

	items := make([]string, 0, len(upcoming))

	for _, birthday := range upcoming {
		items = append(items, birthdayLabel(birthday))
	}

	return SidebarWidget{Title: "Дни рождения", Items: items}, true
}

func birthdayLabel(birthday service.UpcomingBirthday) string {
	return fmt.Sprintf("%d %s — %s", birthday.Day, monthsGenitive[birthday.Month], birthday.Name)
}

func (h *Handler) vacationWidget(ctx context.Context, session domain.SessionContext) (SidebarWidget, bool) {
	hiddenLayers := domain.ParseHiddenCalendarLayers(session.User.CalendarHiddenLayers)
	personalVisible := !hiddenLayers[domain.CalendarLayerPersonal]
	vacationsVisible := !hiddenLayers[domain.CalendarLayerVacations]
	if !personalVisible && !vacationsVisible {
		return SidebarWidget{}, false
	}

	periods, err := h.store.VacationPeriods(ctx, session.ActiveCompanyID, 0, 0)
	if err != nil {
		h.logger.Printf("load sidebar vacations: %v", err)

		return SidebarWidget{}, false
	}

	now := h.loginTime().In(h.sidebarLocation(session))
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	horizonDays := h.widgetNotificationSettings(ctx, session.ActiveCompanyID).VacationWidgetHorizonDays()
	horizon := today.AddDate(0, 0, horizonDays)

	var upcoming []domain.VacationPeriod

	for _, period := range periods {
		if !period.Published() {
			continue
		}

		// Own vacations belong to both the personal and the vacation layer;
		// colleagues' vacations are shown only when the vacation layer is on.
		own := period.UserID != 0 && period.UserID == session.User.ID
		if !vacationsVisible && !own {
			continue
		}

		start, err := domain.ParseCalendarDate(period.ScheduledStart())
		if err != nil {
			continue
		}
		end, err := domain.ParseCalendarDate(period.ScheduledEnd())
		if err != nil || end.Before(start) {
			continue
		}
		if end.Before(today) || start.After(horizon) {
			continue
		}

		upcoming = append(upcoming, period)
	}

	if len(upcoming) == 0 {
		return SidebarWidget{}, false
	}

	sort.SliceStable(upcoming, func(i, j int) bool {
		left, _ := domain.ParseCalendarDate(upcoming[i].ScheduledStart())
		right, _ := domain.ParseCalendarDate(upcoming[j].ScheduledStart())
		if !left.Equal(right) {
			return left.Before(right)
		}

		leftName := sidebarPersonName(upcoming[i].LastName, upcoming[i].FirstName)
		rightName := sidebarPersonName(upcoming[j].LastName, upcoming[j].FirstName)
		if leftName != rightName {
			return leftName < rightName
		}

		return upcoming[i].ID < upcoming[j].ID
	})

	items := make([]string, 0, len(upcoming))
	for _, period := range upcoming {
		items = append(items, vacationWidgetLabel(period, session.User.ID))
	}

	return SidebarWidget{Title: "Отпуска", Items: items}, true
}

func vacationWidgetLabel(period domain.VacationPeriod, userID int) string {
	start, err := domain.ParseCalendarDate(period.ScheduledStart())
	if err != nil {
		return period.ScheduledStart()
	}

	rangeLabel := fmt.Sprintf("%d %s", start.Day(), monthsGenitive[start.Month()])
	if end, err := domain.ParseCalendarDate(period.ScheduledEnd()); err == nil && !end.Equal(start) {
		rangeLabel += fmt.Sprintf(" — %d %s", end.Day(), monthsGenitive[end.Month()])
	}

	if period.UserID != 0 && period.UserID == userID {
		return rangeLabel + " — Мой отпуск"
	}

	name := sidebarPersonName(period.LastName, period.FirstName)
	if name == "" {
		name = strings.TrimSpace(period.FullName())
	}
	if name == "" {
		name = "Сотрудник"
	}

	return rangeLabel + " — " + name
}

// linksWidget shows the internal websites configured by the organization.
func (h *Handler) linksWidget(ctx context.Context, session domain.SessionContext) (SidebarWidget, bool) {
	links, err := h.store.CompanyLinks(ctx, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load sidebar links: %v", err)

		return SidebarWidget{}, false
	}
	if len(links) == 0 {
		return SidebarWidget{}, false
	}

	items := make([]SidebarWidgetLink, 0, len(links))
	for _, link := range links {
		items = append(items, SidebarWidgetLink{Title: link.Title, URL: link.URL})
	}

	return SidebarWidget{Title: "Ссылки", Links: items}, true
}

func sidebarPersonName(lastName, firstName string) string {
	lastName = strings.TrimSpace(lastName)
	initial := []rune(strings.TrimSpace(firstName))

	switch {
	case lastName != "" && len(initial) > 0:
		return lastName + " " + string(initial[0]) + "."
	case lastName != "":
		return lastName
	case len(initial) > 0:
		return string(initial)
	default:
		return ""
	}
}
