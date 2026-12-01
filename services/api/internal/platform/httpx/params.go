package httpx

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
)

// PathID parses a positive int64 path parameter; invalid values are a 404
// (an id that cannot exist is simply not found).
func PathID(r *http.Request, name string) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, name), 10, 64)
	if err != nil || id <= 0 {
		return 0, NotFound()
	}
	return id, nil
}

// QueryBool parses an optional boolean query value ("true"/"1"/"false"/"0").
// Returns nil when absent; invalid values add a field error.
func QueryBool(r *http.Request, name string, fields map[string]string) *bool {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		fields[name] = "invalid_boolean"
		return nil
	}
	return &b
}

// QueryInt64 parses an optional positive int64 query value.
func QueryInt64(r *http.Request, name string, fields map[string]string) *int64 {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return nil
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		fields[name] = "invalid_id"
		return nil
	}
	return &n
}
