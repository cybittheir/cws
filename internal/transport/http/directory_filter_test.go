package http

import (
	"testing"

	"corporate-workspace/internal/domain"
)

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
