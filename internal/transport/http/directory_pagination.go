package http

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"corporate-workspace/internal/domain"
)

const (
	directoryPageSizeCookie  = "directory_page_size"
	defaultDirectoryPageSize = defaultPageSize
)

var directoryPageSizes = pageSizes

func directoryPageSizeFromRequest(r *http.Request) (int, bool) {
	return pageSizeFromRequest(r, directoryPageSizeCookie)
}

func (h *Handler) setDirectoryPageSizeCookie(w http.ResponseWriter, size int) {
	setPageSizeCookie(w, directoryPageSizeCookie, size, h.cfg.Security.CookieSecure)
}

func paginateDirectory(
	entries []domain.DirectoryEntry,
	page, size int,
) (pageEntries []domain.DirectoryEntry, from, to int) {
	return paginateEntries(entries, page, size)
}

func directoryPageURL(query string, department, tag, page, size int) string {
	values := url.Values{}

	if query != "" {
		values.Set("q", query)
	}
	if department != 0 {
		values.Set("department", strconv.Itoa(department))
	}
	if tag != 0 {
		values.Set("tag", strconv.Itoa(tag))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	values.Set("size", strconv.Itoa(size))

	return "/directory?" + values.Encode()
}

func directoryPagination(
	query string,
	department, tag, page, totalPages, size int,
) (links []PaginationLink, prevURL, nextURL string) {
	return buildPagination(func(number int) string {
		return directoryPageURL(query, department, tag, number, size)
	}, page, totalPages)
}

func directoryEmployeeIDs(entries []domain.DirectoryEntry) string {
	ids := make([]string, 0, len(entries))

	for _, entry := range entries {
		ids = append(ids, strconv.Itoa(entry.Employee.ID))
	}

	return strings.Join(ids, ",")
}

func directorySelectionKey(companyID, department, tag int, query string) string {
	return fmt.Sprintf("directory:%d:%d:%d:%s", companyID, department, tag, query)
}
