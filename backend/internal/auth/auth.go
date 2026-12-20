// Package auth holds the security primitives: session tokens and password hashing.
// It has no database or HTTP code, so it is easy to test and reason about.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

const (
	// CookieName is the name of the session cookie.
	CookieName = "session"
	// SessionTTL is how long a session lasts. Fixed (not sliding): after this
	// the user logs in again. Short on purpose for a PoSH reporting tool that
	// may be opened on shared or borrowed devices.
	SessionTTL = 24 * time.Hour

	// MinPasswordChars counts characters (runes), not bytes, so a password in
	// Hindi or with emoji isn't treated as longer than it looks.
	MinPasswordChars = 8
	// bcrypt only looks at the first 72 bytes; longer passwords are refused
	// rather than silently truncated. This limit is in bytes because that is
	// what bcrypt counts: 72 ASCII characters, but only ~24 Devanagari ones.
	MaxPasswordBytes = 72
)

var (
	ErrPasswordTooShort = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong  = errors.New("password is too long (limit is 72 bytes: about 72 English letters, fewer in other scripts)")
)

// ValidatePassword checks the length rules without hashing.
func ValidatePassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordChars {
		return ErrPasswordTooShort
	}
	if len(password) > MaxPasswordBytes {
		return ErrPasswordTooLong
	}
	return nil
}

// NewSessionToken returns a random token for the cookie and the hash to
// store in the database. Only the hash is stored, so a database leak does
// not give out working sessions.
func NewSessionToken() (token, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = base64.RawURLEncoding.EncodeToString(b)
	return token, HashSessionToken(token), nil
}

// HashSessionToken is SHA-256, not bcrypt, on purpose: the token is 32 random
// bytes, so it can't be guessed, and it is checked on every request, so it must be fast.
func HashSessionToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func HashPassword(password string) (string, error) {
	if err := ValidatePassword(password); err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(h), err
}

func CheckPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// dummyHash is compared against when the email doesn't exist, so a login
// for an unknown email takes as long as one with a wrong password. Without
// it, response time would reveal which emails are registered.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy-password-for-timing"), bcrypt.DefaultCost)

func CheckPasswordAgainstDummy(password string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
}

// RandomToken returns n random bytes from crypto/rand, base64url-encoded.
// Used for QR invite tokens (32 bytes, like session tokens).
func RandomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// tempPasswordAlphabet leaves out look-alikes (0/O, 1/l/I) because an Admin
// may read the password out or copy it by hand.
const tempPasswordAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"

// TempPasswordLen: 14 characters from 57 gives about 82 bits of randomness.
const TempPasswordLen = 14

// NewTempPassword makes a one-time password for an account an Admin creates
// or resets. The account is marked must_change_password, so it only works
// until the first login.
func NewTempPassword() (string, error) {
	out := make([]byte, TempPasswordLen)
	// Rejection sampling: bytes >= 228 (4 * 57) are thrown away, so each
	// character is exactly equally likely. b % 57 on every byte would
	// favour the first 256 % 57 = 28 characters slightly.
	limit := byte(256 / len(tempPasswordAlphabet) * len(tempPasswordAlphabet))
	buf := make([]byte, 1)
	for i := 0; i < len(out); {
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		if buf[0] >= limit {
			continue
		}
		out[i] = tempPasswordAlphabet[int(buf[0])%len(tempPasswordAlphabet)]
		i++
	}
	return string(out), nil
}
