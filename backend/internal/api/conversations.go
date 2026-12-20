package api

// Anonymous messenger: the User side, plus helpers shared with the Handler side.
//
// Delivery is by polling: GET .../messages?after_seq=N returns messages with
// seq > N. seq is per conversation and assigned under a row lock (see
// 002_messaging_seq.sql), so polling can't miss or repeat a message.
// Clients should poll about every 4 s while the chat is on screen.
//
// Anonymity: conversations.user_id exists only so a User can reach their own
// conversations. Handler routes (handler_conversations.go) never read it.

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const (
	maxMessage = 4000 // matches the CHECK on messages.body
	// pollPageSize caps one poll's reply; has_more tells the client to poll
	// again at once (e.g. after being offline for a while).
	pollPageSize = 200
	// pseudonymAttempts: 16.7 million possible pseudonyms, so a clash is
	// rare and five in a row means something is badly wrong.
	pseudonymAttempts = 5

	msgConversationNotFound = "Conversation not found."
	msgConversationClosed   = "This conversation has been closed. You can start a new one."
)

var errPseudonymExhausted = errors.New("could not find a free pseudonym")

// ---------------------------------------------------------------- pseudonyms

// newPseudonym returns e.g. "Reporter #6F2A9C": 3 random bytes from
// crypto/rand. It is made fresh for every conversation, so one person's
// conversations can't be linked by name.
func newPseudonym() (string, error) {
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return fmt.Sprintf("Reporter #%X", b), nil
}

// createConversation inserts a conversation with a fresh pseudonym, trying
// again on the rare clash. ON CONFLICT DO NOTHING (not catching a unique
// violation) matters here: an error would abort the whole transaction,
// while DO NOTHING just returns no row and the loop can try again.
// gen is a parameter so tests can force clashes.
func createConversation(ctx context.Context, tx pgx.Tx, userID string, gen func() (string, error)) (userConversation, error) {
	c := userConversation{Status: "open", LastSeq: 1}
	for range pseudonymAttempts {
		p, err := gen()
		if err != nil {
			return c, err
		}
		err = tx.QueryRow(ctx, `
			INSERT INTO conversations (user_id, pseudonym, last_seq)
			VALUES ($1, $2, 1)
			ON CONFLICT (pseudonym) DO NOTHING
			RETURNING id, created_at, last_activity_at`, userID, p,
		).Scan(&c.ID, &c.CreatedAt, &c.LastActivityAt)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // pseudonym taken: try another
		}
		if err != nil {
			return c, err
		}
		c.Pseudonym = p
		return c, nil
	}
	return c, errPseudonymExhausted
}

// ---------------------------------------------------------------- shared helpers

const (
	msgEmptyMessage      = "Message can't be empty."
	msgEmptyFirstMessage = "Write a first message to start the conversation."
)

// cleanMessage trims surrounding whitespace and checks the length. It returns
// the cleaned body, or a message saying what is wrong: emptyMsg when there is
// nothing to send (callers word it for their screen), or how far over the
// limit it is, counted in characters as the user sees them, not bytes.
func cleanMessage(body, emptyMsg string) (clean, problem string) {
	b := strings.TrimSpace(body)
	if b == "" {
		return "", emptyMsg
	}
	if n := utf8.RuneCountInString(b); n > maxMessage {
		return "", fmt.Sprintf("Message is too long (%d characters). The limit is 4,000.", n)
	}
	return b, ""
}

// afterSeq reads the ?after_seq= polling cursor (default 0 = from the start).
func afterSeq(r *http.Request) (int64, bool) {
	s := r.URL.Query().Get("after_seq")
	if s == "" {
		return 0, true
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return n, err == nil && n >= 0
}

// insertMessage writes a message with a seq already claimed by
// "UPDATE conversations SET last_seq = last_seq + 1 ... RETURNING last_seq"
// in the same transaction. handlerID is nil for the User's messages.
func insertMessage(ctx context.Context, tx pgx.Tx, convID string, seq int64,
	senderRole string, handlerID *string, body string) (time.Time, error) {
	var created time.Time
	err := tx.QueryRow(ctx, `
		INSERT INTO messages (conversation_id, seq, sender_role, sender_handler_id, body)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING created_at`, convID, seq, senderRole, handlerID, body,
	).Scan(&created)
	return created, err
}

// ---------------------------------------------------------------- User response shapes
//
// The User sees exact times: these are their own conversations.

type userConversation struct {
	ID             string    `json:"id"`
	Pseudonym      string    `json:"pseudonym"` // how Handlers see them
	Status         string    `json:"status"`
	LastSeq        int64     `json:"last_seq"`
	CreatedAt      time.Time `json:"created_at"`
	LastActivityAt time.Time `json:"last_activity_at"`
}

// userMessage shows the sender's role only: the User is not told which
// Handler wrote, the same as on complaints.
type userMessage struct {
	Seq        int64     `json:"seq"`
	SenderRole string    `json:"sender_role"` // "user" or "handler"
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

type messageRequest struct {
	Body string `json:"body"`
}

// ---------------------------------------------------------------- POST /api/conversations

// startConversation creates a conversation together with its first message,
// in one transaction, so an empty conversation can never exist.
func (s *Server) startConversation(w http.ResponseWriter, r *http.Request) {
	var req messageRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	body, problem := cleanMessage(req.Body, msgEmptyFirstMessage)
	if problem != "" {
		writeError(w, http.StatusBadRequest, problem)
		return
	}

	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "start conversation begin", err)
		return
	}
	defer tx.Rollback(ctx)

	c, err := createConversation(ctx, tx, currentUser(r).ID, newPseudonym)
	if err != nil {
		internalError(w, "create conversation", err)
		return
	}
	created, err := insertMessage(ctx, tx, c.ID, 1, "user", nil, body)
	if err != nil {
		internalError(w, "first message", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "start conversation commit", err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"conversation": c,
		"messages":     []userMessage{{Seq: 1, SenderRole: "user", Body: body, CreatedAt: created}},
	})
}

