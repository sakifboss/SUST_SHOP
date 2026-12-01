package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func decodeErr(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body struct {
		Error map[string]any `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	if body.Error == nil {
		t.Fatalf("missing error object: %s", rec.Body.String())
	}
	return body.Error
}

func TestWriteErrorShape(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/x", nil)
	req = req.WithContext(WithRequestID(req.Context(), "req-123456"))
	rec := httptest.NewRecorder()

	WriteError(rec, req, Validation(map[string]string{"customer_phone": "invalid_bd_phone"}))

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content-type = %q", ct)
	}
	e := decodeErr(t, rec)
	if e["code"] != "VALIDATION_FAILED" || e["message"] != "Some fields are invalid." || e["request_id"] != "req-123456" {
		t.Fatalf("error = %v", e)
	}
	if f := e["fields"].(map[string]any); f["customer_phone"] != "invalid_bd_phone" {
		t.Fatalf("fields = %v", f)
	}
}

func TestWriteErrorHidesInternalCause(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	rec := httptest.NewRecorder()
	WriteError(rec, req, errors.New("pq: password authentication failed for user secret"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "pq:") {
		t.Fatalf("internal error leaked: %s", rec.Body.String())
	}
	if decodeErr(t, rec)["code"] != CodeInternal {
		t.Fatal("expected INTERNAL_ERROR")
	}
}

func TestWriteErrorExtraAndDetails(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	rec := httptest.NewRecorder()
	err := Conflict("ORDER_ALREADY_PLACED", "Already placed.").WithExtra("order_number", "ORD-1").WithExtra("code", "HACK").
		WithDetails([]map[string]int{{"product_id": 1}})
	WriteError(rec, req, err)
	e := decodeErr(t, rec)
	if e["order_number"] != "ORD-1" || e["code"] != "ORDER_ALREADY_PLACED" || e["details"] == nil {
		t.Fatalf("error = %v", e)
	}
}

func TestDataAndPaged(t *testing.T) {
	rec := httptest.NewRecorder()
	OK(rec, map[string]int{"a": 1})
	if strings.TrimSpace(rec.Body.String()) != `{"data":{"a":1}}` {
		t.Fatalf("body = %s", rec.Body.String())
	}
	rec = httptest.NewRecorder()
	var none []int
	Paged(rec, none, NewMeta(Page{Page: 2, PageSize: 20}, 41))
	if strings.TrimSpace(rec.Body.String()) != `{"data":[],"meta":{"page":2,"page_size":20,"total":41,"total_pages":3}}` {
		t.Fatalf("body = %s", rec.Body.String())
	}
}

type sample struct {
	Name string `json:"name"`
	Qty  int    `json:"qty"`
}

func decodeBody(body, contentType string) error {
	req := httptest.NewRequest(http.MethodPost, "/x", strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	var dst sample
	return DecodeJSON(httptest.NewRecorder(), req, &dst)
}

func TestDecodeJSON(t *testing.T) {
	cases := []struct {
		name   string
		body   string
		ct     string
		status int
	}{
		{"ok", `{"name":"a","qty":2}`, "application/json", 0},
		{"ok charset", `{"name":"a"}`, "application/json; charset=utf-8", 0},
		{"unknown field", `{"name":"a","price":1}`, "application/json", 400},
		{"malformed", `{"name":`, "application/json", 400},
		{"syntax", `{"name" "a"}`, "application/json", 400},
		{"wrong type", `{"qty":"two"}`, "application/json", 400},
		{"empty", ``, "application/json", 400},
		{"two objects", `{"name":"a"}{"name":"b"}`, "application/json", 400},
		{"wrong content type", `{"name":"a"}`, "text/plain", 415},
		{"too large", `{"name":"` + strings.Repeat("x", MaxJSONBodyBytes) + `"}`, "application/json", 413},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := decodeBody(tc.body, tc.ct)
			if tc.status == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || AsError(err).Status != tc.status {
				t.Fatalf("err = %v, want status %d", err, tc.status)
			}
		})
	}
}

func TestDecodeUnknownFieldCode(t *testing.T) {
	e := AsError(decodeBody(`{"price":1}`, "application/json"))
	if e.Fields["price"] != "unknown_field" {
		t.Fatalf("fields = %v", e.Fields)
	}
}

func TestParsePage(t *testing.T) {
	cases := []struct {
		query    string
		page, sz int
		ok       bool
	}{
		{"", 1, 20, true},
		{"page=3&page_size=50", 3, 50, true},
		{"page=0", 0, 0, false},
		{"page=abc", 0, 0, false},
		{"page_size=101", 0, 0, false},
		{"page_size=0", 0, 0, false},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, "/x?"+tc.query, nil)
		p, err := ParsePage(req)
		if tc.ok {
			if err != nil || p.Page != tc.page || p.PageSize != tc.sz {
				t.Errorf("%q: got %+v, %v", tc.query, p, err)
			}
			continue
		}
		if err == nil || AsError(err).Status != 422 {
			t.Errorf("%q: expected 422, got %v", tc.query, err)
		}
	}
	if (Page{Page: 3, PageSize: 20}).Offset() != 40 {
		t.Error("offset")
	}
}

func TestMaskPath(t *testing.T) {
	tok := strings.Repeat("aB3_-", 9)[:43]
	if got := MaskPath("/api/v1/orders/track/" + tok); got != "/api/v1/orders/track/***" {
		t.Fatalf("got %s", got)
	}
	if got := MaskPath("/api/v1/orders/" + tok + "/payment"); got != "/api/v1/orders/***/payment" {
		t.Fatalf("got %s", got)
	}
	if got := MaskPath("/api/v1/products/miniket-rice-5kg"); got != "/api/v1/products/miniket-rice-5kg" {
		t.Fatalf("got %s", got)
	}
}
