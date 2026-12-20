package service

import (
	"fmt"
	"html"
	"net/url"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
)

// CalendarEventTemplateText returns the %EVENT% value of a calendar event:
// its title and description with the date and time range.
func CalendarEventTemplateText(event domain.CalendarEvent) string {
	title := strings.TrimSpace(event.Title)
	if title == "" {
		title = "Событие"
	}

	dateLabel := templateDateRange(event.DateStart, event.DateEnd)
	timeLabel := "весь день"
	if !calendarEventIsAllDay(event) {
		timeLabel = strings.TrimSpace(event.StartTime) + "-" + strings.TrimSpace(event.EndTime)
	}

	dateTime := timeLabel
	if dateLabel != "" {
		dateTime = dateLabel + ", " + timeLabel
	}

	text := title + " — " + dateTime
	if description := strings.TrimSpace(event.Description); description != "" {
		text += "\n" + description
	}

	return text
}

// CalendarEventTemplateURL returns the %EVENT_URL% value of a calendar event:
// a direct link to the week containing the event and its anchor on the page.
func CalendarEventTemplateURL(baseURL string, event domain.CalendarEvent) string {
	path := "/calendar?view=week"
	if date := strings.TrimSpace(event.DateStart); date != "" {
		path += "&date=" + url.QueryEscape(date)
	}
	if event.ID > 0 {
		path += fmt.Sprintf("#event-%d", event.ID)
	}

	return absoluteTemplateURL(baseURL, path)
}

// CalendarEventTemplateVariables returns the text and HTML variable maps for a
// calendar event notification template.
func CalendarEventTemplateVariables(
	baseURL string,
	event domain.CalendarEvent,
) (map[string]string, map[string]string) {
	return NotificationEventVariables(
		CalendarEventTemplateText(event),
		CalendarEventTemplateURL(baseURL, event),
	)
}

// BookingTemplateText returns the %EVENT% value of a booking: the resource,
// date, time range and route or goal.
func BookingTemplateText(booking domain.CalendarBooking) string {
	resource := strings.TrimSpace(booking.ResourceLabel())
	if resource == "" {
		resource = "Бронирование"
	}

	dateLabel := templateDateLabel(booking.Date)
	timeLabel := strings.TrimSpace(booking.StartTime)
	if end := strings.TrimSpace(booking.EndTime); end != "" {
		if timeLabel != "" {
			timeLabel += "-" + end
		} else {
			timeLabel = end
		}
	}

	dateTime := timeLabel
	if dateLabel != "" {
		if dateTime != "" {
			dateTime = dateLabel + ", " + timeLabel
		} else {
			dateTime = dateLabel
		}
	}

	text := resource
	if dateTime != "" {
		text += " — " + dateTime
	}

	if goal := strings.TrimSpace(booking.Goal); goal != "" {
		goalLabel := "Цель"
		if booking.Resource == domain.BookingResourceCar {
			goalLabel = "Маршрут"
		}
		text += "\n" + goalLabel + ": " + goal
	}

	return text
}

// BookingTemplateURL returns the %EVENT_URL% value of a booking: a direct link
// to the calendar week containing the booking and its anchor on the page.
func BookingTemplateURL(baseURL string, booking domain.CalendarBooking) string {
	path := "/calendar?view=week"
	if date := strings.TrimSpace(booking.Date); date != "" {
		path += "&date=" + url.QueryEscape(date)
	}
	if booking.ID > 0 {
		path += fmt.Sprintf("#booking-%d", booking.ID)
	}

	return absoluteTemplateURL(baseURL, path)
}

// BookingTemplateVariables returns the text and HTML variable maps for a
// booking notification template.
func BookingTemplateVariables(
	baseURL string,
	booking domain.CalendarBooking,
) (map[string]string, map[string]string) {
	return NotificationEventVariables(
		BookingTemplateText(booking),
		BookingTemplateURL(baseURL, booking),
	)
}

// NotificationEventVariables builds the %EVENT% and %EVENT_URL% maps shared by
// booking and calendar event templates. The HTML map turns the URL into a link.
func NotificationEventVariables(
	eventText, eventURL string,
) (map[string]string, map[string]string) {
	textVars := map[string]string{
		"EVENT":     eventText,
		"EVENT_URL": eventURL,
	}

	htmlVars := map[string]string{}
	if strings.TrimSpace(eventURL) != "" {
		escaped := html.EscapeString(eventURL)
		htmlVars["EVENT_URL"] = `<a href="` + escaped + `">` + escaped + `</a>`
	}

	return textVars, htmlVars
}

func templateDateRange(start, end string) string {
	startLabel := templateDateLabel(start)
	endLabel := templateDateLabel(end)

	if startLabel == "" {
		return endLabel
	}
	if endLabel == "" || strings.TrimSpace(start) == strings.TrimSpace(end) {
		return startLabel
	}

	return startLabel + " — " + endLabel
}

func templateDateLabel(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := time.Parse(domain.CalendarDateLayout, raw)
	if err != nil {
		return raw
	}

	return fmt.Sprintf("%d %s %d", parsed.Day(), digestMonthsGenitive[parsed.Month()], parsed.Year())
}

func absoluteTemplateURL(baseURL, path string) string {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return path
	}

	return base + path
}
