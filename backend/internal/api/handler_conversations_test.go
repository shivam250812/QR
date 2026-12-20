package api

import (
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
)

// These tests guard the anonymity rules. If one fails, a change has made a
// Handler response able to identify the person behind a conversation.

// Rule 1: Handler response structs have no identity fields and no exact times.
func TestHandlerMessengerStructsCarryNoIdentity(t *testing.T) {
	forbidden := map[string]bool{
		"user_id": true, "user": true, "name": true, "email": true, "department": true,
		"user_name": true, "user_email": true, "user_department": true,
		"created_at": true, "updated_at": true, "last_activity_at": true,
	}
	timeType := reflect.TypeOf(time.Time{})
	for _, v := range []any{handlerConversation{}, handlerMessage{}} {
		typ := reflect.TypeOf(v)
		for i := range typ.NumField() {
			f := typ.Field(i)
			tag := strings.Split(f.Tag.Get("json"), ",")[0]
			if forbidden[tag] {
				t.Errorf("%s.%s has forbidden JSON name %q", typ.Name(), f.Name, tag)
			}
			ft := f.Type
			if ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft == timeType {
				t.Errorf("%s.%s is an exact time; Handlers get day-level dates only", typ.Name(), f.Name)
			}
			if f.Anonymous {
				t.Errorf("%s embeds %s: embedded structs could bring identity fields in", typ.Name(), f.Name)
			}
		}
	}
}

// Rule 2: no Handler query reads conversations.user_id or joins users for the
// conversation's owner. The one allowed users join is for the replying Handler.
func TestHandlerMessengerSQLNeverTouchesTheUser(t *testing.T) {
	allowedJoin := "JOIN users h ON h.id = m.sender_handler_id"
	usersRef := regexp.MustCompile(`\busers\b`)
	for i, sql := range handlerConversationSQL {
		if strings.Contains(sql, "user_id") {
			t.Errorf("query %d mentions user_id:\n%s", i, sql)
		}
		if got, want := len(usersRef.FindAllString(sql, -1)), strings.Count(sql, allowedJoin); got != want {
			t.Errorf("query %d uses the users table other than for the replying Handler:\n%s", i, sql)
		}
	}
}

func TestNewPseudonym(t *testing.T) {
	re := regexp.MustCompile(`^Reporter #[0-9A-F]{6}$`)
	seen := map[string]bool{}
	for range 100 {
		p, err := newPseudonym()
		if err != nil {
			t.Fatal(err)
		}
		if !re.MatchString(p) {
			t.Fatalf("bad pseudonym %q", p)
		}
		seen[p] = true
	}
	// 100 draws from 16.7 million: a repeat is ~0.03% likely; 3+ would mean broken randomness.
	if len(seen) < 98 {
		t.Errorf("only %d distinct pseudonyms in 100 draws", len(seen))
	}
}

func TestCleanMessage(t *testing.T) {
	cases := []struct {
		name, body, wantClean, wantProblem string
	}{
		{"empty", "", "", msgEmptyMessage},
		{"only whitespace is empty", "   \n\t ", "", msgEmptyMessage},
		{"trimmed", "  hello \n", "hello", ""},
		{"exactly 4000 ASCII", strings.Repeat("a", 4000), strings.Repeat("a", 4000), ""},
		// 4000 characters but 12000 bytes: the limit counts characters.
		{"exactly 4000 Devanagari", strings.Repeat("क", 4000), strings.Repeat("क", 4000), ""},
		{"4001 is too long", strings.Repeat("a", 4001), "", "Message is too long (4001 characters). The limit is 4,000."},
		// Surrounding whitespace doesn't count towards the limit.
		{"4000 plus padding is fine", "  " + strings.Repeat("a", 4000) + "\n", strings.Repeat("a", 4000), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			clean, problem := cleanMessage(c.body, msgEmptyMessage)
			if clean != c.wantClean || problem != c.wantProblem {
				t.Errorf("got (%d chars, %q), want (%d chars, %q)",
					len([]rune(clean)), problem, len([]rune(c.wantClean)), c.wantProblem)
			}
		})
	}
	// Each caller words the empty case for its own screen.
	if _, p := cleanMessage(" ", msgEmptyFirstMessage); p != msgEmptyFirstMessage {
		t.Errorf("first-message wording not used: %q", p)
	}
}
