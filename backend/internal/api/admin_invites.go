package api

// Admin endpoints for QR invites. The token is stored as-is (see
// 001_init.sql), so an Admin can show and reprint a poster's QR at any time.
// The frontend builds the join link from the token and draws the QR.

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shivamjogdand/ungender/backend/internal/auth"
)

type adminInvite struct {
	ID        string     `json:"id"`
	Token     string     `json:"token"`
	Label     *string    `json:"label"`
	CreatedBy string     `json:"created_by"` // the Admin's name
	ExpiresAt *time.Time `json:"expires_at"`
	MaxUses   *int       `json:"max_uses"`
	UseCount  int        `json:"use_count"`
	RevokedAt *time.Time `json:"revoked_at"`
	CreatedAt time.Time  `json:"created_at"`
	// State sums up the above: active, expired, used_up or revoked.
	State string `json:"state"`
}

const (
	msgInviteNotFound = "Invite not found."
	maxInviteUses     = 100_000

	// The CASE uses the same rules as inviteUsable in auth.go, in the order
	// an Admin cares about: revoked beats expired beats used up.
	adminInviteColumns = `
		i.id, i.token, i.label, a.name, i.expires_at, i.max_uses, i.use_count,
		i.revoked_at, i.created_at,
		CASE
		  WHEN i.revoked_at IS NOT NULL                           THEN 'revoked'
		  WHEN i.expires_at IS NOT NULL AND i.expires_at <= now() THEN 'expired'
		  WHEN i.max_uses IS NOT NULL AND i.use_count >= i.max_uses THEN 'used_up'
		  ELSE 'active'
		END`

	adminListInvitesSQL = `
		SELECT ` + adminInviteColumns + `
		FROM invite_tokens i JOIN users a ON a.id = i.created_by
		ORDER BY i.created_at DESC, i.id`

	adminCreateInviteSQL = `
		WITH i AS (
		  INSERT INTO invite_tokens (token, label, created_by, expires_at, max_uses)
		  VALUES ($1, $2, $3, $4, $5)
		  RETURNING *
		)
		SELECT ` + adminInviteColumns + ` FROM i JOIN users a ON a.id = i.created_by`

	adminRevokeInviteSQL = `
		UPDATE invite_tokens SET revoked_at = now()
		WHERE id = $1 AND revoked_at IS NULL
		RETURNING id`

	adminInviteExistsSQL = `SELECT EXISTS (SELECT 1 FROM invite_tokens WHERE id = $1)`
)

func scanAdminInvite(row pgx.Row, v *adminInvite) error {
	return row.Scan(&v.ID, &v.Token, &v.Label, &v.CreatedBy, &v.ExpiresAt, &v.MaxUses,
		&v.UseCount, &v.RevokedAt, &v.CreatedAt, &v.State)
}

// ---------------------------------------------------------------- GET /api/admin/invites

func (s *Server) adminListInvites(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), adminListInvitesSQL)
	if err != nil {
		internalError(w, "admin list invites", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (adminInvite, error) {
		var v adminInvite
		err := scanAdminInvite(row, &v)
		return v, err
	})
	if err != nil {
		internalError(w, "admin scan invites", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invites": list})
}

// ---------------------------------------------------------------- POST /api/admin/invites

type createInviteRequest struct {
	Label     *string    `json:"label"`      // e.g. "Pune office poster"
	ExpiresAt *time.Time `json:"expires_at"` // RFC 3339; null = never
	MaxUses   *int       `json:"max_uses"`   // null = unlimited
}

// validateInvite checks a new invite's settings. now is a parameter so tests
// can fix it.
func validateInvite(req createInviteRequest, now time.Time) (label *string, msg string) {
	label, msg = optionalText(req.Label, 100, "Label")
	if msg != "" {
		return nil, msg
	}
	if req.ExpiresAt != nil && !req.ExpiresAt.After(now) {
		return nil, "Expiry must be in the future."
	}
	if req.MaxUses != nil && (*req.MaxUses < 1 || *req.MaxUses > maxInviteUses) {
		return nil, "Maximum uses must be from 1 to 100,000 (or empty for unlimited)."
	}
	return label, ""
}

func (s *Server) adminCreateInvite(w http.ResponseWriter, r *http.Request) {
	var req createInviteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	label, msg := validateInvite(req, time.Now())
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	token, err := auth.RandomToken(32)
	if err != nil {
		internalError(w, "invite token", err)
		return
	}
	var v adminInvite
	err = scanAdminInvite(s.DB.QueryRow(r.Context(), adminCreateInviteSQL,
		token, label, currentUser(r).ID, req.ExpiresAt, req.MaxUses), &v)
	if err != nil {
		internalError(w, "admin create invite", err)
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

// ---------------------------------------------------------------- POST /api/admin/invites/{id}/revoke

// adminRevokeInvite stops an invite working at once: the next GET check or
// registration with it fails. Revoking can't be undone; make a new invite.
func (s *Server) adminRevokeInvite(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgInviteNotFound)
		return
	}
	ctx := r.Context()
	var got string
	err := s.DB.QueryRow(ctx, adminRevokeInviteSQL, id).Scan(&got)
	if errors.Is(err, pgx.ErrNoRows) {
		var exists bool
		if err := s.DB.QueryRow(ctx, adminInviteExistsSQL, id).Scan(&exists); err != nil {
			internalError(w, "invite exists", err)
			return
		}
		if exists {
			writeError(w, http.StatusConflict, "This invite is already revoked.")
		} else {
			writeError(w, http.StatusNotFound, msgInviteNotFound)
		}
		return
	}
	if err != nil {
		internalError(w, "revoke invite", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "state": "revoked"})
}

// adminQueries lists every query the Admin side runs, for the privacy guard test.
var adminQueries = []string{
	adminListAccountsSQL, adminCreateHandlerSQL, adminSetActiveSQL, adminResetPasswordSQL,
	adminDeleteSessionsSQL, adminListInvitesSQL, adminCreateInviteSQL, adminRevokeInviteSQL,
	adminInviteExistsSQL,
}
