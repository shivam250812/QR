// Package api holds the HTTP routes and handlers.
package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	DB *pgxpool.Pool
	// CookieSecure sets the Secure flag on the session cookie (HTTPS only).
	CookieSecure bool
	// Location is the organisation's time zone, for date rules.
	Location *time.Location
}

// Routes uses Go 1.22+ ServeMux patterns ("GET /path"), so no router library is needed.
//
// Access levels:
//   - public:            no wrapper
//   - any logged-in:     s.requireAuth(h)
//   - specific roles:    s.requireRole("admin")(h), s.requireRole("handler")(h), ...
func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", s.health)

	// Auth (public)
	mux.HandleFunc("GET /api/invites/{token}", s.checkInvite)
	mux.HandleFunc("POST /api/register", s.register)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)

	// Any logged-in user
	mux.HandleFunc("GET /api/me", s.requireAuth(s.me))
	mux.HandleFunc("POST /api/me/password", s.requireAuth(s.changePassword))

	// User: own complaints only
	asUser := s.requireRole("user")
	mux.HandleFunc("POST /api/complaints", asUser(s.createComplaint))
	mux.HandleFunc("GET /api/complaints", asUser(s.listMyComplaints))
	mux.HandleFunc("GET /api/complaints/{id}", asUser(s.getMyComplaint))
	mux.HandleFunc("POST /api/complaints/{id}/notes", asUser(s.addMyComplaintNote))
	mux.HandleFunc("POST /api/complaints/{id}/withdraw", asUser(s.withdrawMyComplaint))

	// Handler: every complaint, full history. A separate /api/handler prefix
	// so the two views never share a route and can't be confused.
	asHandler := s.requireRole("handler")
	mux.HandleFunc("GET /api/handler/complaints", asHandler(s.handlerListComplaints))
	mux.HandleFunc("GET /api/handler/complaints/{id}", asHandler(s.handlerGetComplaint))
	mux.HandleFunc("POST /api/handler/complaints/{id}/status", asHandler(s.handlerChangeStatus))
	mux.HandleFunc("POST /api/handler/complaints/{id}/notes", asHandler(s.handlerAddNote))

	// Anonymous messenger, User side: own conversations only
	mux.HandleFunc("POST /api/conversations", asUser(s.startConversation))
	mux.HandleFunc("GET /api/conversations", asUser(s.listMyConversations))
	mux.HandleFunc("GET /api/conversations/{id}/messages", asUser(s.getMyMessages))
	mux.HandleFunc("POST /api/conversations/{id}/messages", asUser(s.sendMyMessage))

	// Anonymous messenger, Handler side: pseudonyms and day-level dates only
	mux.HandleFunc("GET /api/handler/conversations", asHandler(s.handlerListConversations))
	mux.HandleFunc("GET /api/handler/conversations/{id}/messages", asHandler(s.handlerGetMessages))
	mux.HandleFunc("POST /api/handler/conversations/{id}/messages", asHandler(s.handlerReply))
	mux.HandleFunc("POST /api/handler/conversations/{id}/close", asHandler(s.handlerClose))

	// Admin: people and invites only, never complaints or conversations.
	// Account actions work on User and Handler accounts, never Admin ones.
	asAdmin := s.requireRole("admin")
	mux.HandleFunc("GET /api/admin/handlers", asAdmin(s.adminListHandlers))
	mux.HandleFunc("POST /api/admin/handlers", asAdmin(s.adminCreateHandler))
	mux.HandleFunc("GET /api/admin/users", asAdmin(s.adminListUsers))
	mux.HandleFunc("POST /api/admin/accounts/{id}/deactivate", asAdmin(s.adminDeactivate))
	mux.HandleFunc("POST /api/admin/accounts/{id}/reactivate", asAdmin(s.adminReactivate))
	mux.HandleFunc("POST /api/admin/accounts/{id}/reset-password", asAdmin(s.adminResetPassword))
	mux.HandleFunc("GET /api/admin/invites", asAdmin(s.adminListInvites))
	mux.HandleFunc("POST /api/admin/invites", asAdmin(s.adminCreateInvite))
	mux.HandleFunc("POST /api/admin/invites/{id}/revoke", asAdmin(s.adminRevokeInvite))

	return mux
}

// health reports whether the API can serve requests. The API needs the
// database for every real request, so if the database is unreachable the
// service as a whole is unavailable: the body's "status" must agree with the
// 503, not just the "db" field.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := s.DB.Ping(ctx); err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable", "db": "unreachable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "ok"})
}
