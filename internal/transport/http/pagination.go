package http

import (
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const defaultPageSize = 50

// pageSizes lists the page size choices shared by paginated lists.
var pageSizes = []int{20, 50, 100}

// PaginationLink is one entry in a pager. Gap marks an ellipsis between two
// distant page numbers.
type PaginationLink struct {
	Number  int
	URL     string
	Current bool
	Gap     bool
}

func normalizePageSize(raw string) (int, bool) {
	size, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, false
	}

	for _, allowed := range pageSizes {
		if size == allowed {
			return size, true
		}
	}

	return 0, false
}

// pageSizeFromRequest prefers an explicit "size" query parameter, then the
// saved cookie, and finally the default page size.
func pageSizeFromRequest(
	r *http.Request,
	cookieName string,
) (size int, explicit bool) {
	if value, ok := normalizePageSize(r.URL.Query().Get("size")); ok {
		return value, true
	}

	if cookie, err := r.Cookie(cookieName); err == nil {
		if value, ok := normalizePageSize(cookie.Value); ok {
			return value, false
		}
	}

	return defaultPageSize, false
}

func setPageSizeCookie(
	w http.ResponseWriter,
	cookieName string,
	size int,
	secure bool,
) {
	http.SetCookie(w, &http.Cookie{
		Name:     cookieName,
		Value:    strconv.Itoa(size),
		Path:     "/",
		MaxAge:   365 * 24 * 60 * 60,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	})
}

func clampPage(page, totalPages int) int {
	if page < 1 {
		return 1
	}

	if totalPages > 0 && page > totalPages {
		return totalPages
	}

	return page
}

// paginateEntries slides a page window over an already searched and filtered
// list. Search and filtering always happen before pagination.
func paginateEntries[T any](
	entries []T,
	page, size int,
) (pageEntries []T, from, to int) {
	total := len(entries)
	if total == 0 {
		return nil, 0, 0
	}

	page = clampPage(page, pageCount(total, size))

	start := (page - 1) * size
	if start > total {
		start = total
	}

	end := start + size
	if end > total {
		end = total
	}

	return entries[start:end], start + 1, end
}

func pageCount(total, size int) int {
	if total <= 0 || size <= 0 {
		return 1
	}

	return (total + size - 1) / size
}

func paginationNumbers(current, total int) []int {
	if total <= 0 {
		return nil
	}

	seen := make(map[int]bool, 7)

	for _, number := range []int{1, total} {
		if number >= 1 && number <= total {
			seen[number] = true
		}
	}

	for number := current - 2; number <= current+2; number++ {
		if number >= 1 && number <= total {
			seen[number] = true
		}
	}

	numbers := make([]int, 0, len(seen))
	for number := range seen {
		numbers = append(numbers, number)
	}
	sort.Ints(numbers)

	return numbers
}

// buildPagination returns the visible page numbers together with the previous
// and next page links. pageURL builds the URL of one page.
func buildPagination(
	pageURL func(number int) string,
	page, totalPages int,
) (links []PaginationLink, prevURL, nextURL string) {
	page = clampPage(page, totalPages)

	if page > 1 {
		prevURL = pageURL(page - 1)
	}
	if page < totalPages {
		nextURL = pageURL(page + 1)
	}

	for _, number := range paginationNumbers(page, totalPages) {
		links = append(links, PaginationLink{
			Number:  number,
			URL:     pageURL(number),
			Current: number == page,
		})
	}

	if len(links) == 0 {
		return nil, prevURL, nextURL
	}

	// Insert ellipses where the visible page numbers are not contiguous.
	withGaps := make([]PaginationLink, 0, len(links)+2)
	previous := 0

	for _, link := range links {
		if previous != 0 && link.Number-previous > 1 {
			withGaps = append(withGaps, PaginationLink{Gap: true})
		}

		withGaps = append(withGaps, link)
		previous = link.Number
	}

	return withGaps, prevURL, nextURL
}
