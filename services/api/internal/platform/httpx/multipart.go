package httpx

import (
	"errors"
	"mime"
	"mime/multipart"
	"net/http"
	"strings"
)

// MaxMultipartBytes is the multipart body limit (PLAN §8).
const MaxMultipartBytes = 6 << 20

// ParseMultipart limits the body to MaxMultipartBytes and parses the form fully
// into memory. It maps failures to 413 / 415 / 400.
func ParseMultipart(w http.ResponseWriter, r *http.Request) error {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return UnsupportedMedia("Content-Type must be multipart/form-data.")
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxMultipartBytes)
	if err := r.ParseMultipartForm(MaxMultipartBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) || strings.Contains(err.Error(), "request body too large") {
			return TooLarge("Upload is too large (max 5 MB per image).")
		}
		return BadRequest("Malformed multipart form.")
	}
	return nil
}

// FormFiles returns the uploaded files for a field (empty if none).
func FormFiles(r *http.Request, field string) []*multipart.FileHeader {
	if r.MultipartForm == nil {
		return nil
	}
	return r.MultipartForm.File[field]
}

// FormValue returns a trimmed text field from a parsed multipart form.
func FormValue(r *http.Request, field string) string {
	if r.MultipartForm == nil {
		return ""
	}
	if v := r.MultipartForm.Value[field]; len(v) > 0 {
		return strings.TrimSpace(v[0])
	}
	return ""
}