// ---------------------------------------------------------------- GET /api/conversations

func (s *Server) listMyConversations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT id, pseudonym, status, last_seq, created_at, last_activity_at
		FROM conversations WHERE user_id = $1
		ORDER BY last_activity_at DESC, id`, currentUser(r).ID)
	if err != nil {
		internalError(w, "list my conversations", err)
		return
	}
	list, err := pgx.CollectRows(rows, scanUserConversation)
	if err != nil {
		internalError(w, "scan my conversations", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversations": list})
}

func scanUserConversation(row pgx.CollectableRow) (userConversation, error) {
	var c userConversation
	err := row.Scan(&c.ID, &c.Pseudonym, &c.Status, &c.LastSeq, &c.CreatedAt, &c.LastActivityAt)
	return c, err
}

// ---------------------------------------------------------------- GET /api/conversations/{id}/messages?after_seq=N

// getMyMessages is the polling endpoint. It returns the conversation too, so
// a polling client also learns when a Handler closes it.
func (s *Server) getMyMessages(w http.ResponseWriter, r *http.Request) {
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

	// "AND user_id = $2": someone else's conversation is a plain 404.
	rows, err := s.DB.Query(ctx, `
		SELECT id, pseudonym, status, last_seq, created_at, last_activity_at
		FROM conversations WHERE id = $1 AND user_id = $2`, id, currentUser(r).ID)
	if err != nil {
		internalError(w, "get my conversation", err)
		return
	}
	c, err := pgx.CollectExactlyOneRow(rows, scanUserConversation)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgConversationNotFound)
		return
	}
	if err != nil {
		internalError(w, "scan my conversation", err)
		return
	}

	// LIMIT n+1: one extra row tells us whether there is more after this page.
	rows, err = s.DB.Query(ctx, `
		SELECT seq, sender_role, body, created_at
		FROM messages WHERE conversation_id = $1 AND seq > $2
		ORDER BY seq LIMIT $3`, id, after, pollPageSize+1)
	if err != nil {
		internalError(w, "get my messages", err)
		return
	}
	msgs, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (userMessage, error) {
		var m userMessage
		err := row.Scan(&m.Seq, &m.SenderRole, &m.Body, &m.CreatedAt)
		return m, err
	})
	if err != nil {
		internalError(w, "scan my messages", err)
		return
	}
	hasMore := len(msgs) > pollPageSize
	if hasMore {
		msgs = msgs[:pollPageSize]
	}
	writeJSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": msgs, "has_more": hasMore})
}

// ---------------------------------------------------------------- POST /api/conversations/{id}/messages

func (s *Server) sendMyMessage(w http.ResponseWriter, r *http.Request) {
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
		internalError(w, "send begin", err)
		return
	}
	defer tx.Rollback(ctx)

	// One statement claims the next seq AND checks ownership and open status.
	// Its row lock makes concurrent senders take turns, so seq commits in order.
	var seq int64
	err = tx.QueryRow(ctx, `
		UPDATE conversations SET last_seq = last_seq + 1, last_activity_at = now()
		WHERE id = $1 AND user_id = $2 AND status = 'open'
		RETURNING last_seq`, id, u.ID).Scan(&seq)
	if errors.Is(err, pgx.ErrNoRows) {
		// Not sent: say why. Missing or someone else's is 404; closed is 409.
		var exists bool
		_ = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM conversations WHERE id = $1 AND user_id = $2)`,
			id, u.ID).Scan(&exists)
		if exists {
			writeError(w, http.StatusConflict, msgConversationClosed)
		} else {
			writeError(w, http.StatusNotFound, msgConversationNotFound)
		}
		return
	}
	if err != nil {
		internalError(w, "claim seq", err)
		return
	}
	created, err := insertMessage(ctx, tx, id, seq, "user", nil, body)
	if err != nil {
		internalError(w, "insert message", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "send commit", err)
		return
	}
	writeJSON(w, http.StatusCreated, userMessage{Seq: seq, SenderRole: "user", Body: body, CreatedAt: created})
}
