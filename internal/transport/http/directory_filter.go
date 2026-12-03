package http

import (
	"strings"

	"corporate-workspace/internal/domain"
)

// departmentSubtree returns the ids of the selected department and all of its
// descendants. A nil map means "no filter" (unknown or empty selection).
func departmentSubtree(
	departments []domain.Department,
	selectedID int,
) (map[int]bool, int) {
	if selectedID <= 0 {
		return nil, 0
	}

	var selected *domain.Department

	for i := range departments {
		if departments[i].ID == selectedID {
			selected = &departments[i]
			break
		}
	}

	if selected == nil {
		return nil, 0
	}

	prefix := selected.Path + " → "
	allowed := make(map[int]bool)

	for _, department := range departments {
		if department.ID == selected.ID || strings.HasPrefix(department.Path, prefix) {
			allowed[department.ID] = true
		}
	}

	return allowed, selected.ID
}

func filterEntriesByDepartment(
	entries []domain.DirectoryEntry,
	departments []domain.Department,
	selectedID int,
) ([]domain.DirectoryEntry, int) {
	allowed, id := departmentSubtree(departments, selectedID)
	if allowed == nil {
		return entries, 0
	}

	filtered := make([]domain.DirectoryEntry, 0, len(entries))

	for _, entry := range entries {
		if allowed[entry.Employee.PrimaryDepartmentID] {
			filtered = append(filtered, entry)
		}
	}

	return filtered, id
}

// departmentFilterHeads is the special department filter value that lists
// department heads, each under the department they head.
const departmentFilterHeads = -1

func headGroups(
	entries []domain.DirectoryEntry,
	departments []domain.Department,
) ([]DirectoryGroup, []domain.DirectoryEntry) {
	byEmployee := make(map[int]domain.DirectoryEntry, len(entries))
	for _, entry := range entries {
		byEmployee[entry.Employee.ID] = entry
	}

	var (
		groups []DirectoryGroup
		heads  []domain.DirectoryEntry
	)
	seen := make(map[int]bool)

	for _, department := range departments {
		entry, ok := byEmployee[department.HeadEmployeeID]
		if !ok {
			continue
		}

		department := department
		groups = append(groups, DirectoryGroup{
			Department: &department,
			Entries:    []domain.DirectoryEntry{entry},
		})

		if !seen[entry.Employee.ID] {
			seen[entry.Employee.ID] = true
			heads = append(heads, entry)
		}
	}

	return groups, heads
}
