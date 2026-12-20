package api

import (
	"context"
	"errors"
	"log"
	"net/http"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/shivamjogdand/ungender/backend/internal/auth"
)

// CurrentUser is the logged-in user, put in the request context by requireAuth.
type CurrentUser struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	Email              string `json:"email"`
	Role               string `json:"role"`
	MustChangePassword bool   `json:"must_change_password"`
}

type ctxKey struct{}

// currentUser returns the user set by requireAuth. Only call it in handlers
// wrapped by requireAuth or requireRole.
func currentUser(r *http.Request) *CurrentUser {
	u, _ := r.Context().Value(ctxKey{}).(*CurrentUser)
	return u
}

func withUser(r *http.Request, u *CurrentUser) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
}

// lookupSession returns the user for the request's session cookie, or nil if
// there is no valid session. The query checks expiry and is_active every time,
// so deactivating a user locks them out at once, even mid-session.
func (s *Server) lookupSession(r *http.Request) (*CurrentUser, error) {
	c, err := r.Cookie(auth.CookieName)
	if err != nil || c.Value == "" {
		return nil, nil
	}
	var u CurrentUser
	err = s.DB.QueryRow(r.Context(), `
		SELECT u.id, u.name, u.email, u.role, u.must_change_password
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.is_active`,
		auth.HashSessionToken(c.Value),
	).Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.MustChangePassword)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// requireAuth lets the request through only with a valid session: 401 otherwise.
func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.lookupSession(r)
		if err != nil {
			log.Printf("session lookup: %v", err)
			writeError(w, http.StatusInternalServerError, "internal error")
			return
		}
		if u == nil {
			s.clearSessionCookie(w)
			writeError(w, http.StatusUnauthorized, "please log in")
			return
		}
		next(w, withUser(r, u))
	}
}

// requireRole = requireAuth + a role check: 401 if not logged in, 403 if
// logged in with the wrong role. The role always comes from the database
// row, never from anything the client sends.
//
// It also blocks accounts that must change their password (Handlers created
// with a temporary one): they can reach only the requireAuth routes
// (/api/me, change password, logout) until they do.
func (s *Server) requireRole(roles ...string) func(http.HandlerFunc) http.HandlerFunc {
	return func(next http.HandlerFunc) http.HandlerFunc {
		return s.requireAuth(allowRoles(roles, next))
	}
}

// allowRoles is the role check alone, split out so it can be unit-tested
// without a database.
func allowRoles(roles []string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u := currentUser(r)
		if u == nil || !slices.Contains(roles, u.Role) {
			writeError(w, http.StatusForbidden, "you don't have access to this")
			return
		}
		if u.MustChangePassword {
			writeError(w, http.StatusForbidden, "please change your password first")
			return
		}
		next(w, r)
	}
}
