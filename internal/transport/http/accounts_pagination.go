package http

import (
	"net/http"
	"net/url"
	"strconv"
)

const accountsPageSizeCookie = "accounts_page_size"

var accountsPageSizes = pageSizes

func accountsPageSizeFromRequest(r *http.Request) (int, bool) {
	return pageSizeFromRequest(r, accountsPageSizeCookie)
}

func (h *Handler) setAccountsPageSizeCookie(w http.ResponseWriter, size int) {
	setPageSizeCookie(w, accountsPageSizeCookie, size, h.cfg.Security.CookieSecure)
}

func accountsPageURL(query string, department, page, size int) string {
	values := url.Values{}

	if query != "" {
		values.Set("q", query)
	}
	if department != 0 {
		values.Set("department", strconv.Itoa(department))
	}
	if page > 1 {
		values.Set("page", strconv.Itoa(page))
	}
	values.Set("size", strconv.Itoa(size))

	return "/accounts?" + values.Encode()
}

func accountsPagination(
	query string,
	department, page, totalPages, size int,
) (links []PaginationLink, prevURL, nextURL string) {
	return buildPagination(func(number int) string {
		return accountsPageURL(query, department, number, size)
	}, page, totalPages)
}
