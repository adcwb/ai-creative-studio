package crypto

import (
	"strings"
	"testing"
)

func TestArgon2HasherHashAndVerify(t *testing.T) {
	hasher, err := NewArgon2HasherWithParams(Argon2Params{
		Memory:      16 * 1024,
		Iterations:  2,
		Parallelism: 1,
		SaltLength:  16,
		KeyLength:   32,
	})
	if err != nil {
		t.Fatalf("NewArgon2HasherWithParams failed: %v", err)
	}

	pw := "enterprise-studio-password-2026"
	h1, err := hasher.Hash(pw)
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}
	h2, err := hasher.Hash(pw)
	if err != nil {
		t.Fatalf("Hash 2 failed: %v", err)
	}
	if h1 == h2 {
		t.Fatal("distinct random salts must produce distinct hashes")
	}
	if !strings.HasPrefix(h1, "$argon2id$v=19$m=16384,t=2,p=1$") {
		t.Fatalf("unexpected PHC format: %q", h1)
	}

	ok, err := hasher.Verify(pw, h1)
	if err != nil || !ok {
		t.Fatalf("expected Verify=true, got ok=%v err=%v", ok, err)
	}
	okWrong, err := hasher.Verify("wrong-password-2026", h1)
	if err != nil || okWrong {
		t.Fatalf("expected Verify=false for wrong password, got ok=%v err=%v", okWrong, err)
	}
}

func TestArgon2HasherRejectsInvalidInputs(t *testing.T) {
	h := NewArgon2Hasher()
	if _, err := h.Hash(""); err != ErrInvalidPassword {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	if _, err := h.Verify("", "$argon2id$v=19$m=65536,t=3,p=2$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5"); err != ErrInvalidPassword {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	for _, badHash := range []string{
		"",
		"$bcrypt$v=1$m=1,t=1,p=1$aa$bb",
		"$argon2id$v=18$m=65536,t=3,p=2$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5",
		"$argon2id$v=19$m=10,t=1,p=1$c2FsdHNhbHRzYWx0$a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5a2V5",
	} {
		if _, err := h.Verify("some-password-123", badHash); err == nil {
			t.Fatalf("expected error for malformed hash %q", badHash)
		}
	}
}

func TestRandomToken(t *testing.T) {
	t1, err := RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken failed: %v", err)
	}
	t2, err := RandomToken(32)
	if err != nil {
		t.Fatalf("RandomToken 2 failed: %v", err)
	}
	if len(t1) < 40 || t1 == t2 {
		t.Fatalf("unexpected tokens: %q / %q", t1, t2)
	}
	if _, err := RandomToken(8); err == nil {
		t.Fatal("expected error for short token length")
	}
}
