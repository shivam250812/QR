package auth

import (
	"strings"
	"testing"
)

func TestNewSessionToken(t *testing.T) {
	tok, hash, err := NewSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 43 { // 32 bytes, base64url without padding
		t.Errorf("token length = %d, want 43", len(tok))
	}
	if hash != HashSessionToken(tok) || len(hash) != 64 {
		t.Errorf("hash must be the 64-char hex SHA-256 of the token")
	}
	if tok2, _, _ := NewSessionToken(); tok2 == tok {
		t.Error("two tokens were equal")
	}
}

func TestPassword(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "correct horse") || CheckPassword(h, "wrong horse") {
		t.Error("CheckPassword gave the wrong answer")
	}
	if _, err := HashPassword("short12"); err != ErrPasswordTooShort {
		t.Error("7-char password should be refused")
	}
	if _, err := HashPassword(strings.Repeat("a", 73)); err != ErrPasswordTooLong {
		t.Error("73-byte password should be refused, not truncated")
	}
}

func TestValidatePasswordCountsCharactersNotBytes(t *testing.T) {
	// 8 Devanagari characters = 24 bytes. The old byte-based check would have
	// accepted 3 such characters (9 bytes) as "8 or more"; this must count runes.
	if err := ValidatePassword("नमस्ते"); err != ErrPasswordTooShort { // 6 runes, 18 bytes
		t.Errorf("6 Devanagari chars: got %v, want too short", err)
	}
	if err := ValidatePassword("सुरक्षितपासवर्ड"); err != nil { // 15 runes, 45 bytes
		t.Errorf("15 Devanagari chars (45 bytes): got %v, want ok", err)
	}
	if err := ValidatePassword(strings.Repeat("क", 25)); err != ErrPasswordTooLong { // 75 bytes
		t.Errorf("25 Devanagari chars (75 bytes): got %v, want too long", err)
	}
}

func TestNewTempPassword(t *testing.T) {
	seen := map[string]bool{}
	counts := map[rune]int{}
	for range 2000 {
		p, err := NewTempPassword()
		if err != nil {
			t.Fatal(err)
		}
		if len(p) != TempPasswordLen {
			t.Fatalf("length %d, want %d", len(p), TempPasswordLen)
		}
		for _, c := range p {
			if !strings.ContainsRune(tempPasswordAlphabet, c) {
				t.Fatalf("character %q is not in the alphabet", c)
			}
			counts[c]++
		}
		if ValidatePassword(p) != nil {
			t.Fatalf("temp password %q fails the password rules", p)
		}
		seen[p] = true
	}
	if len(seen) != 2000 {
		t.Error("duplicate temporary passwords")
	}
	for _, c := range "0O1lI" {
		if counts[c] > 0 {
			t.Errorf("look-alike %q used", c)
		}
	}
	// 28,000 characters over 57 letters is ~491 each. Plain b%57 would give the
	// first 28 letters about 22% more than the rest; a uniform draw keeps every
	// letter well inside these bounds.
	for _, c := range tempPasswordAlphabet {
		if counts[c] < 380 || counts[c] > 610 {
			t.Errorf("%q drawn %d times: distribution looks skewed", c, counts[c])
		}
	}
}

func TestRandomToken(t *testing.T) {
	a, _ := RandomToken(32)
	b, _ := RandomToken(32)
	if len(a) != 43 || a == b {
		t.Errorf("tokens %q %q", a, b)
	}
}
