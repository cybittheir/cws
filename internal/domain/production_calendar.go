package domain

import (
	"sort"
	"time"
)

// productionCalendarTransfers contains the official Russian transfer schedule:
// mandatory_off marks a workday turned into a day off, working_day marks a
// weekend turned into a working day. Years without a published schedule only
// get the fixed public holidays from RussianProductionCalendar.
var productionCalendarTransfers = map[int][]CalendarDayInput{
	2023: {
		{Date: "2023-02-24", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2023-05-08", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2023-11-06", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
	},
	2024: {
		{Date: "2024-04-27", Kind: CalendarDayWorkingDay, Name: "Рабочая суббота (перенос)"},
		{Date: "2024-04-29", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2024-04-30", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2024-05-10", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2024-11-02", Kind: CalendarDayWorkingDay, Name: "Рабочая суббота (перенос)"},
		{Date: "2024-12-28", Kind: CalendarDayWorkingDay, Name: "Рабочая суббота (перенос)"},
		{Date: "2024-12-30", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2024-12-31", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
	},
	2025: {
		{Date: "2025-05-02", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2025-05-08", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2025-06-13", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2025-11-01", Kind: CalendarDayWorkingDay, Name: "Рабочая суббота (перенос)"},
		{Date: "2025-11-03", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2025-12-31", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
	},
	2026: {
		{Date: "2026-01-09", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2026-03-09", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2026-05-11", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
		{Date: "2026-12-31", Kind: CalendarDayMandatoryOff, Name: "Перенос выходного дня"},
	},
}

// ProductionCalendarHasTransfers reports whether a transfer schedule for the
// year is built into the application.
func ProductionCalendarHasTransfers(year int) bool {
	_, ok := productionCalendarTransfers[year]
	return ok
}

// RussianProductionCalendar returns the state production calendar for a year:
// fixed non-working holidays plus transferred days off and working weekends
// (transfers). The result is sorted by date.
func RussianProductionCalendar(year int) []CalendarDayInput {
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

	result := make([]CalendarDayInput, 0, len(holidays)+len(productionCalendarTransfers[year]))

	for _, holiday := range holidays {
		date := time.Date(year, holiday.month, holiday.day, 0, 0, 0, 0, time.UTC)
		result = append(result, CalendarDayInput{
			Date: CalendarDateKey(date),
			Kind: CalendarDayPublicHoliday,
			Name: holiday.name,
		})
	}

	for _, transfer := range productionCalendarTransfers[year] {
		result = append(result, transfer)
	}

	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Date != result[j].Date {
			return result[i].Date < result[j].Date
		}
		return result[i].Kind < result[j].Kind
	})

	return result
}
