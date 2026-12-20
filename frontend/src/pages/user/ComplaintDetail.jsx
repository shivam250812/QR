import { useCallback, useEffect, useState } from 'react'
import { Link, useLocation, useParams } from 'react-router'
import { api } from '../../api.js'
import {
  NOTES_CLOSED, STATUS_LABELS, WITHDRAWABLE, formatDay, formatInstant, harassmentLabel,
} from '../../complaints.js'
import { ErrorBox, TextArea } from '../../components/Form.jsx'
import StatusBadge from '../../components/StatusBadge.jsx'

// React Router reuses this page when only :id changes; the key makes a
// different complaint start fresh (messages, seq position, forms) instead of
// mixing with the previous one.
export default function ComplaintDetail() {
  const { id } = useParams()
  return <ComplaintDetailView key={id} id={id} />
}

function ComplaintDetailView({ id }) {
  const location = useLocation()
  const [data, setData] = useState(null) // { complaint, events, warning? }
  const [loadError, setLoadError] = useState('')

  const load = useCallback(() => {
    return api(`/complaints/${id}`)
      .then(setData)
      .catch((err) => setLoadError(err.message))
  }, [id])

  useEffect(() => {
    load()
  }, [load])

  if (loadError) {
    return (
      <>
        <p><Link to="/me/complaints">← My complaints</Link></p>
        <ErrorBox error={loadError} />
      </>
    )
  }
  if (!data) return <p className="muted">Loading…</p>

  const c = data.complaint
  const canNote = !NOTES_CLOSED.includes(c.status)
  const canWithdraw = WITHDRAWABLE.includes(c.status)

  return (
    <>
      <p><Link to="/me/complaints">← My complaints</Link></p>

      {location.state?.justFiled && (
        <p className="success" role="status">
          Your complaint has been submitted. A Case Handler will review it.
        </p>
      )}

      <div className="title-row">
        <h1>Complaint</h1>
        <StatusBadge status={c.status} />
      </div>

      {data.warning && <p className="notice">{data.warning}</p>}

      <section className="card">
        <dl className="details">
          <dt>Incident date</dt>
          <dd>{formatDay(c.incident_date)}{c.is_ongoing && ' · still happening'}</dd>
          <dt>Where</dt>
          <dd>{c.location}</dd>
          <dt>What happened</dt>
          <dd>{c.harassment_types.map(harassmentLabel).join(', ')}</dd>
          <dt>Description</dt>
          <dd className="prewrap">{c.description}</dd>
          {c.respondent_name && (<><dt>Person involved</dt>
            <dd>{c.respondent_name}{c.respondent_role && ` (${c.respondent_role})`}</dd></>)}
          {!c.respondent_name && c.respondent_role && (<><dt>Person involved</dt><dd>{c.respondent_role}</dd></>)}
          {c.witnesses && (<><dt>Witnesses</dt><dd className="prewrap">{c.witnesses}</dd></>)}
          <dt>Submitted</dt>
          <dd>{formatInstant(c.created_at)}</dd>
        </dl>
      </section>

      <h2>Timeline</h2>
      <ol className="timeline">
        {data.events.map((e) => <TimelineItem key={e.id} event={e} />)}
      </ol>

      {canNote ? (
        <AddNote id={id} onAdded={load} />
      ) : (
        <p className="muted">This complaint is {STATUS_LABELS[c.status].toLowerCase()}, so notes can't be added.</p>
      )}

      {canWithdraw && <Withdraw id={id} onDone={load} />}
    </>
  )
}

// The API only sends events marked visible to the complainant;
// internal Handler notes never reach this page.
function TimelineItem({ event: e }) {
  const who = e.actor_role === 'user' ? 'You' : 'Case Handler'
  let title
  if (e.type === 'created') title = 'You submitted the complaint'
  else if (e.type === 'status_change' && e.to_status === 'withdrawn') title = `${who} withdrew the complaint`
  else if (e.type === 'status_change') title = `Status changed to ${STATUS_LABELS[e.to_status] ?? e.to_status}`
  else title = e.actor_role === 'user' ? 'You added a note' : 'Case Handler added a note'

  return (
    <li>
      <div className="small muted">{formatInstant(e.created_at)}</div>
      <strong>{title}</strong>
      {e.note && <p className="prewrap event-note">{e.note}</p>}
    </li>
  )
}

function AddNote({ id, onAdded }) {
  const [note, setNote] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await api(`/complaints/${id}/notes`, { method: 'POST', body: { note } })
      setNote('')
      await onAdded()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card" onSubmit={handleSubmit} noValidate>
      <TextArea id="note" label="Add a note" rows={3} limit={5000}
        hint="Something new to add, or a reply to the Case Handler. They'll see it on the timeline."
        value={note} onChange={(e) => setNote(e.target.value)} />
      <ErrorBox error={error} />
      <button className="btn" disabled={busy || !note.trim()}>{busy ? 'Adding…' : 'Add note'}</button>
    </form>
  )
}

function Withdraw({ id, onDone }) {
  const [open, setOpen] = useState(false)
  const [reason, setReason] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function handleSubmit(e) {
    e.preventDefault()
    if (!window.confirm('Withdraw this complaint? This can\'t be undone.')) return
    setError('')
    setBusy(true)
    try {
      await api(`/complaints/${id}/withdraw`, { method: 'POST', body: { reason: reason.trim() || null } })
      await onDone()
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  if (!open) {
    return (
      <p>
        <button className="btn-link danger-link" onClick={() => setOpen(true)}>Withdraw this complaint</button>
      </p>
    )
  }
  return (
    <form className="card danger-card" onSubmit={handleSubmit} noValidate>
      <h2>Withdraw this complaint</h2>
      <p className="muted">
        The Case Handlers will stop working on it. You can't reopen it, but you can raise a new
        complaint later.
      </p>
      <TextArea id="reason" label="Reason (optional)" rows={2} limit={5000}
        value={reason} onChange={(e) => setReason(e.target.value)} />
      <ErrorBox error={error} />
      <div className="actions">
        <button className="btn btn-danger" disabled={busy}>{busy ? 'Withdrawing…' : 'Withdraw'}</button>
        <button type="button" className="btn-link" onClick={() => setOpen(false)}>Cancel</button>
      </div>
    </form>
  )
}
