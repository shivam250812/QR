package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func validReq() createComplaintRequest {
	return createComplaintRequest{
		IncidentDate:    "2026-12-01",
		Location:        "  3rd floor pantry ",
		HarassmentTypes: []string{"sexual_remarks"},
		Description:     " What happened ",
	}
}

func TestValidateComplaint(t *testing.T) {
	today := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	s := func(v string) *string { return &v }

	cases := []struct {
		name    string
		edit    func(*createComplaintRequest)
		wantMsg string // "" = valid
	}{
		{"valid, optional fields absent", func(r *createComplaintRequest) {}, ""},
		{"today is allowed", func(r *createComplaintRequest) { r.IncidentDate = "2026-12-19" }, ""},
		{"tomorrow is future", func(r *createComplaintRequest) { r.IncidentDate = "2026-12-20" }, "future"},
		{"missing date", func(r *createComplaintRequest) { r.IncidentDate = "" }, "Incident date is required"},
		{"wrong date format", func(r *createComplaintRequest) { r.IncidentDate = "19/12/2026" }, "Incident date is required"},
		{"impossible date", func(r *createComplaintRequest) { r.IncidentDate = "2026-02-30" }, "Incident date is required"},
		{"blank location", func(r *createComplaintRequest) { r.Location = "   " }, "Location"},
		{"no types", func(r *createComplaintRequest) { r.HarassmentTypes = nil }, "at least one"},
		{"unknown type", func(r *createComplaintRequest) { r.HarassmentTypes = []string{"other", "made_up"} }, "Unknown harassment type"},
		{"blank description", func(r *createComplaintRequest) { r.Description = " " }, "Description"},
		{"too long description", func(r *createComplaintRequest) { r.Description = strings.Repeat("x", 10001) }, "Description"},
		{"respondent too long", func(r *createComplaintRequest) { r.RespondentName = s(strings.Repeat("x", 201)) }, "Respondent name"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := validReq()
			c.edit(&req)
			_, msg := validateComplaint(req, today)
			if c.wantMsg == "" && msg != "" {
				t.Fatalf("want valid, got %q", msg)
			}
			if c.wantMsg != "" && !strings.Contains(msg, c.wantMsg) {
				t.Fatalf("want message containing %q, got %q", c.wantMsg, msg)
			}
		})
	}
}

func TestValidateComplaintCleansInput(t *testing.T) {
	today := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	blank, name := "   ", "  A. Person "
	req := validReq()
	req.HarassmentTypes = []string{"other", "sexual_remarks", "other"}
	req.Witnesses = &blank
	req.RespondentName = &name

	v, msg := validateComplaint(req, today)
	if msg != "" {
		t.Fatal(msg)
	}
	if len(v.HarassmentTypes) != 2 {
		t.Errorf("duplicates not removed: %v", v.HarassmentTypes)
	}
	if v.Witnesses != nil {
		t.Error("blank optional field should become NULL")
	}
	if *v.RespondentName != "A. Person" || v.Location != "3rd floor pantry" {
		t.Error("text not trimmed")
	}
}

func TestToday(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	s := &Server{Location: ist}
	// Can't fix time.Now here; just check it matches the IST calendar date.
	y, m, d := time.Now().In(ist).Date()
	if got := s.today(); got.Year() != y || got.Month() != m || got.Day() != d {
		t.Errorf("today() = %v, want %d-%02d-%02d", got, y, m, d)
	}
}

func TestIsUUID(t *testing.T) {
	for in, want := range map[string]bool{
		"4a616015-bc5e-4433-898a-36b23faf4e7d": true,
		"4A616015-BC5E-4433-898A-36B23FAF4E7D": true,
		"4a616015bc5e4433898a36b23faf4e7d":     false,
		"4a616015-bc5e-4433-898a-36b23faf4e7g": false,
		"1":                                    false,
		"' OR 1=1 --":                          false,
	} {
		if isUUID(in) != want {
			t.Errorf("isUUID(%q) != %v", in, want)
		}
	}
}

func TestAllowRolesBlocksMustChangePassword(t *testing.T) {
	ok := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }
	h := allowRoles([]string{"handler"}, ok)
	r := withUser(httptest.NewRequest("GET", "/", nil), &CurrentUser{Role: "handler", MustChangePassword: true})
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("status = %d, want 403", w.Code)
	}
}
