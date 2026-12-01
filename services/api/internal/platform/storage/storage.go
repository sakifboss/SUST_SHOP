// Package storage stores uploaded files. Keys are relative slash paths such as
// "products/2026/12/<uuid>.webp". Public files are served at /uploads/<key>;
// private files (payment screenshots) are only readable through admin endpoints.
package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// Visibility selects the public or private root.
type Visibility int

const (
	Public Visibility = iota
	Private
)

// ErrNotFound is returned when a key does not exist.
var ErrNotFound = errors.New("storage: not found")

// ErrInvalidKey is returned for keys that are not safe relative paths.
var ErrInvalidKey = errors.New("storage: invalid key")

// Storage is implemented by the local driver (an S3 driver is out of MVP scope).
type Storage interface {
	Put(ctx context.Context, vis Visibility, key string, r io.Reader) error
	Delete(ctx context.Context, vis Visibility, key string) error
	Open(ctx context.Context, vis Visibility, key string) (io.ReadSeekCloser, error)
	// PublicURL returns the URL path for a public key ("" for an empty key).
	PublicURL(key string) string
}

var keyRe = regexp.MustCompile(`^[a-z0-9]+(?:/[a-z0-9-]+)*/[a-z0-9-]+\.(?:jpg|png|webp)$`)

// ValidKey reports whether key is a safe relative path created by this package.
func ValidKey(key string) bool {
	return len(key) <= 200 && keyRe.MatchString(key) && path.Clean(key) == key && !strings.Contains(key, "..")
}

// Local stores files on disk under <root>/public and <root>/private.
type Local struct {
	root      string
	urlPrefix string
}

// NewLocal creates the two roots if needed.
func NewLocal(root string) (*Local, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	for _, d := range []string{"public", "private"} {
		if err := os.MkdirAll(filepath.Join(abs, d), 0o750); err != nil {
			return nil, fmt.Errorf("storage: create %s root: %w", d, err)
		}
	}
	return &Local{root: abs, urlPrefix: "/uploads/"}, nil
}

// PublicDir is the directory served at /uploads.
func (l *Local) PublicDir() string { return filepath.Join(l.root, "public") }

func (l *Local) path(vis Visibility, key string) (string, error) {
	if !ValidKey(key) {
		return "", ErrInvalidKey
	}
	dir := "public"
	if vis == Private {
		dir = "private"
	}
	return filepath.Join(l.root, dir, filepath.FromSlash(key)), nil
}

// Put writes r to key atomically (temp file + rename). Existing keys are not overwritten.
func (l *Local) Put(ctx context.Context, vis Visibility, key string, r io.Reader) error {
	p, err := l.path(vis, key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return fmt.Errorf("storage: mkdir: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".upload-*")
	if err != nil {
		return fmt.Errorf("storage: temp file: %w", err)
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	if _, err := io.Copy(tmp, readerWithContext(ctx, r)); err != nil {
		tmp.Close()
		return fmt.Errorf("storage: write: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("storage: close: %w", err)
	}
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("storage: key already exists: %s", key)
	}
	if err := os.Chmod(tmp.Name(), 0o640); err != nil {
		return fmt.Errorf("storage: chmod: %w", err)
	}
	if err := os.Rename(tmp.Name(), p); err != nil {
		return fmt.Errorf("storage: rename: %w", err)
	}
	return nil
}

// Delete removes key; a missing key is not an error.
func (l *Local) Delete(_ context.Context, vis Visibility, key string) error {
	p, err := l.path(vis, key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("storage: delete: %w", err)
	}
	return nil
}

// Open opens key for reading.
func (l *Local) Open(_ context.Context, vis Visibility, key string) (io.ReadSeekCloser, error) {
	p, err := l.path(vis, key)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("storage: open: %w", err)
	}
	return f, nil
}

// PublicURL returns "/uploads/<key>".
func (l *Local) PublicURL(key string) string {
	if key == "" {
		return ""
	}
	return l.urlPrefix + key
}

type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func readerWithContext(ctx context.Context, r io.Reader) io.Reader { return ctxReader{ctx: ctx, r: r} }
