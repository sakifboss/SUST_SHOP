package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// JSON writes v as JSON with the given status.
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	if err := enc.Encode(v); err != nil {
		slog.Error("encode response", "error", err.Error())
	}
}

type dataEnvelope struct {
	Data any `json:"data"`
}

type pagedEnvelope struct {
	Data any  `json:"data"`
	Meta Meta `json:"meta"`
}

// Data writes {"data": data}.
func Data(w http.ResponseWriter, status int, data any) {
	JSON(w, status, dataEnvelope{Data: data})
}

// OK writes {"data": data} with 200.
func OK(w http.ResponseWriter, data any) { Data(w, http.StatusOK, data) }

// Created writes {"data": data} with 201.
func Created(w http.ResponseWriter, data any) { Data(w, http.StatusCreated, data) }

// NoContent writes 204.
func NoContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

// Paged writes {"data": [...], "meta": {...}}. A nil slice is written as [].
func Paged[T any](w http.ResponseWriter, items []T, meta Meta) {
	if items == nil {
		items = []T{}
	}
	JSON(w, http.StatusOK, pagedEnvelope{Data: items, Meta: meta})
}

// WriteError writes err in the API error shape. Unknown errors become a generic
// 500; the real cause is logged with the request id, never sent to the client.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	e := AsError(err)
	reqID := RequestID(r.Context())
	if e.Status >= 500 {
		slog.ErrorContext(r.Context(), "request failed",
			"request_id", reqID, "method", r.Method, "path", MaskPath(r.URL.Path),
			"code", e.Code, "error", errString(e))
	}
	body := make(map[string]any, 6+len(e.Extra))
	for k, v := range e.Extra {
		body[k] = v
	}
	// Standard keys always win over Extra.
	body["code"] = e.Code
	body["message"] = e.Message
	if len(e.Fields) > 0 {
		body["fields"] = e.Fields
	}
	if e.Details != nil {
		body["details"] = e.Details
	}
	if reqID != "" {
		body["request_id"] = reqID
	}
	if e.Status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	JSON(w, e.Status, map[string]any{"error": body})
}

func errString(e *Error) string {
	if e.Err != nil {
		return e.Err.Error()
	}
	return e.Message
}
