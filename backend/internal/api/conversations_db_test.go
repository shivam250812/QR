package api

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shivamjogdand/ungender/backend/internal/db"
)

// Database tests run only when TEST_DATABASE_URL points at a THROWAWAY
// database (migrations are applied to it). Skipped otherwise.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := db.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCreateConversationRetriesOnPseudonymClash(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) // leave the database as it was

	var userID string
	if err := tx.QueryRow(ctx, `INSERT INTO users (name, email, password_hash, role)
		VALUES ('t', 'clash@test.local', 'x', 'user') RETURNING id`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO conversations (user_id, pseudonym) VALUES ($1, 'Reporter #AAAAAA')`, userID); err != nil {
		t.Fatal(err)
	}

	// The generator returns the taken name twice, then a free one.
	calls := 0
	gen := func() (string, error) {
		calls++
		if calls <= 2 {
			return "Reporter #AAAAAA", nil
		}
		return "Reporter #BBBBBB", nil
	}
	c, err := createConversation(ctx, tx, userID, gen)
	if err != nil {
		t.Fatalf("createConversation: %v", err)
	}
	if c.Pseudonym != "Reporter #BBBBBB" || calls != 3 {
		t.Errorf("got %q after %d calls, want Reporter #BBBBBB after 3", c.Pseudonym, calls)
	}

	// Always clashing: gives up after pseudonymAttempts, and the transaction
	// is still usable (ON CONFLICT DO NOTHING doesn't abort it).
	calls = 0
	_, err = createConversation(ctx, tx, userID, func() (string, error) { calls++; return "Reporter #AAAAAA", nil })
	if !errors.Is(err, errPseudonymExhausted) || calls != pseudonymAttempts {
		t.Errorf("err = %v after %d calls, want errPseudonymExhausted after %d", err, calls, pseudonymAttempts)
	}
	if _, err := tx.Exec(ctx, `SELECT 1`); err != nil {
		t.Errorf("transaction aborted after clashes: %v", err)
	}
}
