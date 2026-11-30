package service

import (
	"testing"
	"time"

	"corporate-workspace/internal/repository"
)

func TestUpcomingBirthdays(t *testing.T) {
	records := []repository.BirthdayRecord{
		{UserID: 1, LastName: "Сидоров", FirstName: "Пётр", Month: 12, Day: 1},
		{UserID: 2, LastName: "Петров", FirstName: "Иван", Month: 11, Day: 30},
		{UserID: 3, LastName: "Иванов", FirstName: "Олег", Month: 12, Day: 7},
		{UserID: 4, LastName: "Кузнецов", FirstName: "Антон", Month: 12, Day: 8},
		{UserID: 5, LastName: "Волкова", FirstName: "Мария", Month: 1, Day: 2},
		{UserID: 6, LastName: "Ошибкин", FirstName: "Эрик", Month: 13, Day: 1},
		{UserID: 7, LastName: "", FirstName: "", Month: 12, Day: 2},
		{UserID: 8, LastName: "Яблоков", FirstName: "Аркадий", Month: 11, Day: 29},
	}

	now := time.Date(2026, 11, 30, 15, 30, 0, 0, time.UTC)

	got := UpcomingBirthdays(records, now, 7)

	wantIDs := []int{2, 1, 3}
	if len(got) != len(wantIDs) {
		t.Fatalf("got %+v, want users %v", got, wantIDs)
	}

	for i, id := range wantIDs {
		if got[i].UserID != id {
			t.Errorf("position %d: user %d, want %d (%+v)", i, got[i].UserID, id, got)
		}
	}

	if got[0].InDays != 0 || got[0].Name != "Петров И." || got[1].InDays != 1 || got[2].InDays != 7 {
		t.Errorf("days or names: %+v", got)
	}
}

func TestUpcomingBirthdaysAcrossNewYearAndLeapDay(t *testing.T) {
	records := []repository.BirthdayRecord{
		{UserID: 1, LastName: "Волкова", FirstName: "Мария", Month: 1, Day: 2},
		{UserID: 2, LastName: "Високосный", FirstName: "Иван", Month: 2, Day: 29},
	}

	newYear := UpcomingBirthdays(records[:1], time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC), 7)
	if len(newYear) != 1 || newYear[0].InDays != 5 || newYear[0].Month != time.January {
		t.Errorf("year wrap: %+v", newYear)
	}

	leap := UpcomingBirthdays(records[1:], time.Date(2027, 2, 26, 10, 0, 0, 0, time.UTC), 7)
	if len(leap) != 1 || leap[0].Day != 28 || leap[0].InDays != 2 {
		t.Errorf("29 February in a common year must move to 28 February: %+v", leap)
	}
}
