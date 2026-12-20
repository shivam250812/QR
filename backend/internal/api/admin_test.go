package api

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Admins manage people, not cases. If this fails, an Admin query can see
// complaints or conversations, which could reveal who reported.
func TestAdminQueriesNeverTouchCases(t *testing.T) {
	caseTables := regexp.MustCompile(`\b(complaints|complaint_events|conversations|messages)\b`)
	for i, sql := range adminQueries {
		if m := caseTables.FindString(sql); m != "" {
			t.Errorf("admin query %d reads %q:\n%s", i, m, sql)
		}
	}
}

// Admin account actions must only ever target User and Handler rows.
func TestAdminWritesExcludeAdminAccounts(t *testing.T) {
	for _, sql := range []string{adminSetActiveSQL, adminResetPasswordSQL} {
		if !strings.Contains(sql, "role IN ('user', 'handler')") {
			t.Errorf("query can change an Admin account:\n%s", sql)
		}
	}
}

// The Admin's account view has no field that could carry case data.
func TestAdminAccountHasNoCaseFields(t *testing.T) {
	typ := reflect.TypeOf(adminAccount{})
	for i := range typ.NumField() {
		tag := strings.ToLower(typ.Field(i).Tag.Get("json"))
		for _, bad := range []string{"complaint", "conversation", "message", "report", "case"} {
			if strings.Contains(tag, bad) {
				t.Errorf("adminAccount.%s (%q) looks like case data", typ.Field(i).Name, tag)
			}
		}
	}
}

func TestLikePattern(t *testing.T) {
	for in, want := range map[string]string{
		"":        "",
		"priya":   "%priya%",
		"100%":    `%100\%%`,
		"a_b":     `%a\_b%`,
		`back\sl`: `%back\\sl%`,
		"%_":      `%\%\_%`,
	} {
		if got := likePattern(in); got != want {
			t.Errorf("likePattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestValidateInvite(t *testing.T) {
	now := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC)
	past, future := now.Add(-time.Minute), now.Add(24*time.Hour)
	n := func(i int) *int { return &i }
	s := func(v string) *string { return &v }

	cases := []struct {
		name    string
		req     createInviteRequest
		wantMsg string
	}{
		{"all empty = never expires, unlimited", createInviteRequest{}, ""},
		{"future expiry, 50 uses, label", createInviteRequest{ExpiresAt: &future, MaxUses: n(50), Label: s("Pune poster")}, ""},
		{"expiry in the past", createInviteRequest{ExpiresAt: &past}, "Expiry must be in the future."},
		{"expiry exactly now", createInviteRequest{ExpiresAt: &now}, "Expiry must be in the future."},
		{"zero uses", createInviteRequest{MaxUses: n(0)}, "Maximum uses must be from 1 to 100,000 (or empty for unlimited)."},
		{"too many uses", createInviteRequest{MaxUses: n(100_001)}, "Maximum uses must be from 1 to 100,000 (or empty for unlimited)."},
		{"label too long", createInviteRequest{Label: s(strings.Repeat("x", 101))}, "Label is too long."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, msg := validateInvite(c.req, now); msg != c.wantMsg {
				t.Errorf("msg = %q, want %q", msg, c.wantMsg)
			}
		})
	}
}
