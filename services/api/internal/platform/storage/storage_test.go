package storage

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"strings"
	"testing"
	"time"
)

func pngBytes(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 4, 3)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// 1x1 lossless WebP.
const webp1x1 = "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="

func TestValidateImageAccepts(t *testing.T) {
	webp, _ := base64.StdEncoding.DecodeString(webp1x1)
	cases := map[string]struct {
		data []byte
		ext  string
	}{
		"png":  {pngBytes(t, 10, 20), "png"},
		"jpeg": {jpegBytes(t), "jpg"},
		"webp": {webp, "webp"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			img, err := ValidateImage(bytes.NewReader(tc.data))
			if err != nil {
				t.Fatalf("ValidateImage: %v", err)
			}
			if img.Ext != tc.ext || img.Width == 0 {
				t.Fatalf("got %+v", img)
			}
		})
	}
}

func TestValidateImageRejectsTextDisguisedAsPNG(t *testing.T) {
	// The client may call this "photo.png" with Content-Type image/png: we only look at the bytes.
	_, err := ValidateImage(strings.NewReader("this is just text pretending to be photo.png"))
	if !errors.Is(err, ErrImageType) {
		t.Fatalf("err = %v, want ErrImageType", err)
	}
}

func TestValidateImageRejectsPNGHeaderWithGarbage(t *testing.T) {
	data := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 64)...)
	if _, err := ValidateImage(bytes.NewReader(data)); !errors.Is(err, ErrImageCorrupt) {
		t.Fatalf("err = %v, want ErrImageCorrupt", err)
	}
}

func TestValidateImageRejectsTooLarge(t *testing.T) {
	data := append(pngBytes(t, 2, 2), bytes.Repeat([]byte{0}, MaxImageBytes)...)
	if _, err := ValidateImage(bytes.NewReader(data)); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("err = %v, want ErrImageTooLarge", err)
	}
}

func TestValidateImageRejectsHugeDimensions(t *testing.T) {
	if _, err := ValidateImage(bytes.NewReader(pngBytes(t, 6001, 1))); !errors.Is(err, ErrImageDimensions) {
		t.Fatalf("err = %v, want ErrImageDimensions", err)
	}
}

func TestValidateImageRejectsEmptyAndOtherTypes(t *testing.T) {
	if _, err := ValidateImage(bytes.NewReader(nil)); !errors.Is(err, ErrImageEmpty) {
		t.Fatalf("empty: %v", err)
	}
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	if _, err := ValidateImage(bytes.NewReader(gif)); !errors.Is(err, ErrImageType) {
		t.Fatalf("gif: %v", err)
	}
}

func TestKeys(t *testing.T) {
	k := NewKey("products", "webp", time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if !strings.HasPrefix(k, "products/2026/12/") || !strings.HasSuffix(k, ".webp") || !ValidKey(k) {
		t.Fatalf("bad key %q", k)
	}
	for _, bad := range []string{"", "../etc/passwd.png", "products/../../x.png", "/abs/x.png", "products/x.exe", "products\\x.png", "Products/X.PNG"} {
		if ValidKey(bad) {
			t.Errorf("ValidKey(%q) = true", bad)
		}
	}
}

func TestLocalPutOpenDelete(t *testing.T) {
	ctx := context.Background()
	s, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	key := NewKey("payments", "png", time.Now())
	if err := s.Put(ctx, Private, key, bytes.NewReader([]byte("abc"))); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(ctx, Public, key); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private file must not be visible in public root: %v", err)
	}
	f, err := s.Open(ctx, Private, key)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	f.Close()
	if string(b) != "abc" {
		t.Fatalf("content = %q", b)
	}
	if err := s.Put(ctx, Private, key, bytes.NewReader([]byte("x"))); err == nil {
		t.Fatal("overwriting an existing key must fail")
	}
	if err := s.Delete(ctx, Private, key); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, Private, key); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
	if _, err := s.Open(ctx, Private, "../x.png"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("traversal: %v", err)
	}
	if got := s.PublicURL("products/2026/12/a.webp"); got != "/uploads/products/2026/12/a.webp" {
		t.Fatalf("PublicURL = %q", got)
	}
}
