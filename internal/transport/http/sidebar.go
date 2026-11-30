package http

import (
	"context"
	"fmt"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/service"
)

const birthdayHorizonDays = 0

var monthsGenitive = [...]string{
	"", "января", "февраля", "марта", "апреля", "мая", "июня",
	"июля", "августа", "сентября", "октября", "ноября", "декабря",
}

// SidebarWidget is a small block under the navigation. A widget without
// items must not be added: the sidebar shows exactly what sidebarWidgets returns.
type SidebarWidget struct {
	Title string
	Items []string
}

// sidebarWidgets collects the widgets that have something to show.
// Add a new widget as one more block that appends only when it has data.
func (h *Handler) sidebarWidgets(ctx context.Context, session domain.SessionContext) []SidebarWidget {
	var widgets []SidebarWidget

	if widget, ok := h.birthdayWidget(ctx, session); ok {
		widgets = append(widgets, widget)
	}

	return widgets
}

func (h *Handler) birthdayWidget(ctx context.Context, session domain.SessionContext) (SidebarWidget, bool) {
	records, err := h.store.Birthdays(ctx, session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load birthdays: %v", err)

		return SidebarWidget{}, false
	}

	location := time.UTC

	if session.Company != nil {
		if loaded, err := time.LoadLocation(session.Company.TimeZone); err == nil {
			location = loaded
		}
	}

	upcoming := service.UpcomingBirthdays(records, time.Now().In(location), birthdayHorizonDays)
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
