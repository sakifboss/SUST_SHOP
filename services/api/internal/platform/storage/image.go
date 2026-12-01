package storage

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // register decoders for DecodeConfig
	_ "image/png"
	"io"
	"net/http"
	"path"
	"time"

	"github.com/google/uuid"
	_ "golang.org/x/image/webp"
)

// Image limits (PLAN §5).
const (
	MaxImageBytes     = 5 << 20
	MaxImageDimension = 6000
)

// Image validation errors. Handlers map ErrImageTooLarge → 413 and the others → 415/422.
var (
	ErrImageTooLarge   = errors.New("image is larger than 5 MB")
	ErrImageType       = errors.New("image must be JPEG, PNG or WebP")
	ErrImageCorrupt    = errors.New("image could not be decoded")
	ErrImageDimensions = errors.New("image is larger than 6000x6000 pixels")
	ErrImageEmpty      = errors.New("image is empty")
)

// ValidatedImage is an upload that passed all checks.
type ValidatedImage struct {
	Data   []byte
	Ext    string // "jpg", "png", "webp"
	Mime   string
	Width  int
	Height int
}

var sniffToExt = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp"}
var formatToMime = map[string]string{"jpeg": "image/jpeg", "png": "image/png", "webp": "image/webp"}

// ValidateImage reads at most 5 MB (+1 byte to detect oversize), sniffs the real
// content type from the bytes (the client filename and Content-Type are ignored),
// and decodes the header to check format agreement and dimensions.
func ValidateImage(r io.Reader) (*ValidatedImage, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read image: %w", err)
	}
	if len(data) == 0 {
		return nil, ErrImageEmpty
	}
	if len(data) > MaxImageBytes {
		return nil, ErrImageTooLarge
	}
	sniffed := http.DetectContentType(data)
	ext, ok := sniffToExt[sniffed]
	if !ok {
		return nil, ErrImageType
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, ErrImageCorrupt
	}
	if formatToMime[format] != sniffed {
		return nil, ErrImageType
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, ErrImageCorrupt
	}
	if cfg.Width > MaxImageDimension || cfg.Height > MaxImageDimension {
		return nil, ErrImageDimensions
	}
	return &ValidatedImage{Data: data, Ext: ext, Mime: sniffed, Width: cfg.Width, Height: cfg.Height}, nil
}

// NewKey builds a fresh random key: <prefix>/<yyyy>/<mm>/<uuid>.<ext>.
func NewKey(prefix, ext string, now time.Time) string {
	now = now.UTC()
	return fmt.Sprintf("%s/%04d/%02d/%s.%s", prefix, now.Year(), int(now.Month()), uuid.New().String(), ext)
}

// MimeForKey returns the content type for a stored key's extension.
func MimeForKey(key string) string {
	switch path.Ext(key) {
	case ".jpg":
		return "image/jpeg"
	case ".png":
		return "image/png"
	case ".webp":
		return "image/webp"
	}
	return "application/octet-stream"
}
