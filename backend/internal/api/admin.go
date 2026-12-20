package api

// Admin endpoints: manage Handler and User accounts, and QR invites.
//
// Admins manage people, not cases. No query in this file or admin_invites.go
// reads complaints, conversations or messages, not even as a count: a
// "has filed a complaint" column would tell the Admin who reported. The
// guard test in admin_test.go fails if any Admin query starts to.
//
// Admin accounts themselves can't be changed here (only user and handler
// rows are targeted), so an Admin can't lock themselves or the only other
// Admin out by mistake.

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/shivamjogdand/ungender/backend/internal/auth"
)

type adminAccount struct {
	ID                 string    `json:"id"`
	Name               string    `json:"name"`
	Email              string    `json:"email"`
	Role               string    `json:"role"`
	Department         *string   `json:"department"`
	IsActive           bool      `json:"is_active"`
	MustChangePassword bool      `json:"must_change_password"`
	CreatedAt          time.Time `json:"created_at"`
}

const (
	msgAccountNotFound = "Account not found."

	adminAccountColumns = `id, name, email, role, department, is_active, must_change_password, created_at`

	// $1 role, $2 active filter ('' | 'true' | 'false'), $3 search text,
	// $4 limit, $5 offset. The search escapes LIKE wildcards (see likePattern).
	adminListAccountsSQL = `
		SELECT ` + adminAccountColumns + `, count(*) OVER ()
		FROM users
		WHERE role = $1
		  AND ($2 = '' OR is_active = ($2 = 'true'))
		  AND ($3 = '' OR name ILIKE $3 OR email ILIKE $3)
		ORDER BY created_at DESC, id
		LIMIT $4 OFFSET $5`

	adminCreateHandlerSQL = `
		INSERT INTO users (name, email, password_hash, role, must_change_password)
		VALUES ($1, $2, $3, 'handler', TRUE)
		RETURNING ` + adminAccountColumns

	// Only user and handler rows can be changed: role IN (...) in every WHERE.
	adminSetActiveSQL = `
		UPDATE users SET is_active = $2
		WHERE id = $1 AND role IN ('user', 'handler')
		RETURNING ` + adminAccountColumns

	adminResetPasswordSQL = `
		UPDATE users SET password_hash = $2, must_change_password = TRUE
		WHERE id = $1 AND role IN ('user', 'handler')
		RETURNING ` + adminAccountColumns

	adminDeleteSessionsSQL = `DELETE FROM sessions WHERE user_id = $1`
)

func scanAdminAccount(row pgx.Row, a *adminAccount, extra ...any) error {
	return row.Scan(append([]any{
		&a.ID, &a.Name, &a.Email, &a.Role, &a.Department, &a.IsActive, &a.MustChangePassword, &a.CreatedAt,
	}, extra...)...)
}

// ---------------------------------------------------------------- GET /api/admin/handlers, /api/admin/users
//
// Query: ?active=true|false&q=<name or email>&limit=&offset=

func (s *Server) adminListHandlers(w http.ResponseWriter, r *http.Request) {
	s.adminListAccounts(w, r, "handler")
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request) {
	s.adminListAccounts(w, r, "user")
}

