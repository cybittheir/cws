package http

import (
	"errors"
	"strings"
	"time"
)

const (
	uiDateLayout       = "02.01.2006" // ДД.ММ.ГГГГ: единый формат дат в интерфейсе
	dbDateLayout       = "2006-01-02"
	minBirthYear       = 1900
	msgInvalidBirthday = "Введите дату рождения в формате ДД.ММ.ГГГГ, например 05.12.1990"
)

var errInvalidBirthday = errors.New("invalid birthday")

// parseBirthday converts "05.12.1990" to "1990-12-05" for storage.
// An empty value is allowed and means "no date".
func parseBirthday(raw string, now time.Time) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}

	date, err := time.Parse(uiDateLayout, raw)
	if err != nil || date.Year() < minBirthYear || date.After(now) {
		return "", errInvalidBirthday
	}

	return date.Format(dbDateLayout), nil
}

// formatUIDate converts a stored "1990-12-05" to "05.12.1990".
// Unknown or empty values give an empty string.
func formatUIDate(stored string) string {
	date, err := time.Parse(dbDateLayout, stored)
	if err != nil {
		return ""
	}

	return date.Format(uiDateLayout)
}
