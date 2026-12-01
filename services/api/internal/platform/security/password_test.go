package security

import (
	"errors"
	"strings"
	"testing"
)

func TestHashAndVerify(t *testing.T) {
	h, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC prefix: %s", h)
	}
	ok, err := VerifyPassword("correct horse battery staple", h)
	if err != nil || !ok {
		t.Fatalf("verify correct password: ok=%v err=%v", ok, err)
	}
}

func TestWrongPassword(t *testing.T) {
	h, _ := HashPassword("correct horse battery staple")
	ok, err := VerifyPassword("Correct horse battery staple", h)
	if err != nil || ok {
		t.Fatalf("wrong password accepted: ok=%v err=%v", ok, err)
	}
}

func TestSaltIsRandom(t *testing.T) {
	a, _ := HashPassword("same password 123")
	b, _ := HashPassword("same password 123")
	if a == b {
		t.Fatal("two hashes of the same password must differ (random salt)")
	}
}

func TestParsePHC(t *testing.T) {
	h, _ := HashPassword("another password 1")
	p, salt, key, err := ParsePHC(h)
	if err != nil {
		t.Fatal(err)
	}
	if p.Memory != 19456 || p.Iterations != 2 || p.Parallelism != 1 || len(salt) != 16 || len(key) != 32 {
		t.Fatalf("parsed params %+v salt=%d key=%d", p, len(salt), len(key))
	}

	bad := []string{
		"",
		"plaintext",
		"$argon2i$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1,x=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=abc,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=99999999,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$!!!$aGFzaGhhc2hoYXNoaGFzaA",
		"$argon2id$v=19$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$short",
	}
	for _, s := range bad {
		if _, _, _, err := ParsePHC(s); !errors.Is(err, ErrInvalidHash) {
			t.Errorf("ParsePHC(%q) err = %v, want ErrInvalidHash", s, err)
		}
	}
	if _, _, _, err := ParsePHC("$argon2id$v=16$m=19456,t=2,p=1$c2FsdHNhbHRzYWx0$aGFzaGhhc2hoYXNoaGFzaA"); !errors.Is(err, ErrIncompatibleVersion) {
		t.Errorf("old version err = %v", err)
	}
}

func TestVerifyRejectsInvalidHash(t *testing.T) {
	if ok, err := VerifyPassword("x", "not-a-hash"); ok || err == nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestVerifyHonoursStoredParams(t *testing.T) {
	weak := Argon2Params{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	h, err := HashPasswordWithParams("legacy password 1", weak)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := VerifyPassword("legacy password 1", h); !ok {
		t.Fatal("hash with other params must still verify")
	}
	if !NeedsRehash(h) {
		t.Fatal("weak params should need rehash")
	}
	strong, _ := HashPassword("legacy password 1")
	if NeedsRehash(strong) {
		t.Fatal("default params should not need rehash")
	}
}

func TestDummyVerifyDoesNotPanic(t *testing.T) {
	DummyVerify("anything")
}
