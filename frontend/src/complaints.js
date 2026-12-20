// Labels and date rules shared by the complaint pages.

// Keys must match the backend list and the DB CHECK (complaints.go,
// 001_init.sql). Wording follows the PoSH Act, Section 2(n).
// PLACEHOLDER until the final list is decided.
export const HARASSMENT_TYPES = [
  { key: 'physical_contact', label: 'Physical contact or advances' },
  { key: 'sexual_favours', label: 'A demand or request for sexual favours' },
  { key: 'sexual_remarks', label: 'Sexually coloured remarks' },
  { key: 'pornography', label: 'Being shown pornography' },
  { key: 'other', label: 'Other unwelcome conduct of a sexual nature' },
]
export const harassmentLabel = (key) =>
  HARASSMENT_TYPES.find((t) => t.key === key)?.label ?? key

export const STATUS_LABELS = {
  submitted: 'Submitted',
  under_review: 'Under review',
  inquiry: 'Inquiry',
  conciliation: 'Conciliation',
  resolved: 'Resolved',
  closed: 'Closed',
  withdrawn: 'Withdrawn',
}
// Same lists as the backend: withdrawableStatuses / noteClosedStatuses.
export const WITHDRAWABLE = ['submitted', 'under_review', 'inquiry', 'conciliation']
export const NOTES_CLOSED = ['closed', 'withdrawn']

// ---- dates ----------------------------------------------------------------
// YYYY-MM-DD strings are calendar dates, not instants: never pass them to
// new Date(str), which reads them as UTC midnight and can show the day before.

function parseDay(ymd) {
  const [y, m, d] = ymd.split('-').map(Number)
  return { y, m, d }
}

export function todayYMD() {
  const t = new Date()
  const pad = (n) => String(n).padStart(2, '0')
  return `${t.getFullYear()}-${pad(t.getMonth() + 1)}-${pad(t.getDate())}`
}

export function formatDay(ymd) {
  const { y, m, d } = parseDay(ymd)
  return new Date(y, m - 1, d).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' })
}

export function formatInstant(iso) {
  return new Date(iso).toLocaleString(undefined, {
    day: 'numeric', month: 'short', year: 'numeric', hour: 'numeric', minute: '2-digit',
  })
}

// Mirrors filingDeadline in backend/internal/api/filing.go: same day three
// months later, moved back to the month's last day if that day doesn't exist.
function filingDeadline(ymd) {
  const { y, m, d } = parseDay(ymd)
  const lastDay = new Date(y, m - 1 + 4, 0).getDate() // day 0 = last day of month m+3
  return new Date(y, m - 1 + 3, Math.min(d, lastDay))
}

// The early warning shown on the form. Only a hint: the server makes the
// real decision when the complaint is filed and sends its own warning.
export function looksLate(incidentYMD, ongoing) {
  if (ongoing || !/^\d{4}-\d{2}-\d{2}$/.test(incidentYMD)) return false
  const { y, m, d } = parseDay(todayYMD())
  return new Date(y, m - 1, d) > filingDeadline(incidentYMD)
}
