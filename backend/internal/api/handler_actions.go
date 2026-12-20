package api

import (
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// handlerTransitions lists the status changes a Handler may make. Anything
// not listed is refused. Notes on the choices:
//   - "withdrawn" is never a target: only the complainant can withdraw.
//   - nothing moves back to "submitted".
//   - conciliation -> inquiry: under Sec 10 of the PoSH Act, if conciliation
//     fails (or its terms are broken) the Internal Committee proceeds to inquiry.
//   - "closed" and "withdrawn" are final.
var handlerTransitions = map[string][]string{
	"submitted":    {"under_review", "closed"},
	"under_review": {"inquiry", "conciliation", "resolved", "closed"},
	"inquiry":      {"conciliation", "resolved", "closed"},
	"conciliation": {"inquiry", "resolved", "closed"},
	"resolved":     {"closed"},
}

// allowedNext lists the statuses a complaint may move to from its current
// one. Never nil, so the JSON is [] rather than null.
func allowedNext(from string) []string {
	return append([]string{}, handlerTransitions[from]...)
}

func canTransition(from, to string) bool {
	return slices.Contains(handlerTransitions[from], to)
}

// ---------------------------------------------------------------- POST /api/handler/complaints/{id}/status

type statusChangeRequest struct {
	// FromStatus is the status the Handler saw on screen. If another Handler
	// changed it in the meantime the request is refused (409), so nobody
	// acts on a stale page without knowing.
	FromStatus string  `json:"from_status"`
	ToStatus   string  `json:"to_status"`
	Note       *string `json:"note"` // optional; shown to the complainant
}

// handlerChangeStatus moves a complaint to a new status. The event is always
// visible to the complainant: they have a right to know where their case
// stands. So the optional note is visible too; internal reasoning goes in a
// separate internal note.
func (s *Server) handlerChangeStatus(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	var req statusChangeRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	note, msg := validateStatusChange(req)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	ctx := r.Context()
	u := currentUser(r)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "status begin", err)
		return
	}
	defer tx.Rollback(ctx)

	// The row lock makes two Handlers changing the same case take turns;
	// the second one then sees the first one's status below.
	current, ok := lockComplaint(w, r, tx, id)
	if !ok {
		return
	}
	if current != req.FromStatus {
		writeError(w, http.StatusConflict,
			"This complaint is now "+current+" (it was changed by someone else). Reload and try again.")
		return
	}
	if !canTransition(current, req.ToStatus) {
		writeError(w, http.StatusConflict, "A complaint can't move from "+current+" to "+req.ToStatus+".")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE complaints SET status = $1 WHERE id = $2`, req.ToStatus, id); err != nil {
		internalError(w, "status update", err)
		return
	}
	e, err := insertEvent(r, tx, id, u, "status_change", &current, &req.ToStatus, note, true)
	if err != nil {
		internalError(w, "status event", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "status commit", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": req.ToStatus, "event": e})
}

const msgConciliationNote = "Record that the complainant requested conciliation " +
	"(Section 10 of the PoSH Act allows it only at their request)."

// validateStatusChange checks the request body on its own, before any
// database work. It returns the cleaned note and, if the request is not
// acceptable, a message for the Handler.
func validateStatusChange(req statusChangeRequest) (note *string, msg string) {
	if !slices.Contains(complaintStatuses, req.FromStatus) || !slices.Contains(complaintStatuses, req.ToStatus) {
		return nil, "from_status and to_status must be valid statuses."
	}
	note, msg = optionalText(req.Note, maxNote, "Note")
	if msg != "" {
		return nil, msg
	}
	// Conciliation happens only if the complainant asks for it (Sec 10).
	// The app can't verify that, so the Handler must put it on the record.
	// The note is part of the status change, so the complainant sees it too.
	if req.ToStatus == "conciliation" && note == nil {
		return nil, msgConciliationNote
	}
	return note, ""
}

// ---------------------------------------------------------------- POST /api/handler/complaints/{id}/notes

type handlerNoteRequest struct {
	Note string `json:"note"`
	// VisibleToUser defaults to false: a Handler note is internal unless the
	// Handler deliberately chooses to show it to the complainant. A mistake in
	// the safe direction only hides a note; the other way would leak one.
	VisibleToUser bool `json:"visible_to_user"`
}

// handlerAddNote adds a note in any status, including closed and withdrawn
// cases: the record may still need updating after a case ends.
func (s *Server) handlerAddNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	var req handlerNoteRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	note := strings.TrimSpace(req.Note)
	if note == "" || utf8.RuneCountInString(note) > maxNote {
		writeError(w, http.StatusBadRequest, "Note is required (up to 5,000 characters).")
		return
	}

	ctx := r.Context()
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "handler note begin", err)
		return
	}
	defer tx.Rollback(ctx)

	if _, ok := lockComplaint(w, r, tx, id); !ok {
		return
	}
	e, err := insertEvent(r, tx, id, currentUser(r), "note", nil, nil, &note, req.VisibleToUser)
	if err != nil {
		internalError(w, "handler note insert", err)
		return
	}
	// Bump updated_at so the case's activity shows in the Handlers' list.
	if _, err := tx.Exec(ctx, `UPDATE complaints SET updated_at = now() WHERE id = $1`, id); err != nil {
		internalError(w, "handler note touch", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "handler note commit", err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

// ---------------------------------------------------------------- helpers

// lockComplaint locks any complaint row (Handlers aren't limited to their
// own) and returns its status. On failure it has written the response.
func lockComplaint(w http.ResponseWriter, r *http.Request, tx pgx.Tx, id string) (string, bool) {
	var status string
	err := tx.QueryRow(r.Context(),
		`SELECT status FROM complaints WHERE id = $1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return "", false
	}
	if err != nil {
		internalError(w, "lock complaint", err)
		return "", false
	}
	return status, true
}

// insertEvent writes one history entry and returns it in the Handler view's shape.
func insertEvent(r *http.Request, tx pgx.Tx, complaintID string, actor *CurrentUser,
	typ string, from, to, note *string, visible bool) (complaintEvent, error) {
	e := complaintEvent{
		Type: typ, FromStatus: from, ToStatus: to, Note: note,
		ActorRole: actor.Role, ActorName: actor.Name, VisibleToUser: &visible,
	}
	var created time.Time
	err := tx.QueryRow(r.Context(), `
		INSERT INTO complaint_events
		  (complaint_id, actor_id, type, from_status, to_status, note, visible_to_user)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, created_at`,
		complaintID, actor.ID, typ, from, to, note, visible,
	).Scan(&e.ID, &created)
	e.CreatedAt = created
	return e, err
}
