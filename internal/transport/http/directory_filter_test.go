package http

import (
	"testing"

	"corporate-workspace/internal/domain"
)

func rankedDirectoryEntry(id, rank int, last, first string) domain.DirectoryEntry {
	entry := directoryEntry(id, 0)
	entry.Employee.PositionRank = rank
	entry.User.LastName = last
	entry.User.FirstName = first

	return entry
}

func TestSortDirectoryEntriesByPositionRankAndName(t *testing.T) {
	entries := []domain.DirectoryEntry{
		rankedDirectoryEntry(1, 100, "Яковлев", "Иван"),
		rankedDirectoryEntry(2, 10, "Борисов", "Пётр"),
		rankedDirectoryEntry(3, 10, "Александров", "Анна"),
		rankedDirectoryEntry(4, 1, "Директоров", "Олег"),
		rankedDirectoryEntry(5, 0, "Безранговый", "Илья"),
	}

	sortDirectoryEntries(entries)

	want := []int{4, 3, 2, 5, 1}
	for i, id := range want {
		if entries[i].Employee.ID != id {
			t.Fatalf("order[%d] = %d (%s), want %d; all: %+v",
				i, entries[i].Employee.ID, entries[i].User.LastName, id, entries)
		}
	}
}

func TestGroupDirectoryKeepsHeadFirstAfterRankSort(t *testing.T) {
	entries := []domain.DirectoryEntry{
		rankedDirectoryEntry(1, 10, "Александров", "Анна"),
		rankedDirectoryEntry(2, 200, "Руководитель", "Пётр"),
		rankedDirectoryEntry(3, 10, "Борисов", "Иван"),
	}
	for i := range entries {
		entries[i].Employee.PrimaryDepartmentID = 1
	}
	departments := []domain.Department{
		{ID: 1, Name: "ИТ", Path: "ИТ", HeadEmployeeID: 2},
	}

	groups := groupDirectoryEntries(entries, departments)
	if len(groups) != 1 || len(groups[0].Entries) != 3 {
		t.Fatalf("groups = %+v", groups)
	}
	got := groups[0].Entries
	if got[0].Employee.ID != 2 {
		t.Errorf("department head must stay first, got employee %d", got[0].Employee.ID)
	}
	// The remaining entries keep rank/name order: Александров (10) before Борисов (10).
	if got[1].Employee.ID != 1 || got[2].Employee.ID != 3 {
		t.Errorf("rest order = [%d, %d], want [1, 3]", got[1].Employee.ID, got[2].Employee.ID)
	}
}

func directoryEntry(id, departmentID int) domain.DirectoryEntry {
	var entry domain.DirectoryEntry
	entry.Employee.ID = id
	entry.Employee.PrimaryDepartmentID = departmentID

	return entry
}

func TestFilterEntriesByDepartment(t *testing.T) {
	departments := []domain.Department{
		{ID: 1, Path: "Дирекция"},
		{ID: 2, Path: "Дирекция → ИТ"},
		{ID: 3, Path: "Дирекция → ИТ → Разработка"},
		{ID: 4, Path: "Дирекция 2"},
	}

	entries := []domain.DirectoryEntry{
		directoryEntry(1, 1),
		directoryEntry(2, 2),
		directoryEntry(3, 3),
		directoryEntry(4, 4),
		directoryEntry(5, 0),
	}

	filtered, id := filterEntriesByDepartment(entries, departments, 2)
	if id != 2 || len(filtered) != 2 ||
		filtered[0].Employee.ID != 2 || filtered[1].Employee.ID != 3 {
		t.Fatalf("subtree filter: id=%d entries=%+v", id, filtered)
	}

	filtered, id = filterEntriesByDepartment(entries, departments, 999)
	if id != 0 || len(filtered) != len(entries) {
		t.Fatalf("unknown department must disable the filter: id=%d len=%d", id, len(filtered))
	}

	filtered, id = filterEntriesByDepartment(entries, departments, 0)
	if id != 0 || len(filtered) != len(entries) {
		t.Fatalf("empty filter must keep all entries: id=%d len=%d", id, len(filtered))
	}
}
