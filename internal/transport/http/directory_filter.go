package http

import (
	"sort"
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

// sortDirectoryEntries orders employees by position rank (lower is more
// senior), then by full name.
func sortDirectoryEntries(entries []domain.DirectoryEntry) {
	rankOf := func(entry domain.DirectoryEntry) int {
		if !domain.ValidPositionRank(entry.Employee.PositionRank) {
			return domain.PositionRankDefault
		}

		return entry.Employee.PositionRank
	}
	nameOf := func(entry domain.DirectoryEntry) string {
		return strings.ToLower(strings.Join([]string{
			entry.User.LastName,
			entry.User.FirstName,
			entry.User.MiddleName,
		}, " "))
	}

	sort.SliceStable(entries, func(i, j int) bool {
		ri, rj := rankOf(entries[i]), rankOf(entries[j])
		if ri != rj {
			return ri < rj
		}

		ni, nj := nameOf(entries[i]), nameOf(entries[j])
		if ni != nj {
			return ni < nj
		}

		return entries[i].Employee.ID < entries[j].Employee.ID
	})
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
