package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
)

// TokenBytes is the entropy of session and tracking tokens.
const TokenBytes = 32

// NewToken returns 32 random bytes encoded as base64url without padding (43 chars).
func NewToken() (string, error) {
	b := make([]byte, TokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("security: random token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken returns SHA-256(token). Only this hash is stored in the database.
func HashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// CSRFToken derives the CSRF token for a session: base64url(HMAC-SHA256(secret, sessionToken)).
func CSRFToken(secret []byte, sessionToken string) string {
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(sessionToken))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// ValidCSRFToken compares a submitted CSRF token in constant time.
func ValidCSRFToken(secret []byte, sessionToken, submitted string) bool {
	if submitted == "" || sessionToken == "" {
		return false
	}
	want := CSRFToken(secret, sessionToken)
	return subtle.ConstantTimeCompare([]byte(want), []byte(submitted)) == 1
}

// ValidTokenFormat reports whether s looks like a token from NewToken (cheap pre-check before DB lookups).
func ValidTokenFormat(s string) bool {
	if len(s) != 43 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}
