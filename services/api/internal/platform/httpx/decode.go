package httpx

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strings"
)

// MaxJSONBodyBytes is the JSON body limit (PLAN §8).
const MaxJSONBodyBytes = 1 << 20

// DecodeJSON reads a single JSON object into dst. It enforces the 1 MB limit,
// requires a JSON content type, and rejects unknown fields and trailing data.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if ct := r.Header.Get("Content-Type"); ct != "" {
		mt, _, err := mime.ParseMediaType(ct)
		if err != nil || mt != "application/json" {
			return UnsupportedMedia("Content-Type must be application/json.")
		}
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return TooLarge("Request body is too large.")
		}
		return BadRequest("Request body must contain a single JSON object.")
	}
	return nil
}

func decodeError(err error) error {
	var (
		syntaxErr *json.SyntaxError
		typeErr   *json.UnmarshalTypeError
		maxErr    *http.MaxBytesError
	)
	switch {
	case errors.As(err, &maxErr):
		return TooLarge("Request body is too large.")
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return BadRequest("Request body contains malformed JSON.")
	case errors.As(err, &typeErr):
		if typeErr.Field != "" {
			return &Error{Status: http.StatusBadRequest, Code: CodeBadRequest, Message: "Request body has a field with the wrong type.",
				Fields: map[string]string{typeErr.Field: "invalid_type"}}
		}
		return BadRequest("Request body has the wrong type.")
	case errors.Is(err, io.EOF):
		return BadRequest("Request body must not be empty.")
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return &Error{Status: http.StatusBadRequest, Code: CodeBadRequest, Message: fmt.Sprintf("Unknown field %q.", field),
			Fields: map[string]string{field: "unknown_field"}}
	default:
		return BadRequest("Request body could not be read.")
	}
}

// longTokenSegment matches path segments that look like secrets (tracking tokens, 32+ chars).
var longTokenSegment = regexp.MustCompile(`/[A-Za-z0-9_-]{32,}`)

// MaskPath hides secret-looking path segments such as tracking tokens before logging.
func MaskPath(p string) string {
	return longTokenSegment.ReplaceAllString(p, "/***")
}
