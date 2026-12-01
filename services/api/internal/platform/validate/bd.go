package validate

import (
	"crypto/rand"
	"regexp"
	"strings"
	"unicode"
)

var bdMobileRe = regexp.MustCompile(`^01[3-9][0-9]{8}$`)

// NormalizeBDPhone strips spaces and dashes, accepts +8801…, 8801… and 01…,
// and returns the local form 01XXXXXXXXX (PLAN §8).
func NormalizeBDPhone(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '\t' || r == '(' || r == ')' {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	switch {
	case strings.HasPrefix(s, "+880"):
		s = s[3:]
	case strings.HasPrefix(s, "880"):
		s = s[2:]
	}
	if !bdMobileRe.MatchString(s) {
		return "", false
	}
	return s, true
}

// WhatsAppNumber converts any accepted BD phone form to the wa.me form 8801XXXXXXXXX.
func WhatsAppNumber(s string) (string, bool) {
	local, ok := NormalizeBDPhone(s)
	if !ok {
		return "", false
	}
	return "88" + local, true
}

// MaskPhone hides the middle digits: 01712345678 → 017****5678.
func MaskPhone(local string) string {
	if len(local) != 11 {
		return "***"
	}
	return local[:3] + "****" + local[7:]
}

// Districts are the 64 districts of Bangladesh (same list as apps/web/lib/districts.ts).
var Districts = []string{
	"Bagerhat", "Bandarban", "Barguna", "Barishal", "Bhola", "Bogura", "Brahmanbaria", "Chandpur",
	"Chapai Nawabganj", "Chattogram", "Chuadanga", "Cox's Bazar", "Cumilla", "Dhaka", "Dinajpur", "Faridpur",
	"Feni", "Gaibandha", "Gazipur", "Gopalganj", "Habiganj", "Jamalpur", "Jashore", "Jhalokathi",
	"Jhenaidah", "Joypurhat", "Khagrachhari", "Khulna", "Kishoreganj", "Kurigram", "Kushtia", "Lakshmipur",
	"Lalmonirhat", "Madaripur", "Magura", "Manikganj", "Meherpur", "Moulvibazar", "Munshiganj", "Mymensingh",
	"Naogaon", "Narail", "Narayanganj", "Narsingdi", "Natore", "Netrokona", "Nilphamari", "Noakhali",
	"Pabna", "Panchagarh", "Patuakhali", "Pirojpur", "Rajbari", "Rajshahi", "Rangamati", "Rangpur",
	"Satkhira", "Shariatpur", "Sherpur", "Sirajganj", "Sunamganj", "Sylhet", "Tangail", "Thakurgaon",
}

var districtSet = func() map[string]bool {
	m := make(map[string]bool, len(Districts))
	for _, d := range Districts {
		m[d] = true
	}
	return m
}()

// InsideDhakaDistrict is the district charged the inside-Dhaka delivery rate.
const InsideDhakaDistrict = "Dhaka"

// IsDistrict reports whether d is one of the 64 districts (exact match).
func IsDistrict(d string) bool { return districtSet[d] }

var slugRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// MaxSlugLength keeps URLs readable.
const MaxSlugLength = 120

// IsSlug reports whether s matches ^[a-z0-9]+(-[a-z0-9]+)*$ and the length limit.
func IsSlug(s string) bool { return len(s) <= MaxSlugLength && slugRe.MatchString(s) }

// Slugify builds a slug from an English name: "Miniket Rice 5kg!" → "miniket-rice-5kg".
// Non-Latin characters are dropped; the result may be "" (caller then uses RandomSlug).
func Slugify(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case r == '\'' || r == '’':
			// "Cox's" → "coxs"
		case unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r):
			if b.Len() > 0 && !dash {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > MaxSlugLength-8 { // leave room for a "-N" suffix
		s = strings.Trim(s[:MaxSlugLength-8], "-")
	}
	return s
}

const slugAlphabet = "abcdefghijklmnopqrstuvwxyz0123456789"

// RandomSlug returns prefix + "-" + 6 random [a-z0-9] chars, e.g. "p-k3x9q2".
func RandomSlug(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = slugAlphabet[int(b[i])%len(slugAlphabet)]
	}
	return prefix + "-" + string(b)
}
