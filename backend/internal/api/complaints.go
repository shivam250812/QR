package api

import (
	"errors"
	"log"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// harassmentTypes is a PLACEHOLDER list until the final categories are
// decided. It must match the CHECK on complaints.harassment_types in
// 001_init.sql: changing it needs a new migration that replaces that CHECK.
var harassmentTypes = []string{
	"physical_contact", "sexual_favours", "sexual_remarks", "pornography", "other",
}

var complaintStatuses = []string{
	"submitted", "under_review", "inquiry", "conciliation", "resolved", "closed", "withdrawn",
}

// The complainant may withdraw only while the case is still open.
var withdrawableStatuses = []string{"submitted", "under_review", "inquiry", "conciliation"}

// Follow-up notes are refused once the case is finished.
var noteClosedStatuses = []string{"closed", "withdrawn"}

const (
	maxLocation    = 500
	maxDescription = 10000
	maxShortText   = 200 // respondent name / role
	maxWitnesses   = 2000
	maxNote        = 5000
)

// ---------------------------------------------------------------- response shapes

// complaintSummary is one row in a list.
type complaintSummary struct {
	ID              string    `json:"id"`
	IncidentDate    string    `json:"incident_date"` // YYYY-MM-DD
	Location        string    `json:"location"`
	HarassmentTypes []string  `json:"harassment_types"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type complaintDetail struct {
	complaintSummary
	Description    string  `json:"description"`
	RespondentName *string `json:"respondent_name"`
	RespondentRole *string `json:"respondent_role"`
	Witnesses      *string `json:"witnesses"`
	IsOngoing      bool    `json:"is_ongoing"`
	// FiledAfter3Months is computed, not stored; see filing.go.
	FiledAfter3Months bool `json:"filed_after_3_months"`
}

// complaintEvent is one entry in a complaint's history. ActorName and
// VisibleToUser are only filled in for Handlers (omitempty hides them from Users).
type complaintEvent struct {
	ID            string    `json:"id"`
	Type          string    `json:"type"`
	FromStatus    *string   `json:"from_status"`
	ToStatus      *string   `json:"to_status"`
	Note          *string   `json:"note"`
	ActorRole     string    `json:"actor_role"`
	ActorName     string    `json:"actor_name,omitempty"`
	VisibleToUser *bool     `json:"visible_to_user,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

// to_char gives a fixed YYYY-MM-DD whatever the server's DateStyle setting.
const complaintDetailColumns = `
	c.id, to_char(c.incident_date, 'YYYY-MM-DD'), c.location, c.harassment_types,
	c.status, c.created_at, c.updated_at,
	c.description, c.respondent_name, c.respondent_role, c.witnesses, c.is_ongoing`

func scanComplaintDetail(row pgx.Row, d *complaintDetail, extra ...any) error {
	dest := []any{
		&d.ID, &d.IncidentDate, &d.Location, &d.HarassmentTypes,
		&d.Status, &d.CreatedAt, &d.UpdatedAt,
		&d.Description, &d.RespondentName, &d.RespondentRole, &d.Witnesses, &d.IsOngoing,
	}
	return row.Scan(append(dest, extra...)...)
}

// ---------------------------------------------------------------- validation

type createComplaintRequest struct {
	IncidentDate    string   `json:"incident_date"`
	Location        string   `json:"location"`
	HarassmentTypes []string `json:"harassment_types"`
	Description     string   `json:"description"`
	RespondentName  *string  `json:"respondent_name"`
	RespondentRole  *string  `json:"respondent_role"`
	Witnesses       *string  `json:"witnesses"`
	IsOngoing       bool     `json:"is_ongoing"`
}

type validComplaint struct {
	IncidentDate    time.Time
	Location        string
	HarassmentTypes []string
	Description     string
	RespondentName  *string
	RespondentRole  *string
	Witnesses       *string
	IsOngoing       bool
}

// validateComplaint checks and cleans a new complaint. today is the current
// date in the organisation's time zone; it is a parameter so tests can fix it.
// It returns a message for the user when the input is not acceptable.
func validateComplaint(req createComplaintRequest, today time.Time) (validComplaint, string) {
	var v validComplaint

	d, err := time.Parse(time.DateOnly, strings.TrimSpace(req.IncidentDate))
	if err != nil {
		return v, "Incident date is required, as YYYY-MM-DD."
	}
	if d.After(today) {
		return v, "Incident date can't be in the future."
	}
	v.IncidentDate = d

	v.Location = strings.TrimSpace(req.Location)
	if v.Location == "" || utf8.RuneCountInString(v.Location) > maxLocation {
		return v, "Location is required (up to 500 characters)."
	}

	// Multi-select: at least one, each from the list, duplicates dropped.
	for _, t := range req.HarassmentTypes {
		if !slices.Contains(harassmentTypes, t) {
			return v, "Unknown harassment type: " + t
		}
		if !slices.Contains(v.HarassmentTypes, t) {
			v.HarassmentTypes = append(v.HarassmentTypes, t)
		}
	}
	if len(v.HarassmentTypes) == 0 {
		return v, "Choose at least one harassment type."
	}

	v.Description = strings.TrimSpace(req.Description)
	if v.Description == "" || utf8.RuneCountInString(v.Description) > maxDescription {
		return v, "Description is required (up to 10,000 characters)."
	}

	var msg string
	if v.RespondentName, msg = optionalText(req.RespondentName, maxShortText, "Respondent name"); msg != "" {
		return v, msg
	}
	if v.RespondentRole, msg = optionalText(req.RespondentRole, maxShortText, "Respondent role"); msg != "" {
		return v, msg
	}
	if v.Witnesses, msg = optionalText(req.Witnesses, maxWitnesses, "Witnesses"); msg != "" {
		return v, msg
	}
	v.IsOngoing = req.IsOngoing
	return v, ""
}

// optionalText trims an optional field; blank becomes NULL.
func optionalText(p *string, max int, field string) (*string, string) {
	if p == nil {
		return nil, ""
	}
	t := strings.TrimSpace(*p)
	if t == "" {
		return nil, ""
	}
	if utf8.RuneCountInString(t) > max {
		return nil, field + " is too long."
	}
	return &t, ""
}

// today is the current date in the organisation's time zone. Using the
// server's UTC date would reject "today" for an Indian user between
// midnight and 05:30 IST, when UTC is still on the previous day.
func (s *Server) today() time.Time {
	y, m, d := time.Now().In(s.Location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// isUUID checks the path id's shape before it reaches Postgres, so a
// malformed id is a 404 and not a database error.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return false
			}
		}
	}
	return true
}

