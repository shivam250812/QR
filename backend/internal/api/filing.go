package api

import "time"

// The 3-month filing window, Sec 9 of the PoSH Act 2013:
//   - a complaint is due within 3 months of the incident;
//   - for a series of incidents, within 3 months of the LAST one;
//   - the Internal Committee may extend this by up to 3 more months, for
//     reasons recorded in writing.
//
// The app never refuses a late complaint (the IC decides on extensions);
// it only flags it, so the complainant is told and the Handler can see it.

const msgLateFiling = "This complaint was filed more than 3 months after the incident. " +
	"It has still been submitted. The Internal Committee can accept it if " +
	"circumstances prevented you from filing earlier (PoSH Act, Section 9). " +
	"Adding a note about why it was filed later may help."

// filingDeadline is the last day to file: the same day 3 calendar months
// later, moved back to the month's last day when that day doesn't exist.
// time.AddDate(0, 3, 0) would overflow instead: 30 Nov + 3 months gives
// 2 Mar, not 28 Feb.
func filingDeadline(incident time.Time) time.Time {
	y, m, d := incident.Date()
	firstOfTarget := time.Date(y, m+3, 1, 0, 0, 0, 0, time.UTC)
	lastDay := firstOfTarget.AddDate(0, 1, -1).Day()
	if d > lastDay {
		d = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), d, 0, 0, 0, 0, time.UTC)
}

// filedAfter3Months compares calendar dates, not timestamps: filing on the
// deadline day itself is on time, whatever the hour.
//
// An ongoing case is never late: the last incident in the series is still
// happening, so the window hasn't started running out.
func filedAfter3Months(incident, filedOn time.Time, ongoing bool) bool {
	if ongoing {
		return false
	}
	return filedOn.After(filingDeadline(incident))
}

// dateIn returns t's calendar date in the organisation's time zone, as a
// UTC-midnight time so it compares cleanly with dates parsed from YYYY-MM-DD.
func (s *Server) dateIn(t time.Time) time.Time {
	y, m, d := t.In(s.Location).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// setFilingFlag fills in FiledAfter3Months on a complaint read from the database.
func (s *Server) setFilingFlag(d *complaintDetail) {
	incident, err := time.Parse(time.DateOnly, d.IncidentDate)
	if err != nil {
		return // can't happen: the date comes from to_char(..., 'YYYY-MM-DD')
	}
	d.FiledAfter3Months = filedAfter3Months(incident, s.dateIn(d.CreatedAt), d.IsOngoing)
}
