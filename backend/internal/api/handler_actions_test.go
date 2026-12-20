package api

import (
	"slices"
	"testing"
)

func TestCanTransition(t *testing.T) {
	cases := []struct {
		from, to string
		want     bool
	}{
		{"submitted", "under_review", true},
		{"submitted", "closed", true},
		{"submitted", "inquiry", false}, // must be reviewed first
		{"under_review", "inquiry", true},
		{"inquiry", "resolved", true},
		{"conciliation", "inquiry", true}, // conciliation failed
		{"resolved", "closed", true},
		{"resolved", "inquiry", false},
		{"under_review", "submitted", false},
		{"under_review", "under_review", false},
		{"closed", "under_review", false},
		{"withdrawn", "under_review", false},
		{"bogus", "closed", false},
	}
	for _, c := range cases {
		if got := canTransition(c.from, c.to); got != c.want {
			t.Errorf("canTransition(%s, %s) = %v, want %v", c.from, c.to, got, c.want)
		}
	}
}

// Rules that must hold however the table is edited later.
func TestTransitionInvariants(t *testing.T) {
	for from, tos := range handlerTransitions {
		if !slices.Contains(complaintStatuses, from) {
			t.Errorf("unknown from-status %q", from)
		}
		for _, to := range tos {
			if !slices.Contains(complaintStatuses, to) {
				t.Errorf("unknown to-status %q", to)
			}
			if to == "withdrawn" {
				t.Errorf("Handlers must never withdraw (%s -> withdrawn)", from)
			}
			if to == "submitted" {
				t.Errorf("nothing may move back to submitted (%s -> submitted)", from)
			}
			if to == from {
				t.Errorf("no-op transition %s -> %s", from, to)
			}
		}
	}
	for _, final := range []string{"closed", "withdrawn"} {
		if len(handlerTransitions[final]) > 0 {
			t.Errorf("%s must be final", final)
		}
	}
}

func TestValidateStatusChangeConciliationNeedsNote(t *testing.T) {
	str := func(s string) *string { return &s }
	cases := []struct {
		name    string
		req     statusChangeRequest
		wantMsg string // "" = valid
	}{
		{"conciliation without note", statusChangeRequest{FromStatus: "under_review", ToStatus: "conciliation"}, msgConciliationNote},
		{"conciliation with blank note", statusChangeRequest{FromStatus: "under_review", ToStatus: "conciliation", Note: str("   ")}, msgConciliationNote},
		{"conciliation with note", statusChangeRequest{FromStatus: "under_review", ToStatus: "conciliation", Note: str("Complainant asked for conciliation on 18 Dec by email.")}, ""},
		{"other status, no note needed", statusChangeRequest{FromStatus: "under_review", ToStatus: "inquiry"}, ""},
		{"unknown status", statusChangeRequest{FromStatus: "under_review", ToStatus: "bogus"}, "from_status and to_status must be valid statuses."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			note, msg := validateStatusChange(c.req)
			if msg != c.wantMsg {
				t.Fatalf("msg = %q, want %q", msg, c.wantMsg)
			}
			if c.wantMsg == "" && c.req.Note != nil && (note == nil || *note == "") {
				t.Error("valid note was dropped")
			}
		})
	}
}

// allowedNext is what the Handler screen offers; it must agree with
// canTransition exactly, and never be nil (JSON null would break the UI).
func TestAllowedNextMatchesCanTransition(t *testing.T) {
	for _, from := range complaintStatuses {
		next := allowedNext(from)
		if next == nil {
			t.Fatalf("allowedNext(%q) is nil, want empty slice", from)
		}
		for _, to := range complaintStatuses {
			if got, want := slices.Contains(next, to), canTransition(from, to); got != want {
				t.Errorf("%s → %s: offered=%v but canTransition=%v", from, to, got, want)
			}
		}
	}
	for _, done := range []string{"closed", "withdrawn"} {
		if n := allowedNext(done); len(n) != 0 {
			t.Errorf("allowedNext(%q) = %v, want none", done, n)
		}
	}
	// Changing the returned slice must not change the rules table.
	n := allowedNext("submitted")
	n[0] = "resolved"
	if !canTransition("submitted", "under_review") || canTransition("submitted", "resolved") {
		t.Error("allowedNext leaked the shared transitions slice")
	}
}
