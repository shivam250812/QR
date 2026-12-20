import { useEffect, useState } from 'react'
import { Link } from 'react-router'
import { api } from '../../api.js'
import { formatDay, formatInstant, harassmentLabel } from '../../complaints.js'
import { ErrorBox } from '../../components/Form.jsx'
import StatusBadge from '../../components/StatusBadge.jsx'

export default function MyComplaints() {
  const [list, setList] = useState(null)
  const [error, setError] = useState('')

  useEffect(() => {
    api('/complaints')
      .then((d) => setList(d.complaints))
      .catch((err) => setError(err.message))
  }, [])

  return (
    <>
      <div className="title-row">
        <h1>My complaints</h1>
        <Link className="btn" to="/me/complaints/new">Raise a complaint</Link>
      </div>
      <ErrorBox error={error} />
      {list === null && !error && <p className="muted">Loading…</p>}
      {list?.length === 0 && <p className="muted">You haven't raised any complaints.</p>}
      <ul className="list">
        {list?.map((c) => (
          <li key={c.id}>
            <Link className="card row-card link-card" to={`/me/complaints/${c.id}`}>
              <div className="grow">
                <strong>{c.harassment_types.map(harassmentLabel).join(', ')}</strong>
                <div className="muted small">
                  Incident {formatDay(c.incident_date)} · {c.location}
                </div>
                <div className="muted small">Last update {formatInstant(c.updated_at)}</div>
              </div>
              <StatusBadge status={c.status} />
            </Link>
          </li>
        ))}
      </ul>
    </>
  )
}
