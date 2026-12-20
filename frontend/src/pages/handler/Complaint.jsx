import { useCallback, useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import { api } from '../../api.js'
import { STATUS_LABELS, formatDay, formatInstant, harassmentLabel } from '../../complaints.js'
import { ErrorBox, TextArea } from '../../components/Form.jsx'
import StatusBadge from '../../components/StatusBadge.jsx'

const label = (s) => STATUS_LABELS[s] ?? s

// One complaint, everything the Handler may see: who filed it, every field,
// the full timeline including internal notes.
// React Router reuses this page when only :id changes; the key makes a
// different complaint start fresh (messages, seq position, forms) instead of
// mixing with the previous one.
export default function Complaint() {
  const { id } = useParams()
  return <ComplaintView key={id} id={id} />
}

function ComplaintView({ id }) {
  const [data, setData] = useState(null) // { complaint, complainant, assigned_handler, events, allowed_statuses }
  const [loadError, setLoadError] = useState('')
  // Shown after a reload caused by someone else's change (HTTP 409).
  const [conflict, setConflict] = useState('')

  const load = useCallback(
    () => api(`/handler/complaints/${id}`).then(setData).catch((err) => setLoadError(err.message)),
    [id],
  )
  useEffect(() => {
    load()
  }, [load])

  if (loadError) {
    return (
      <>
        <p><Link to="/handler/complaints">← Complaints</Link></p>
        <ErrorBox error={loadError} />
      </>
    )
  }
  if (!data) return <p className="muted">Loading…</p>

  const c = data.complaint
  const who = data.complainant

  return (
    <>
      <p><Link to="/handler/complaints">← Complaints</Link></p>
      <div className="title-row">
        <h1>Complaint from {who.name}</h1>
        <StatusBadge status={c.status} />
      </div>

      {c.filed_after_3_months && (
        <div className="late-flag" role="note">
          <strong>Filed late.</strong> This complaint was filed more than 3 months after the
          incident and it isn't marked as ongoing. Under Section 9 of the PoSH Act the
          Internal Committee may still accept it if circumstances prevented earlier filing;
          record the reason for accepting or declining it.
        </div>
      )}

      {conflict && <p className="notice" role="alert">{conflict}</p>}

      <section className="card">
        <h2>Complainant</h2>
        <dl className="details">
          <dt>Name</dt><dd>{who.name}</dd>
          <dt>Email</dt><dd>{who.email}</dd>
          <dt>Department</dt><dd>{who.department || <span className="muted">Not given</span>}</dd>
          {data.assigned_handler && (<><dt>Assigned to</dt><dd>{data.assigned_handler.name}</dd></>)}
        </dl>
      </section>

      <section className="card">
        <h2>Complaint</h2>
        <dl className="details">
          <dt>Incident date</dt>
          <dd>{formatDay(c.incident_date)}{c.is_ongoing && ' · still happening'}</dd>
          <dt>Filed</dt>
          <dd>
            {formatInstant(c.created_at)}
            {c.filed_after_3_months && <span className="badge badge-late">Late</span>}
          </dd>
          <dt>Where</dt><dd>{c.location}</dd>
          <dt>Type</dt><dd>{c.harassment_types.map(harassmentLabel).join(', ')}</dd>
          <dt>Description</dt><dd className="prewrap">{c.description}</dd>
          <dt>Respondent</dt>
          <dd>
            {c.respondent_name || c.respondent_role
              ? [c.respondent_name, c.respondent_role && `(${c.respondent_role})`].filter(Boolean).join(' ')
              : <span className="muted">Not given</span>}
          </dd>
          <dt>Witnesses</dt>
          <dd className="prewrap">{c.witnesses || <span className="muted">Not given</span>}</dd>
          <dt>Last update</dt><dd>{formatInstant(c.updated_at)}</dd>
        </dl>
      </section>

      <ChangeStatus
        id={id}
        current={c.status}
        allowed={data.allowed_statuses}
        onDone={() => { setConflict(''); return load() }}
        onConflict={async () => {
          // The API's 409 text says "reload and try again"; we've already
          // reloaded, so say what happened instead.
          const fresh = await api(`/handler/complaints/${id}`).catch(() => null)
          if (fresh) setData(fresh)
          setConflict(
            'This complaint was changed by someone else while you were working' +
            (fresh ? `. It is now ${label(fresh.complaint.status)}.` : '.') +
            ' The page has been refreshed and your note kept. Check the timeline, then try again.')
        }}
      />

      <h2>Timeline</h2>
      <ol className="timeline">
        {data.events.map((e) => <TimelineItem key={e.id} event={e} />)}
      </ol>

      <AddNote id={id} onAdded={load} />
    </>
  )
}

function TimelineItem({ event: e }) {
  const internal = e.visible_to_user === false
  const actor = e.actor_role === 'user' ? `${e.actor_name} (complainant)` : e.actor_name
  let title
  if (e.type === 'created') title = 'Complaint filed'
  else if (e.type === 'status_change') title = `${label(e.from_status)} → ${label(e.to_status)}`
  else title = 'Note'

  return (
    <li className={internal ? 'internal' : ''}>
      <div className="small muted">{formatInstant(e.created_at)} · {actor}</div>
      <strong>{title}</strong>{' '}
      {internal
        ? <span className="badge badge-internal">Internal · complainant can't see</span>
        : e.actor_role !== 'user' && <span className="badge badge-visible">Visible to complainant</span>}
      {e.note && <p className="prewrap event-note">{e.note}</p>}
    </li>
  )
}

function ChangeStatus({ id, current, allowed, onDone, onConflict }) {
  const [picked, setPicked] = useState('')
  const [note, setNote] = useState('')
  // After a reload the old choice may no longer be allowed; the typed note
  // is kept so a 409 never throws away the Handler's writing.
  const to = allowed.includes(picked) ? picked : ''
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (allowed.length === 0) {
    return <p className="muted">This complaint is {label(current).toLowerCase()}; its status can't change any more.</p>
  }

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await api(`/handler/complaints/${id}/status`, {
        method: 'POST',
        // from_status: the status we were looking at. If someone changed it
        // since, the API answers 409 instead of overwriting their change.
        body: { from_status: current, to_status: to, note: note.trim() || null },
      })
      setPicked('')
      setNote('')
      setBusy(false)
      await onDone()
    } catch (err) {
      setBusy(false)
      if (err.status === 409) {
        await onConflict()
      } else {
        setError(err.message)
      }
    }
  }

  const conciliation = to === 'conciliation'
  return (
    <form className="card" onSubmit={handleSubmit} noValidate>
      <h2>Change status</h2>
      <div className="field">
        <label htmlFor="to">Move from {label(current)} to</label>
        <select id="to" value={to} onChange={(e) => { setPicked(e.target.value); setError('') }}>
          <option value="" disabled>Choose…</option>
          {allowed.map((s) => <option key={s} value={s}>{label(s)}</option>)}
        </select>
      </div>
      <TextArea id="status-note" rows={3} limit={5000}
        label={conciliation ? 'Note (required for conciliation)' : 'Note (optional)'}
        hint={conciliation
          ? 'Record that the complainant asked for conciliation. Section 10 allows it only at their request. The complainant will see this note.'
          : 'The complainant will see this status change and this note.'}
        value={note} onChange={(e) => { setNote(e.target.value); setError('') }} />
      <ErrorBox error={error} />
      <button className="btn" disabled={busy || !to}>{busy ? 'Saving…' : 'Change status'}</button>
    </form>
  )
}

function AddNote({ id, onAdded }) {
  const [note, setNote] = useState('')
  const [visible, setVisible] = useState(false) // internal unless ticked
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      await api(`/handler/complaints/${id}/notes`, { method: 'POST', body: { note, visible_to_user: visible } })
      setNote('')
      setVisible(false) // back to internal, so the next note isn't shared by accident
      await onAdded()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className={`card ${visible ? '' : 'internal-form'}`} onSubmit={handleSubmit} noValidate>
      <h2>Add a note</h2>
      <TextArea id="note" rows={3} limit={5000}
        label={visible ? 'Note (the complainant will see this)' : 'Internal note (only Case Handlers see this)'}
        value={note} onChange={(e) => setNote(e.target.value)} />
      <label className="check">
        <input type="checkbox" checked={visible} onChange={(e) => setVisible(e.target.checked)} />
        Show this note to the complainant
      </label>
      <ErrorBox error={error} />
      <button className="btn" disabled={busy || !note.trim()}>
        {busy ? 'Adding…' : visible ? 'Add visible note' : 'Add internal note'}
      </button>
    </form>
  )
}
