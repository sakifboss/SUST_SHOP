package security

import (
	"bytes"
	"testing"
)

func TestNewTokenAndHash(t *testing.T) {
	a, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := NewToken()
	if a == b || len(a) != 43 || !ValidTokenFormat(a) {
		t.Fatalf("bad tokens %q %q", a, b)
	}
	if !bytes.Equal(HashToken(a), HashToken(a)) || bytes.Equal(HashToken(a), HashToken(b)) || len(HashToken(a)) != 32 {
		t.Fatal("hash must be deterministic SHA-256")
	}
	for _, bad := range []string{"", "short", a + "x", a[:42] + "+"} {
		if ValidTokenFormat(bad) {
			t.Errorf("ValidTokenFormat(%q) = true", bad)
		}
	}
}

func TestCSRFToken(t *testing.T) {
	secret := []byte("0123456789abcdef0123456789abcdef")
	tok := CSRFToken(secret, "session-a")
	if !ValidCSRFToken(secret, "session-a", tok) {
		t.Fatal("valid token rejected")
	}
	if ValidCSRFToken(secret, "session-b", tok) || ValidCSRFToken([]byte("other-secret-other-secret-123456"), "session-a", tok) {
		t.Fatal("token must be bound to session and secret")
	}
	if ValidCSRFToken(secret, "session-a", "") || ValidCSRFToken(secret, "", tok) {
		t.Fatal("empty values must fail")
	}
}
