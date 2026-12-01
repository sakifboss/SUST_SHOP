package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/sakifboss/SUST_SHOP/services/api/internal/platform/storage"
)

func TestPlaceholderImagesAreValidUploads(t *testing.T) {
	for _, label := range []string{"RICE", "POWERBANK", "3 PIECE"} {
		data, err := placeholderPNG(label)
		if err != nil {
			t.Fatal(err)
		}
		img, err := storage.ValidateImage(bytes.NewReader(data))
		if err != nil || img.Width != 600 || img.Ext != "png" {
			t.Fatalf("%s: %+v %v", label, img, err)
		}
	}
}

func TestSeedRefusesProduction(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none")
	t.Setenv("CSRF_SECRET", strings.Repeat("x", 40))
	t.Setenv("PUBLIC_SITE_URL", "https://shop.example.com")
	err := runSeed(context.Background())
	if err == nil || !strings.Contains(err.Error(), "production") {
		t.Fatalf("err = %v", err)
	}
}

func TestSeedDataIsConsistent(t *testing.T) {
	names := map[string]bool{}
	for _, c := range seedCategories {
		names[c.Name] = true
		for _, ch := range c.Children {
			names[ch] = true
		}
	}
	if len(seedCategories) != 9 {
		t.Fatalf("want the 9 brief categories, got %d", len(seedCategories))
	}
	var sale, low, out, bangla int
	for _, p := range seedProducts {
		if !names[p.Category] {
			t.Fatalf("%s: unknown category %s", p.Name, p.Category)
		}
		if p.Sale > 0 {
			if p.Sale >= p.Regular {
				t.Fatalf("%s: sale must be below regular", p.Name)
			}
			sale++
		}
		switch {
		case p.Stock == 0:
			out++
		case p.Stock <= 5:
			low++
		}
		for _, r := range p.Name {
			if r >= 0x0980 && r <= 0x09FF {
				bangla++
				break
			}
		}
	}
	if len(seedProducts) < 30 || sale == 0 || low == 0 || out == 0 || bangla == 0 {
		t.Fatalf("products=%d sale=%d low=%d out=%d bangla=%d", len(seedProducts), sale, low, out, bangla)
	}
}