const msgComplaintNotFound = "Complaint not found."

// ---------------------------------------------------------------- POST /api/complaints

func (s *Server) createComplaint(w http.ResponseWriter, r *http.Request) {
	var req createComplaintRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	v, msg := validateComplaint(req, s.today())
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	ctx := r.Context()
	u := currentUser(r)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "create complaint begin", err)
		return
	}
	defer tx.Rollback(ctx)

	var d complaintDetail
	err = scanComplaintDetail(tx.QueryRow(ctx, `
		INSERT INTO complaints AS c
		  (user_id, incident_date, location, harassment_types, description,
		   respondent_name, respondent_role, witnesses, is_ongoing)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING `+complaintDetailColumns,
		u.ID, v.IncidentDate, v.Location, v.HarassmentTypes, v.Description,
		v.RespondentName, v.RespondentRole, v.Witnesses, v.IsOngoing), &d)
	if err != nil {
		internalError(w, "insert complaint", err)
		return
	}

	// The history starts with a "created" event, visible to the complainant.
	if _, err := tx.Exec(ctx, `
		INSERT INTO complaint_events (complaint_id, actor_id, type, to_status, visible_to_user)
		VALUES ($1, $2, 'created', 'submitted', TRUE)`, d.ID, u.ID); err != nil {
		internalError(w, "insert created event", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "create complaint commit", err)
		return
	}
	// The warning comes after submitting, by design: a late complaint is
	// accepted, never blocked. The frontend can show the same rule before submit.
	s.setFilingFlag(&d)
	resp := map[string]any{"complaint": d}
	if d.FiledAfter3Months {
		resp["warning"] = msgLateFiling
	}
	writeJSON(w, http.StatusCreated, resp)
}

// ---------------------------------------------------------------- GET /api/complaints

func (s *Server) listMyComplaints(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.Query(r.Context(), `
		SELECT id, to_char(incident_date, 'YYYY-MM-DD'), location, harassment_types,
		       status, created_at, updated_at
		FROM complaints WHERE user_id = $1
		ORDER BY created_at DESC`, currentUser(r).ID)
	if err != nil {
		internalError(w, "list my complaints", err)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (complaintSummary, error) {
		var c complaintSummary
		err := row.Scan(&c.ID, &c.IncidentDate, &c.Location, &c.HarassmentTypes,
			&c.Status, &c.CreatedAt, &c.UpdatedAt)
		return c, err
	})
	if err != nil {
		internalError(w, "scan my complaints", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"complaints": list})
}

// ---------------------------------------------------------------- GET /api/complaints/{id}

