package api

// Anonymous messenger: the Handler side.
//
// Anonymity rules, enforced in three layers:
//  1. Response structs: handlerConversation and handlerMessage have no field
//     for the User's id, name, email or department, and no exact time.
//  2. SQL: no query here reads conversations.user_id or joins the users
//     table for the conversation's owner. The only users join is on
//     messages.sender_handler_id, to show which Handler wrote a reply.
//  3. Tests (handler_conversations_test.go) fail if either of the above is broken.
//
// Times are coarsened to a calendar day inside SQL, in the organisation's time
// zone, so exact times never leave the database on these routes. Otherwise a
// Handler could match "new account at 10:02" with "new conversation at 10:03".

import (
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---------------------------------------------------------------- Handler response shapes

type handlerConversation struct {
	ID             string `json:"id"`
	Pseudonym      string `json:"pseudonym"`
	Status         string `json:"status"`
	LastSeq        int64  `json:"last_seq"`
	StartedOn      string `json:"started_on"`       // YYYY-MM-DD, org time zone
	LastActivityOn string `json:"last_activity_on"` // YYYY-MM-DD, org time zone
	// AwaitingReply: the last message is from the reporter.
	AwaitingReply bool `json:"awaiting_reply"`
}

type handlerMessage struct {
	Seq        int64   `json:"seq"`
	SenderRole string  `json:"sender_role"`  // "user" (the reporter) or "handler"
	SenderName *string `json:"handler_name"` // which Handler replied; null for the reporter
	Body       string  `json:"body"`
	SentOn     string  `json:"sent_on"` // YYYY-MM-DD, org time zone
}

// ---------------------------------------------------------------- SQL
//
// Kept as named constants so the test can check every one of them.
// $tz is the organisation's IANA time zone name, e.g. "Asia/Kolkata".

const (
	hConvColumns = `
		c.id, c.pseudonym, c.status, c.last_seq,
		to_char((c.created_at       AT TIME ZONE $1)::date, 'YYYY-MM-DD'),
		to_char((c.last_activity_at AT TIME ZONE $1)::date, 'YYYY-MM-DD'),
		COALESCE((SELECT m.sender_role = 'user' FROM messages m
		          WHERE m.conversation_id = c.id AND m.seq = c.last_seq), FALSE) AS awaiting_reply`

	hListConversationsSQL = `SELECT ` + hConvColumns + `
		FROM conversations c
		WHERE ($2 = '' OR c.status = $2)
		ORDER BY awaiting_reply DESC, c.last_activity_at DESC, c.id
		LIMIT $3 OFFSET $4`

	hGetConversationSQL = `SELECT ` + hConvColumns + `
		FROM conversations c WHERE c.id = $2`

	// The users join is for the replying Handler only (sender_handler_id),
	// never for the conversation's owner.
	hMessagesSQL = `
		SELECT m.seq, m.sender_role, h.name, m.body,
		       to_char((m.created_at AT TIME ZONE $1)::date, 'YYYY-MM-DD')
		FROM messages m
		LEFT JOIN users h ON h.id = m.sender_handler_id
		WHERE m.conversation_id = $2 AND m.seq > $3
		ORDER BY m.seq LIMIT $4`

	hClaimSeqSQL = `
		UPDATE conversations SET last_seq = last_seq + 1, last_activity_at = now()
		WHERE id = $1 AND status = 'open'
		RETURNING last_seq`

	hCloseSQL = `
		UPDATE conversations SET status = 'closed'
		WHERE id = $1 AND status = 'open'
		RETURNING id`

	hStatusSQL = `SELECT status FROM conversations WHERE id = $1`
)

// handlerConversationSQL lists every query the Handler side runs, for the test.
var handlerConversationSQL = []string{
	hListConversationsSQL, hGetConversationSQL, hMessagesSQL, hClaimSeqSQL, hCloseSQL, hStatusSQL,
}

func scanHandlerConversation(row pgx.CollectableRow) (handlerConversation, error) {
	var c handlerConversation
	err := row.Scan(&c.ID, &c.Pseudonym, &c.Status, &c.LastSeq,
		&c.StartedOn, &c.LastActivityOn, &c.AwaitingReply)
	return c, err
}

// ---------------------------------------------------------------- GET /api/handler/conversations?status=&limit=&offset=

func (s *Server) handlerListConversations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status := q.Get("status")
	if status != "" && status != "open" && status != "closed" {
		writeError(w, http.StatusBadRequest, "status must be open or closed.")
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
	rows, err := s.DB.Query(r.Context(), hListConversationsSQL, s.Location.String(), status, limit, offset)
	if err != nil {
		internalError(w, "handler list conversations", err)
		return
	}
	list, err := pgx.CollectRows(rows, scanHandlerConversation)
	if err != nil {
		internalError(w, "handler scan conversations", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": list, "limit": limit, "offset": offset})
}

// ---------------------------------------------------------------- GET /api/handler/conversations/{id}/messages?after_seq=N

func (s *Server) handlerGetMessages(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	after, ok := afterSeq(r)
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	if !ok {
		writeError(w, http.StatusBadRequest, "after_seq must be a number, 0 or more.")
		return
	}
	ctx := r.Context()
	tz := s.Location.String()

	rows, err := s.DB.Query(ctx, hGetConversationSQL, tz, id)
	if err != nil {
		internalError(w, "handler get conversation", err)
		return
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanHandlerConversation)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	if err != nil {
		internalError(w, "handler scan conversation", err)
		return
	}

	rows, err = s.DB.Query(ctx, hMessagesSQL, tz, id, after, pollPageSize+1)
	if err != nil {
		internalError(w, "handler get messages", err)
		return
	}
	msgs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (handlerMessage, error) {
		var m handlerMessage
		err := row.Scan(&m.Seq, &m.SenderRole, &m.SenderName, &m.Body, &m.SentOn)
		return m, err
	})
	if err != nil {
		internalError(w, "handler scan messages", err)
		return
	}
	hasMore := len(msgs) > pollPageSize
	if hasMore {
		msgs = msgs[:pollPageSize]
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": msgs, "has_more": hasMore})
}

// ---------------------------------------------------------------- POST /api/handler/conversations/{id}/messages

func (s *Server) handlerReply(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	var req messageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body, problem := cleanMessage(req.Body, msgEmptyMessage)
	if problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}

	ctx := r.Context()
	u := currentUser(r)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "reply begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var seq int64
	err = tx.QueryRow(ctx, hClaimSeqSQL, id).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		s.conversationNotOpen(w, r, id)
		return
	}
	if err != nil {
		internalError(w, "reply claim seq", err)
		return
	}
	created, err := insertMessage(ctx, tx, id, seq, "handler", &u.ID, body)
	if err != nil {
		internalError(w, "reply insert", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "reply commit", err)
		return
	}
	writeJSON(w, http.StatusCreated, handlerMessage{
		Seq: seq, SenderRole: "handler", SenderName: &u.Name, Body: body,
		SentOn: s.dateIn(created).Format(time.DateOnly), // coarse, like every Handler view
	})
}

// ---------------------------------------------------------------- POST /api/handler/conversations/{id}/close

// handlerClose ends a conversation: neither side can send after this. The
// User's next poll returns status "closed"; they can start a new conversation.
func (s *Server) handlerClose(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	var closedID string
	err := s.DB.QueryRow(r.Context(), hCloseSQL, id).Scan(&closedID)
	if errors.Is(err, pgx.ErrNoRows) {
		s.conversationNotOpen(w, r, id)
		return
	}
	if err != nil {
		internalError(w, "close conversation", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "closed"})
}

// conversationNotOpen explains why a write found no open conversation:
// 404 if it doesn't exist, 409 if it is already closed.
func (s *Server) conversationNotOpen(w http.ResponseWriter, r *http.Request, id string) {
	var status string
	err := s.DB.QueryRow(r.Context(), hStatusSQL, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	if err != nil {
		internalError(w, "conversation status", err)
		return
	}
	writeError(w, http.StatusConflict, "This conversation is already closed.")
}
