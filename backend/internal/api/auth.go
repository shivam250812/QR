package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/mail"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/shivamjogdand/ungender/backend/internal/auth"
)

const (
	msgInvalidInvite  = "This QR code is no longer valid. Ask your Admin for a new one."
	msgBadLogin       = "Incorrect email or password."
	msgRegisterFailed = "We couldn't create an account with these details. " +
		"If you've registered before, log in instead."
)

// inviteUsable is the single definition of a usable invite, shared by the
// GET check and the registration UPDATE so the two can never disagree.
const inviteUsable = `
	revoked_at IS NULL
	AND (expires_at IS NULL OR expires_at > now())
	AND (max_uses IS NULL OR use_count < max_uses)`

// ---------------------------------------------------------------- GET /api/invites/{token}

// checkInvite lets the join page show an error before the user fills the form.
// It is only a hint: register checks the token again, atomically, because the
// invite can expire or fill up between this call and the form submit.
// Every failure gives the same answer; the reason doesn't help the user.
func (s *Server) checkInvite(w http.ResponseWriter, r *http.Request) {
	token := r.PathValue("token")
	if token == "" || len(token) > 200 {
		writeError(w, http.StatusNotFound, msgInvalidInvite)
		return
	}
	var ok bool
	err := s.DB.QueryRow(r.Context(),
		`SELECT EXISTS (SELECT 1 FROM invite_tokens WHERE token = $1 AND `+inviteUsable+`)`, token,
	).Scan(&ok)
	if err != nil {
		log.Printf("check invite: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !ok {
		writeError(w, http.StatusNotFound, msgInvalidInvite)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"valid": true})
}

// ---------------------------------------------------------------- POST /api/register

type registerRequest struct {
	Token      string  `json:"token"`
	Name       string  `json:"name"`
	Email      string  `json:"email"`
	Password   string  `json:"password"`
	Department *string `json:"department"`
}

