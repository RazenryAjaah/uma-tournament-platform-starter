package security

import (
	"strings"
	"testing"
)

func TestHashAndVerifyPassword(t *testing.T) {
	hash, err := HashPassword("uma-musume-strong-pass-2026")
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$") {
		t.Fatalf("unexpected hash prefix: %q", hash)
	}

	ok, err := VerifyPassword("uma-musume-strong-pass-2026", hash)
	if err != nil || !ok {
		t.Fatalf("expected valid password match, ok=%v err=%v", ok, err)
	}

	ok, err = VerifyPassword("wrong-password-12345", hash)
	if err != nil || ok {
		t.Fatalf("expected mismatch for wrong password, ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordEnforcesLengthBounds(t *testing.T) {
	if _, err := HashPassword("short123"); err == nil {
		t.Fatal("expected error for password shorter than 12 chars")
	}
	if _, err := HashPassword(strings.Repeat("a", 129)); err == nil {
		t.Fatal("expected error for password longer than 128 chars")
	}
}

func TestGenerateAndHashSessionToken(t *testing.T) {
	raw1, hash1, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate token 1: %v", err)
	}
	raw2, hash2, err := GenerateSessionToken()
	if err != nil {
		t.Fatalf("generate token 2: %v", err)
	}
	if raw1 == raw2 || hash1 == hash2 {
		t.Fatal("expected unique random session tokens")
	}
	if HashToken(raw1) != hash1 {
		t.Fatal("HashToken did not match generated digest")
	}
	if len(hash1) != 64 {
		t.Fatalf("expected 64-char sha256 hex digest, got %d", len(hash1))
	}
}
