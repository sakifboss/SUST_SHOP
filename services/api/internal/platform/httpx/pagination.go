package httpx

import (
	"net/http"
	"strconv"
)

// Pagination defaults and limits (PLAN §7).
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Page is a parsed page request.
type Page struct {
	Page     int
	PageSize int
}

// Offset returns the SQL OFFSET for the page.
func (p Page) Offset() int { return (p.Page - 1) * p.PageSize }

// Limit returns the SQL LIMIT for the page.
func (p Page) Limit() int { return p.PageSize }

// Meta is the pagination meta object.
type Meta struct {
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

// NewMeta builds the meta object for a page and total row count.
func NewMeta(p Page, total int64) Meta {
	pages := 0
	if total > 0 {
		pages = int((total + int64(p.PageSize) - 1) / int64(p.PageSize))
	}
	return Meta{Page: p.Page, PageSize: p.PageSize, Total: total, TotalPages: pages}
}

// ParsePage reads page and page_size from the query string.
// Missing values use defaults; invalid ones return a 422 with field codes.
func ParsePage(r *http.Request) (Page, error) {
	q := r.URL.Query()
	p := Page{Page: 1, PageSize: DefaultPageSize}
	fields := map[string]string{}

	if v := q.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1_000_000 {
			fields["page"] = "invalid_page"
		} else {
			p.Page = n
		}
	}
	if v := q.Get("page_size"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxPageSize {
			fields["page_size"] = "invalid_page_size"
		} else {
			p.PageSize = n
		}
	}
	if len(fields) > 0 {
		return p, Validation(fields)
	}
	return p, nil
}
