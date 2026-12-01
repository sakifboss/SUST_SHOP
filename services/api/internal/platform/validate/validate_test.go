package validate

import (
	"strings"
	"testing"
)

func TestNormalizeBDPhone(t *testing.T) {
	ok := map[string]string{
		"01712345678":      "01712345678",
		"+8801712345678":   "01712345678",
		"8801712345678":    "01712345678",
		"017-1234-5678":    "01712345678",
		" 017 1234 5678 ":  "01712345678",
		"+880 1912-345678": "01912345678",
	}
	for in, want := range ok {
		got, valid := NormalizeBDPhone(in)
		if !valid || got != want {
			t.Errorf("NormalizeBDPhone(%q) = %q, %v; want %q", in, got, valid, want)
		}
	}
	for _, bad := range []string{"", "0171234567", "017123456789", "01212345678", "02712345678", "+91712345678", "abc", "০১৭১২৩৪৫৬৭৮"} {
		if _, valid := NormalizeBDPhone(bad); valid {
			t.Errorf("NormalizeBDPhone(%q) should fail", bad)
		}
	}
	if w, _ := WhatsAppNumber("01712345678"); w != "8801712345678" {
		t.Errorf("WhatsAppNumber = %s", w)
	}
	if m := MaskPhone("01712345678"); m != "017****5678" {
		t.Errorf("MaskPhone = %s", m)
	}
}

func TestDistricts(t *testing.T) {
	if len(Districts) != 64 {
		t.Fatalf("want 64 districts, got %d", len(Districts))
	}
	seen := map[string]bool{}
	for _, d := range Districts {
		if seen[d] {
			t.Fatalf("duplicate %s", d)
		}
		seen[d] = true
	}
	if !IsDistrict("Dhaka") || IsDistrict("dhaka") || IsDistrict("Gotham") {
		t.Fatal("IsDistrict")
	}
}

func TestSlugify(t *testing.T) {
	cases := map[string]string{
		"Miniket Rice 5kg":         "miniket-rice-5kg",
		"  Fruits & Vegetables  ":  "fruits-vegetables",
		"Cox's Bazar Special!!":    "coxs-bazar-special",
		"Beauty -- Cosmetics":      "beauty-cosmetics",
		"চাল":                      "",
		"Basmati চাল 1kg":          "basmati-1kg",
		strings.Repeat("ab ", 100): Slugify(strings.Repeat("ab ", 100)),
	}
	for in, want := range cases {
		got := Slugify(in)
		if got != want {
			t.Errorf("Slugify(%q) = %q, want %q", in, got, want)
		}
		if got != "" && !IsSlug(got) {
			t.Errorf("Slugify(%q) = %q is not a valid slug", in, got)
		}
	}
	r := RandomSlug("p")
	if !IsSlug(r) || !strings.HasPrefix(r, "p-") || len(r) != 8 {
		t.Errorf("RandomSlug = %q", r)
	}
}

type sample struct {
	Name     string   `json:"name" validate:"required,min=2,max=5"`
	Phone    string   `json:"customer_phone" validate:"bdphone"`
	District string   `json:"district" validate:"district"`
	Method   string   `json:"payment_method" validate:"oneof=BKASH NAGAD"`
	Items    []int    `json:"items" validate:"min=1,dive,min=1"`
	Note     *string  `json:"note" validate:"omitempty,max=3"`
	Slug     string   `json:"slug" validate:"omitempty,slug"`
	Tags     []string `json:"-"`
}

func TestStruct(t *testing.T) {
	long := "toolong"
	got := Struct(sample{Name: "x", Phone: "123", District: "X", Method: "COD", Items: []int{0}, Note: &long, Slug: "Bad Slug"})
	want := map[string]string{
		"name": "too_short", "customer_phone": "invalid_bd_phone", "district": "invalid_district",
		"payment_method": "invalid_choice", "items[0]": "too_small", "note": "too_long", "slug": "invalid_slug",
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("field %s: got %q, want %q (all: %v)", k, got[k], v, got)
		}
	}
	if errs := Struct(sample{Name: "abc", Phone: "+8801712345678", District: "Dhaka", Method: "BKASH", Items: []int{1}}); errs != nil {
		t.Fatalf("valid struct: %v", errs)
	}
	if errs := Struct(sample{Phone: "01712345678", District: "Dhaka", Method: "NAGAD", Items: nil}); errs["name"] != "required" || errs["items"] != "too_few" {
		t.Fatalf("got %v", errs)
	}
}
