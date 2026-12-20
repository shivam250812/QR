import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api } from '../../api.js'
import { STATUS_LABELS, formatDay, formatInstant, harassmentLabel } from '../../complaints.js'
import { ErrorBox } from '../../components/Form.jsx'
import StatusBadge from '../../components/StatusBadge.jsx'

const PAGE_SIZE = 20

// Every complaint, newest activity first. Filter and page live in the URL
// (?status=inquiry&page=2), so Back from a complaint returns to the same view.
export default function Complaints() {
  const [params, setParams] = useSearchParams()
  const status = params.get('status') ?? ''
  const page = Math.max(1, Number(params.get('page')) || 1)

  const [data, setData] = useState(null) // { complaints, total }
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    const q = new URLSearchParams({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE })
    if (status) q.set('status', status)
    api(`/handler/complaints?${q}`)
      .then((d) => { if (!cancelled) { setData(d); setError('') } })
      .catch((err) => !cancelled && setError(err.message))
    return () => {
      cancelled = true
    }
  }, [status, page])

  function update(next) {
    const p = new URLSearchParams()
    if (next.status) p.set('status', next.status)
    if (next.page > 1) p.set('page', next.page)
    setParams(p)
    window.scrollTo(0, 0)
  }

  const total = data?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const first = total === 0 ? 0 : (page - 1) * PAGE_SIZE + 1
  const last = Math.min(page * PAGE_SIZE, total)

  return (
    <>
      <div className="title-row">
        <h1>Complaints</h1>
        <div className="field inline-field">
          <label htmlFor="status">Status</label>
          <select id="status" value={status} onChange={(e) => update({ status: e.target.value, page: 1 })}>
            <option value="">All statuses</option>
            {Object.entries(STATUS_LABELS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
          </select>
        </div>
      </div>

      <ErrorBox error={error} />
      {!data && !error && <p className="muted">Loading…</p>}
      {data && total === 0 && (
        <p className="muted">{status ? `No complaints with status “${STATUS_LABELS[status]}”.` : 'No complaints yet.'}</p>
      )}
      {data && total > 0 && data.complaints.length === 0 && (
        <p className="muted">This page is empty. <button className="btn-link" onClick={() => update({ status, page: 1 })}>Go to the first page</button></p>
      )}

      <ul className="list">
        {data?.complaints.map((c) => (
          <li key={c.id}>
            <Link className="card row-card link-card" to={`/handler/complaints/${c.id}`}>
              <div className="grow">
                <strong>{c.complainant_name}</strong>
                <div>{c.harassment_types.map(harassmentLabel).join(', ')}</div>
                <div className="muted small">
                  Incident {formatDay(c.incident_date)} · filed {formatInstant(c.created_at)}
                </div>
                <div className="muted small">Last update {formatInstant(c.updated_at)}</div>
              </div>
              <StatusBadge status={c.status} />
            </Link>
          </li>
        ))}
      </ul>

      {total > 0 && (
        <nav className="pager" aria-label="Pages">
          <button className="btn btn-secondary" disabled={page <= 1}
            onClick={() => update({ status, page: page - 1 })}>← Previous</button>
          <span className="muted small">{first}–{last} of {total}</span>
          <button className="btn btn-secondary" disabled={page >= pages}
            onClick={() => update({ status, page: page + 1 })}>Next →</button>
        </nav>
      )}
    </>
  )
}
