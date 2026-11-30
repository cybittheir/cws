package service

import (
	"sort"
	"strings"
	"time"

	"corporate-workspace/internal/repository"
)

type UpcomingBirthday struct {
	UserID int
	Name   string
	Month  time.Month
	Day    int
	InDays int
}

// UpcomingBirthdays returns birthdays that fall within horizonDays from now
// (today is day 0), soonest first. A 29 February birthday is celebrated on
// 28 February in years that are not leap years.
func UpcomingBirthdays(records []repository.BirthdayRecord, now time.Time, horizonDays int) []UpcomingBirthday {
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	var result []UpcomingBirthday

	for _, record := range records {
		name := birthdayName(record.LastName, record.FirstName)
		if name == "" {
			continue
		}

		next, ok := birthdayOn(today.Year(), record.Month, record.Day)
		if !ok {
			continue
		}

		if next.Before(today) {
			if next, ok = birthdayOn(today.Year()+1, record.Month, record.Day); !ok {
				continue
			}
		}

		days := int(next.Sub(today).Hours() / 24)
		if days > horizonDays {
			continue
		}

		result = append(result, UpcomingBirthday{
			UserID: record.UserID,
			Name:   name,
			Month:  next.Month(),
			Day:    next.Day(),
			InDays: days,
		})
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].InDays != result[j].InDays {
			return result[i].InDays < result[j].InDays
		}

		return result[i].Name < result[j].Name
	})

	return result
}

func birthdayOn(year, month, day int) (time.Time, bool) {
	if month < 1 || month > 12 || day < 1 || day > 31 {
		return time.Time{}, false
	}

	date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
	if date.Month() == time.Month(month) {
		return date, true
	}

	if month == 2 && day == 29 {
		return time.Date(year, time.February, 28, 0, 0, 0, 0, time.UTC), true
	}

	return time.Time{}, false
}

// birthdayName gives "Петров И.": the last name and the initial of the first name.
func birthdayName(lastName, firstName string) string {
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