// register creates a User (never any other role) from a QR invite and logs them in.
func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	name := strings.TrimSpace(req.Name)
	email := normalizeEmail(req.Email)
	var department *string
	if req.Department != nil {
		if d := strings.TrimSpace(*req.Department); d != "" {
			department = &d
		}
	}
	switch {
	case req.Token == "" || len(req.Token) > 200:
		writeError(w, http.StatusBadRequest, msgInvalidInvite)
		return
	case name == "" || utf8.RuneCountInString(name) > 200:
		writeError(w, http.StatusBadRequest, "Name is required (up to 200 characters).")
		return
	case !validEmail(email):
		writeError(w, http.StatusBadRequest, "Enter a valid email address.")
		return
	case department != nil && utf8.RuneCountInString(*department) > 200:
		writeError(w, http.StatusBadRequest, "Department can be up to 200 characters.")
		return
	}

	// Hash before opening the transaction: bcrypt takes ~50-100 ms, and the
	// invite row stays locked from the UPDATE below until commit.
	hash, err := auth.HashPassword(req.Password)
	if msg, ok := passwordRuleMessage(err); ok {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err != nil {
		log.Printf("hash password: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		log.Printf("register begin: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer tx.Rollback(ctx) // no-op after a successful Commit

	// Claim one use of the invite in a single statement. The row lock makes
	// concurrent sign-ups take turns, so use_count can't pass max_uses.
	// It is in the same transaction as the user INSERT, so a failed sign-up
	// (e.g. duplicate email) rolls the use back.
	var inviteID string
	err = tx.QueryRow(ctx,
		`UPDATE invite_tokens SET use_count = use_count + 1
		 WHERE token = $1 AND `+inviteUsable+` RETURNING id`, req.Token,
	).Scan(&inviteID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusBadRequest, msgInvalidInvite)
		return
	}
	if err != nil {
		log.Printf("claim invite: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// role is a literal here: the request has no role field, and
	// decodeJSON rejects unknown fields, so no client can choose a role.
	var u CurrentUser
	err = tx.QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, role, department)
		VALUES ($1, $2, $3, 'user', $4)
		RETURNING id, name, email, role, must_change_password`,
		name, email, hash, department,
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.MustChangePassword)
	if isUniqueViolation(err) {
		// Neutral wording: the message doesn't say "this email is registered".
		// Honest limit: because a successful sign-up logs you in at once, a
		// failed one still hints that the email may exist. Hiding that fully
		// needs email verification (always answer "check your inbox"), which
		// this app doesn't have. The invite token is also required, which
		// limits who can probe at all. The rollback means the invite use is
		// not spent.
		writeError(w, http.StatusBadRequest, msgRegisterFailed)
		return
	}
	if err != nil {
		log.Printf("insert user: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	token, expires, err := createSession(ctx, tx, u.ID)
	if err != nil {
		log.Printf("create session: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("register commit: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	s.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusCreated, u)
}

// ---------------------------------------------------------------- POST /api/login

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx := r.Context()

	var (
		u        CurrentUser
		hash     string
		isActive bool
	)
	err := s.DB.QueryRow(ctx, `
		SELECT id, name, email, role, must_change_password, password_hash, is_active
		FROM users WHERE lower(email) = $1`, normalizeEmail(req.Email),
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.MustChangePassword, &hash, &isActive)

	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// Same work and same answer as a wrong password, so neither the
		// message nor the response time reveals whether the email exists.
		auth.CheckPasswordAgainstDummy(req.Password)
		writeError(w, http.StatusUnauthorized, msgBadLogin)
		return
	case err != nil:
		log.Printf("login lookup: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	case !auth.CheckPassword(hash, req.Password):
		writeError(w, http.StatusUnauthorized, msgBadLogin)
		return
	case !isActive:
		// Only said after a correct password, so it reveals nothing to a guesser.
		writeError(w, http.StatusForbidden, "This account has been deactivated. Contact your Admin.")
		return
	}

	// Tidy up this user's expired sessions; cheap, and keeps the table small.
	if _, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now()`, u.ID); err != nil {
		log.Printf("delete expired sessions: %v", err)
	}

	// A new token on every login, so a token planted before login is useless.
	token, expires, err := createSession(ctx, s.DB, u.ID)
	if err != nil {
		log.Printf("create session: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.setSessionCookie(w, token, expires)
	writeJSON(w, http.StatusOK, u)
}

// ---------------------------------------------------------------- POST /api/logout

// logout deletes the session row, so the token stops working on the server
// even if a copy of the cookie survives somewhere. Always 204: logging out
// twice, or without a session, is not an error.
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" {
		if _, err := s.DB.Exec(r.Context(),
			`DELETE FROM sessions WHERE token_hash = $1`, auth.HashSessionToken(c.Value)); err != nil {
			log.Printf("logout: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
	}
	s.clearSessionCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- GET /api/me

// me tells the frontend who is logged in, so it can pick the right screens.
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, currentUser(r))
}

// ---------------------------------------------------------------- POST /api/me/password

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// changePassword lets any logged-in user set a new password. Handlers created
// by an Admin get a temporary password (must_change_password = true) and use
// this to replace it. The current password is required so that someone who
// finds an unlocked, logged-in device can't take over the account.
// All the user's other sessions are ended; the one making the request stays.
func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var req changePasswordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u := currentUser(r)
	ctx := r.Context()

	var hash string
	if err := s.DB.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, u.ID).Scan(&hash); err != nil {
		log.Printf("change password lookup: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if !auth.CheckPassword(hash, req.CurrentPassword) {
		writeError(w, http.StatusBadRequest, "Your current password is incorrect.")
		return
	}
	if req.NewPassword == req.CurrentPassword {
		writeError(w, http.StatusBadRequest, "Choose a password different from your current one.")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if msg, ok := passwordRuleMessage(err); ok {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err != nil {
		log.Printf("hash password: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	// The cookie was already validated by requireAuth, so it is present.
	c, _ := r.Cookie(auth.CookieName)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		log.Printf("change password begin: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx,
		`UPDATE users SET password_hash = $1, must_change_password = FALSE WHERE id = $2`,
		newHash, u.ID); err != nil {
		log.Printf("change password update: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	// A changed password should lock out anyone else logged in as this user.
	if _, err := tx.Exec(ctx,
		`DELETE FROM sessions WHERE user_id = $1 AND token_hash <> $2`,
		u.ID, auth.HashSessionToken(c.Value)); err != nil {
		log.Printf("change password sessions: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	if err := tx.Commit(ctx); err != nil {
		log.Printf("change password commit: %v", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------- helpers

// passwordRuleMessage turns a password-rule error into a message for the
// user. ok is false for any other error (including nil).
func passwordRuleMessage(err error) (msg string, ok bool) {
	switch {
	case errors.Is(err, auth.ErrPasswordTooShort):
		return "Password must be at least 8 characters.", true
	case errors.Is(err, auth.ErrPasswordTooLong):
		return "Password is too long. Use up to 72 English letters (fewer in other scripts).", true
	}
	return "", false
}

// execer is satisfied by both *pgxpool.Pool and pgx.Tx, so a session can be
// created inside the register transaction or on its own at login.
type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func createSession(ctx context.Context, db execer, userID string) (token string, expires time.Time, err error) {
	token, hash, err := auth.NewSessionToken()
	if err != nil {
		return "", time.Time{}, err
	}
	expires = time.Now().Add(auth.SessionTTL)
	_, err = db.Exec(ctx,
		`INSERT INTO sessions (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, userID, expires)
	return token, expires, err
}

// Cookie flags:
//   - HttpOnly: page JavaScript can't read it, so an XSS bug can't steal it.
//   - SameSite=Strict: the browser never sends it on requests from other
//     sites (CSRF guard). The app is a single-page app calling its own API,
//     so Strict costs nothing here.
//   - Secure: HTTPS only. Off for local http://localhost, on in production
//     via COOKIE_SECURE=true.
func (s *Server) setSessionCookie(w http.ResponseWriter, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   s.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

func (s *Server) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     auth.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.CookieSecure,
		SameSite: http.SameSiteStrictMode,
	})
}

// Emails are stored lowercased, and looked up with lower(email) so the
// query uses the users_email_lower_key index.
func normalizeEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}

// validEmail accepts a bare address only: mail.ParseAddress alone would also
// accept "Name <a@b.com>".
func validEmail(e string) bool {
	if len(e) < 3 || len(e) > 320 {
		return false
	}
	a, err := mail.ParseAddress(e)
	return err == nil && a.Address == e
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
