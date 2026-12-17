package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
)

func TestPaginateDirectory(t *testing.T) {
	entries := make([]domain.DirectoryEntry, 0, 5)
	for id := 1; id <= 5; id++ {
		entry := domain.DirectoryEntry{}
		entry.Employee.ID = id
		entries = append(entries, entry)
	}

	pageEntries, from, to := paginateDirectory(entries, 2, 2)
	if len(pageEntries) != 2 || from != 3 || to != 4 {
		t.Fatalf("page 2 = %d entries, shown %d-%d; want 2 entries 3-4",
			len(pageEntries), from, to)
	}
	if pageEntries[0].Employee.ID != 3 || pageEntries[1].Employee.ID != 4 {
		t.Fatalf("page 2 ids = %d,%d; want 3,4",
			pageEntries[0].Employee.ID, pageEntries[1].Employee.ID)
	}

	_, from, to = paginateDirectory(entries, 99, 2)
	if from != 5 || to != 5 {
		t.Fatalf("out-of-range page shown %d-%d; want 5-5", from, to)
	}

	_, from, to = paginateDirectory(nil, 1, 2)
	if from != 0 || to != 0 {
		t.Fatalf("empty result shown %d-%d; want 0-0", from, to)
	}
}

func TestDirectoryPageURLKeepsSearchAndDepartment(t *testing.T) {
	url := directoryPageURL("Иван Петров", 2, 4, 3, 20)

	for _, fragment := range []string{"q=%D0%98%D0%B2%D0%B0%D0%BD", "department=2", "tag=4", "page=3", "size=20"} {
		if !strings.Contains(url, fragment) {
			t.Errorf("URL %q does not contain %q", url, fragment)
		}
	}
}

func TestDirectoryPaginationLinks(t *testing.T) {
	links, prev, next := directoryPagination("", 0, 0, 5, 10, 50)

	if prev == "" || next == "" {
		t.Fatalf("expected previous and next links, got %q and %q", prev, next)
	}

	var numbers, gaps int
	for _, link := range links {
		if link.Gap {
			gaps++
			continue
		}
		numbers++
		if link.Current != (link.Number == 5) {
			t.Errorf("page %d current flag = %v", link.Number, link.Current)
		}
	}

	if numbers == 0 || gaps == 0 {
		t.Fatalf("expected page numbers and a gap, got %+v", links)
	}
}

func TestDirectoryPageSizeFromCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/directory", nil)
	req.AddCookie(&http.Cookie{Name: directoryPageSizeCookie, Value: "100"})

	if size, explicit := directoryPageSizeFromRequest(req); size != 100 || explicit {
		t.Fatalf("cookie size = %d explicit = %v, want 100 false", size, explicit)
	}

	req = httptest.NewRequest(http.MethodGet, "/directory?size=20", nil)
	req.AddCookie(&http.Cookie{Name: directoryPageSizeCookie, Value: "100"})

	if size, explicit := directoryPageSizeFromRequest(req); size != 20 || !explicit {
		t.Fatalf("query size = %d explicit = %v, want 20 true", size, explicit)
	}

	req = httptest.NewRequest(http.MethodGet, "/directory?size=999", nil)
	req.AddCookie(&http.Cookie{Name: directoryPageSizeCookie, Value: "bad"})

	if size, explicit := directoryPageSizeFromRequest(req); size != defaultDirectoryPageSize || explicit {
		t.Fatalf("fallback size = %d explicit = %v, want %d false",
			size, explicit, defaultDirectoryPageSize)
	}
}
