package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5"
)

// Handler-side complaint endpoints. Handlers see every complaint and its
// full history, including internal notes and who wrote each entry.
// Complaints are identified records (a PoSH inquiry needs a known
// complainant), so exact times are shown here; the coarse-time rule only
// applies to the anonymous messenger.

type handlerComplaintSummary struct {
	complaintSummary
	ComplainantName string `json:"complainant_name"`
}

type person struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Email      string  `json:"email,omitempty"`
	Department *string `json:"department,omitempty"`
}

const (
	defaultPageSize = 50
	maxPageSize     = 200
)

// ---------------------------------------------------------------- GET /api/handler/complaints?status=&limit=&offset=

func (s *Server) handlerListComplaints(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()

	status := q.Get("status") // empty = all statuses
	if status != "" && !slices.Contains(complaintStatuses, status) {
		writeError(w, http.StatusBadRequest, "Unknown status: "+status)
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

	// ($1 = '' OR status = $1) keeps one query for both "all" and "one status".
	// Most recently active first, so new notes from complainants surface.
	rows, err := s.DB.Query(r.Context(), `
		SELECT c.id, to_char(c.incident_date, 'YYYY-MM-DD'), c.location, c.harassment_types,
		       c.status, c.created_at, c.updated_at, u.name,
		       count(*) OVER () AS total
		FROM complaints c JOIN users u ON u.id = c.user_id
		WHERE ($1 = '' OR c.status = $1)
		ORDER BY c.updated_at DESC, c.id
		LIMIT $2 OFFSET $3`, status, limit, offset)
	if err != nil {
		internalError(w, "handler list complaints", err)
		return
	}
	total := 0
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (handlerComplaintSummary, error) {
		var c handlerComplaintSummary
		err := row.Scan(&c.ID, &c.IncidentDate, &c.Location, &c.HarassmentTypes,
			&c.Status, &c.CreatedAt, &c.UpdatedAt, &c.ComplainantName, &total)
		return c, err
	})
	if err != nil {
		internalError(w, "handler scan complaints", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"complaints": list, "total": total, "limit": limit, "offset": offset,
	})
}

// ---------------------------------------------------------------- GET /api/handler/complaints/{id}

func (s *Server) handlerGetComplaint(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !isUUID(id) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	ctx := r.Context()

	var (
		d           complaintDetail
		complainant person
		assignedID  *string
		assignedNm  *string
	)
	err := scanComplaintDetail(s.DB.QueryRow(ctx, `
		SELECT `+complaintDetailColumns+`,
		       u.id, u.name, u.email, u.department, h.id, h.name
		FROM complaints c
		JOIN users u ON u.id = c.user_id
		LEFT JOIN users h ON h.id = c.assigned_handler_id
		WHERE c.id = $1`, id), &d,
		&complainant.ID, &complainant.Name, &complainant.Email, &complainant.Department,
		&assignedID, &assignedNm)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, msgComplaintNotFound)
		return
	}
	if err != nil {
		internalError(w, "handler get complaint", err)
		return
	}
	var assigned *person
	if assignedID != nil {
		assigned = &person{ID: *assignedID, Name: *assignedNm}
	}

	rows, err := s.DB.Query(ctx, `
		SELECT e.id, e.type, e.from_status, e.to_status, e.note,
		       u.role, u.name, e.visible_to_user, e.created_at
		FROM complaint_events e JOIN users u ON u.id = e.actor_id
		WHERE e.complaint_id = $1
		ORDER BY e.created_at, e.id`, id)
	if err != nil {
		internalError(w, "handler complaint events", err)
		return
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (complaintEvent, error) {
		var e complaintEvent
		var visible bool
		err := row.Scan(&e.ID, &e.Type, &e.FromStatus, &e.ToStatus, &e.Note,
			&e.ActorRole, &e.ActorName, &visible, &e.CreatedAt)
		e.VisibleToUser = &visible
		return e, err
	})
	if err != nil {
		internalError(w, "handler scan events", err)
		return
	}

	// complaint.filed_after_3_months flags a late filing for the Handler
	// (see filing.go); it never refuses a complaint.
	s.setFilingFlag(&d)
	writeJSON(w, http.StatusOK, map[string]any{
		"complaint":        d,
		"complainant":      complainant,
		"assigned_handler": assigned,
		"events":           events,
		// The only statuses this complaint may move to next, from the same
		// table handlerChangeStatus enforces, so the UI never offers a move
		// the API would refuse. Empty for closed and withdrawn.
		"allowed_statuses": allowedNext(d.Status),
	})
}

// intParam parses an optional query integer within [min, max].
func intParam(s string, def, min, max int) (int, bool) {
	if s == "" {
		return def, true
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < min || n > max {
		return 0, false
	}
	return n, true
}
