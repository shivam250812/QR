import { STATUS_LABELS } from '../complaints.js'

export default function StatusBadge({ status }) {
  return <span className={`badge status-${status}`}>{STATUS_LABELS[status] ?? status}</span>
}