// getMyComplaint returns the complaint and the part of its history the
// complainant may see. Internal Handler notes are filtered out in SQL, so
// they never leave the database for this route.
func (s *Server) getMyComplaint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	ctx := r.Context()

	// "AND user_id = $2": another user's complaint gives the same 404 as a
	// missing one, so ids can't be probed.
	var d complaintDetail
	err := scanComplaintDetail(s.DB.QueryRow(ctx,
		`SELECT `+complaintDetailColumns+` FROM complaints c WHERE c.id = $1 AND c.user_id = $2`,
		id, currentUser(r).ID), &d)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	if err != nil {
		internalError(w, "get my complaint", err)
		return
	}

	rows, err := s.DB.Query(ctx, `
		SELECT e.id, e.type, e.from_status, e.to_status, e.note, u.role, e.created_at
		FROM complaint_events e JOIN users u ON u.id = e.actor_id
		WHERE e.complaint_id = $1 AND e.visible_to_user
		ORDER BY e.created_at, e.id`, id)
	if err != nil {
		internalError(w, "my complaint events", err)
		return
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (complaintEvent, error) {
		var e complaintEvent
		err := row.Scan(&e.ID, &e.Type, &e.FromStatus, &e.ToStatus, &e.Note, &e.ActorRole, &e.CreatedAt)
		return e, err
	})
	if err != nil {
		internalError(w, "scan my complaint events", err)
		return
	}
	s.setFilingFlag(&d)
	resp := map[string]any{"complaint": d, "events": events}
	if d.FiledAfter3Months {
		resp["warning"] = msgLateFiling
	}
	writeJSON(w, http.StatusOK, resp)
}

// ---------------------------------------------------------------- POST /api/complaints/{id}/notes

type noteRequest struct {
	Note string `json:"note"`
}

func (s *Server) addMyComplaintNote(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	var req noteRequest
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
	u := currentUser(r)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "add note begin", err)
		return
	}
	defer tx.Rollback(ctx)

	// FOR UPDATE: a withdraw running at the same moment waits, so a note can't
	// slip in after the status check has passed but the case was withdrawn.
	status, ok := s.lockMyComplaint(w, r, tx, id, u.ID)
	if !ok {
		return
	}
	if slices.Contains(noteClosedStatuses, status) {
		writeError(w, http.StatusConflict, "This complaint is "+status+", so notes can't be added.")
		return
	}

	var e complaintEvent
	err = tx.QueryRow(ctx, `
		INSERT INTO complaint_events (complaint_id, actor_id, type, note, visible_to_user)
		VALUES ($1, $2, 'note', $3, TRUE)
		RETURNING id, type, from_status, to_status, note, created_at`,
		id, u.ID, note,
	).Scan(&e.ID, &e.Type, &e.FromStatus, &e.ToStatus, &e.Note, &e.CreatedAt)
	if err != nil {
		internalError(w, "insert note", err)
		return
	}
	e.ActorRole = u.Role

	// Bump updated_at (via the trigger) so the case rises in the Handlers' list.
	if _, err := tx.Exec(ctx, `UPDATE complaints SET updated_at = now() WHERE id = $1`, id); err != nil {
		internalError(w, "touch complaint", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "add note commit", err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

// ---------------------------------------------------------------- POST /api/complaints/{id}/withdraw

type withdrawRequest struct {
	Reason *string `json:"reason"` // optional
}

func (s *Server) withdrawMyComplaint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	var req withdrawRequest
	if err := decodeJSON(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	reason, msg := optionalText(req.Reason, maxNote, "Reason")
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}

	ctx := r.Context()
	u := currentUser(r)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		internalError(w, "withdraw begin", err)
		return
	}
	defer tx.Rollback(ctx)

	status, ok := s.lockMyComplaint(w, r, tx, id, u.ID)
	if !ok {
		return
	}
	if status == "withdrawn" {
		writeError(w, http.StatusConflict, "This complaint has already been withdrawn.")
		return
	}
	if !slices.Contains(withdrawableStatuses, status) {
		writeError(w, http.StatusConflict, "This complaint is "+status+" and can no longer be withdrawn.")
		return
	}

	if _, err := tx.Exec(ctx, `UPDATE complaints SET status = 'withdrawn' WHERE id = $1`, id); err != nil {
		internalError(w, "withdraw update", err)
		return
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO complaint_events (complaint_id, actor_id, type, from_status, to_status, note, visible_to_user)
		VALUES ($1, $2, 'status_change', $3, 'withdrawn', $4, TRUE)`,
		id, u.ID, status, reason); err != nil {
		internalError(w, "withdraw event", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalError(w, "withdraw commit", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": "withdrawn"})
}

// lockMyComplaint locks the user's own complaint row for the rest of the
// transaction and returns its status. On failure it has already written
// the response (404 for missing or someone else's) and returns ok=false.
func (s *Server) lockMyComplaint(w http.ResponseWriter, r *http.Request, tx pgx.Tx, id, userID string) (string, bool) {
	var status string
	err := tx.QueryRow(r.Context(),
		`SELECT status FROM complaints WHERE id = $1 AND user_id = $2 FOR UPDATE`, id, userID,
	).Scan(&status)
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

func internalError(w http.ResponseWriter, where string, err error) {
	log.Printf("%s: %v", where, err)
	writeError(w, http.StatusInternalServerError, "internal error")
}
