package db

import (
	"context"
	"fmt"
	"log"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// SeedAdmin creates the first Admin from environment values, because nobody
// can sign up as Admin. It is safe to run on every start: if any Admin
// already exists it does nothing.
func SeedAdmin(ctx context.Context, pool *pgxpool.Pool, email, password string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || password == "" {
		log.Println("seed: ADMIN_EMAIL or ADMIN_PASSWORD not set, skipping admin seed")
		return nil
	}
	if len(password) < 8 {
		return fmt.Errorf("seed: ADMIN_PASSWORD must be at least 8 characters")
	}
	if len(password) > 72 {
		// bcrypt ignores anything past 72 bytes; refuse rather than silently truncate.
		return fmt.Errorf("seed: ADMIN_PASSWORD must be at most 72 bytes")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("seed: hash password: %w", err)
	}

	// One statement: insert only if no admin exists. Checking and inserting in
	// separate queries could create two admins if two servers start together.
	tag, err := pool.Exec(ctx, `
		INSERT INTO users (name, email, password_hash, role)
		SELECT 'Administrator', $1, $2, 'admin'
		WHERE NOT EXISTS (SELECT 1 FROM users WHERE role = 'admin')`,
		email, string(hash))
	if err != nil {
		return fmt.Errorf("seed: insert admin: %w", err)
	}
	if tag.RowsAffected() == 1 {
		log.Printf("seed: created first admin %s", email)
	}
	return nil
}
