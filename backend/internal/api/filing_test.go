package api

import (
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestFilingDeadline(t *testing.T) {
	cases := map[string]string{
		"2026-01-15": "2026-04-15", // ordinary
		"2026-11-30": "2027-02-28", // Feb has no 30th: clamp, don't overflow to 2 Mar
		"2027-11-30": "2028-02-29", // leap year
		"2026-05-31": "2026-08-31", // Aug has a 31st
		"2026-03-31": "2026-06-30", // June has no 31st
		"2026-10-15": "2027-01-15", // crosses the year
	}
	for incident, want := range cases {
		if got := filingDeadline(day(incident)).Format(time.DateOnly); got != want {
			t.Errorf("filingDeadline(%s) = %s, want %s", incident, got, want)
		}
	}
}

func TestFiledAfter3Months(t *testing.T) {
	cases := []struct {
		name              string
		incident, filedOn string
		ongoing, want     bool
	}{
		{"well within", "2026-12-01", "2026-12-19", false, false},
		{"on the deadline day is on time", "2026-09-19", "2026-12-19", false, false},
		{"one day after is late", "2026-09-18", "2026-12-19", false, true},
		{"month-end clamp: 28 Feb on time", "2026-11-30", "2027-02-28", false, false},
		{"month-end clamp: 1 Mar late", "2026-11-30", "2027-03-01", false, true},
		{"ongoing is never late", "2025-01-01", "2026-12-19", true, false},
		{"same day", "2026-12-19", "2026-12-19", false, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := filedAfter3Months(day(c.incident), day(c.filedOn), c.ongoing); got != c.want {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

// The filing date is the date in the organisation's time zone: 20:00 UTC
// on 18 Dec is already 19 Dec in India.
func TestDateInUsesOrgTimeZone(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	s := &Server{Location: ist}
	got := s.dateIn(time.Date(2026, 12, 18, 20, 0, 0, 0, time.UTC))
	if got.Format(time.DateOnly) != "2026-12-19" {
		t.Errorf("dateIn = %s, want 2026-12-19", got.Format(time.DateOnly))
	}
}

func TestSetFilingFlag(t *testing.T) {
	ist, _ := time.LoadLocation("Asia/Kolkata")
	s := &Server{Location: ist}
	d := complaintDetail{IsOngoing: false}
	d.IncidentDate = "2026-01-05"
	d.CreatedAt = time.Date(2026, 12, 19, 6, 0, 0, 0, time.UTC)
	s.setFilingFlag(&d)
	if !d.FiledAfter3Months {
		t.Error("old, not ongoing: want late")
	}
	d.IsOngoing = true
	s.setFilingFlag(&d)
	if d.FiledAfter3Months {
		t.Error("ongoing: want not late")
	}
}