func (s *Server) adminListAccounts(w http.ResponseWriter, r *http.Request, role string) {
	q := r.URL.Query()
	active := q.Get("active")
	if active != "" && active != "true" && active != "false" {
		writeError(w, http.StatusBadRequest, "active must be true or false.")
		return
	}
	search := strings.TrimSpace(q.Get("q"))
	if utf8.RuneCountInString(search) > 200 {
		writeError(w, http.StatusBadRequest, "Search text is too long.")
		return
	}
	limit, ok := intParam(q.Get("limit"), defaultPageSize, 1, maxPageSize)
	if !ok {
		writeError(w, http.StatusBadRequest, "limit must be a number from 1 to 200.")
		return
	}
	offset, ok := intParam(q.Get("offset"), 0, 0, 1_000_000)
	if !ok {
		writeError(w, http.StatusBadRequest, "offset must be a number, 0 or more.")
		return
	}

	rows, err := s.DB.Query(r.Context(), adminListAccountsSQL, role, active, likePattern(search), limit, offset)
	if err != nil {
		internalError(w, "admin list accounts", err)
		return
	}
	total := 0
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (adminAccount, error) {
		var a adminAccount
		err := scanAdminAccount(row, &a, &total)
		return a, err
	})
	if err != nil {
		internalError(w, "admin scan accounts", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": list, "total": total, "limit": limit, "offset": offset})
}

// likePattern turns search text into a "contains" pattern for ILIKE,
// escaping % and _ so they are matched literally (backslash is ILIKE's
// default escape character). Empty stays empty, meaning "no filter".
func likePattern(s string) string {
	if s == "" {
		return ""
	}
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(s) + "%"
}

// ---------------------------------------------------------------- POST /api/admin/handlers

type createHandlerRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// adminCreateHandler creates a Handler with a random temporary password and
// returns it ONCE. The Admin passes it on; the Handler must change it at
// first login (requireRole blocks every other route until they do).
func (s *Server) adminCreateHandler(w http.ResponseWriter, r *http.Request) {
	var req createHandlerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	email := normalizeEmail(req.Email)
	if name == "" || utf8.RuneCountInString(name) > 200 {
		writeError(w, http.StatusBadRequest, "Name is required (up to 200 characters).")
		return
	}
	if !validEmail(email) {
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	}

	temp, hash, ok := newTempPasswordHash(w)
	if !ok {
		return
	}
	var a adminAccount
	err := scanAdminAccount(s.DB.QueryRow(r.Context(), adminCreateHandlerSQL, name, email, hash), &a)
	if isUniqueViolation(err) {
		writeError(w, http.StatusConflict, "An account with this email already exists.")
		return
	}
	if err != nil {
		internalError(w, "admin create handler", err)
		return
	}
	writeTempPassword(w, http.StatusCreated, a, temp)
}

// ---------------------------------------------------------------- POST /api/admin/accounts/{id}/deactivate, /reactivate

func (s *Server) adminDeactivate(w http.ResponseWriter, r *http.Request) {
	s.adminSetActive(w, r, false)
}

func (s *Server) adminReactivate(w http.ResponseWriter, r *http.Request) {
	s.adminSetActive(w, r, true)
}

// adminSetActive turns an account on or off. Deactivating also deletes the
// account's sessions in the same transaction. (lookupSession already
// refuses inactive users, so this is a second guard plus tidying up.)
// Nothing else is deleted: a User's complaints and conversations are
// records that must stay.
func (s *Server) adminSetActive(w http.ResponseWriter, r *http.Request, active bool) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgAccountNotFound)
		return
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "set active begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var a adminAccount
	err = scanAdminAccount(tx.QueryRow(ctx, adminSetActiveSQL, id, active), &a)
	if errors.Is(err, pgx.ErrNoRows) {
		// Missing, or an Admin account: both are "not found" from here.
		writeError(w, http.StatusNotFound, msgAccountNotFound)
		return
	}
	if err != nil {
		internalError(w, "set active", err)
		return
	}
	if !active {
		if _, err := tx.Exec(ctx, adminDeleteSessionsSQL, id); err != nil {
			internalError(w, "deactivate sessions", err)
			return
		}
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "set active commit", err)
		return
	}
	writeJSON(w, http.StatusOK, a)
}

// ---------------------------------------------------------------- POST /api/admin/accounts/{id}/reset-password

// adminResetPassword gives a User or Handler a new temporary password (there
// is no email-based reset). It logs them out everywhere, so whoever was using
// the old password loses access at once.
func (s *Server) adminResetPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgAccountNotFound)
		return
	}
	temp, hash, ok := newTempPasswordHash(w)
	if !ok {
		return
	}
	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "reset begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var a adminAccount
	err = scanAdminAccount(tx.QueryRow(ctx, adminResetPasswordSQL, id, hash), &a)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgAccountNotFound)
		return
	}
	if err != nil {
		internalError(w, "reset password", err)
		return
	}
	if _, err := tx.Exec(ctx, adminDeleteSessionsSQL, id); err != nil {
		internalError(w, "reset sessions", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "reset commit", err)
		return
	}
	writeTempPassword(w, http.StatusOK, a, temp)
}

// ---------------------------------------------------------------- helpers

// newTempPasswordHash makes a temporary password and its bcrypt hash. Hashed
// before any transaction opens, because bcrypt is slow.
func newTempPasswordHash(w http.ResponseWriter) (temp, hash string, ok bool) {
	temp, err := auth.NewTempPassword()
	if err == nil {
		hash, err = auth.HashPassword(temp)
	}
	if err != nil {
		internalError(w, "temp password", err)
		return "", "", false
	}
	return temp, hash, true
}

// writeTempPassword returns the account with its one-time password.
// no-store keeps the password out of browser and proxy caches; it is never
// stored in plain text anywhere, so this response is the only copy.
func writeTempPassword(w http.ResponseWriter, code int, a adminAccount, temp string) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, code, map[string]any{"account": a, "temporary_password": temp})
}
