package http

import (
	"strings"

	"corporate-workspace/internal/domain"
)

// filterEntriesByDepartment keeps employees whose primary department is the
// selected one or any of its descendants. An unknown id disables the filter.
func filterEntriesByDepartment(
	entries []domain.DirectoryEntry,
	departments []domain.Department,
	selectedID int,
) ([]domain.DirectoryEntry, int) {
	if selectedID <= 0 {
		return entries, 0
	}

	var selected *domain.Department

	for i := range departments {
		if departments[i].ID == selectedID {
			selected = &departments[i]
			break
		}
	}

	if selected == nil {
		return entries, 0
	}

	prefix := selected.Path + " → "
	allowed := make(map[int]bool)

	for _, department := range departments {
		if department.ID == selected.ID || strings.HasPrefix(department.Path, prefix) {
			allowed[department.ID] = true
		}
	}

	filtered := make([]domain.DirectoryEntry, 0, len(entries))

	for _, entry := range entries {
		if allowed[entry.Employee.PrimaryDepartmentID] {
			filtered = append(filtered, entry)
		}
	}

	return filtered, selected.ID
}
