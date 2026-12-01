package storage

import (
	"errors"
	"mime/multipart"
	"net/http"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/httpx"
)

// Image error codes.
const (
	CodeInvalidImage = "INVALID_IMAGE"
	CodeImageMissing = "IMAGE_REQUIRED"
)

// ImageHTTPError maps an image validation error to an API error.
func ImageHTTPError(err error) error {
	switch {
	case errors.Is(err, ErrImageTooLarge):
		return httpx.TooLarge("Image is larger than 5 MB.")
	case errors.Is(err, ErrImageType):
		return httpx.UnsupportedMedia("Image must be JPEG, PNG or WebP.")
	case errors.Is(err, ErrImageCorrupt), errors.Is(err, ErrImageEmpty):
		return httpx.Unprocessable(CodeInvalidImage, "Image could not be read.")
	case errors.Is(err, ErrImageDimensions):
		return httpx.Unprocessable(CodeInvalidImage, "Image is larger than 6000x6000 pixels.")
	}
	return httpx.Internal(err)
}

// ValidateUpload opens and validates one uploaded file header.
func ValidateUpload(fh *multipart.FileHeader) (*ValidatedImage, error) {
	if fh.Size > MaxImageBytes {
		return nil, ImageHTTPError(ErrImageTooLarge)
	}
	f, err := fh.Open()
	if err != nil {
		return nil, httpx.Internal(err)
	}
	defer f.Close()
	img, err := ValidateImage(f)
	if err != nil {
		return nil, ImageHTTPError(err)
	}
	return img, nil
}

// SingleImage reads exactly one image from the "image" multipart field.
func SingleImage(w http.ResponseWriter, r *http.Request) (*ValidatedImage, error) {
	if err := httpx.ParseMultipart(w, r); err != nil {
		return nil, err
	}
	files := httpx.FormFiles(r, "image")
	if len(files) != 1 {
		return nil, httpx.Validation(map[string]string{"image": "required"})
	}
	return ValidateUpload(files[0])
}
