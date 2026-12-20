import { useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { api } from '../../api.js'
import { formatDay } from '../../complaints.js'
import { ErrorBox } from '../../components/Form.jsx'

const PAGE_SIZE = 30
const REFRESH_MS = 15000

// Anonymous chats. The API orders conversations waiting for a reply first,
// then by last activity. Each row shows only what the API gives Handlers: a
// code name, open/closed, and day-level dates (never exact times, which
// could be matched against who was online).
export default function Inbox() {
  const [params, setParams] = useSearchParams()
  const status = params.get('status') ?? 'open'
  const page = Math.max(1, Number(params.get('page')) || 1)
  const [list, setList] = useState(null)
  const [error, setError] = useState('')

  useEffect(() => {
    let cancelled = false
    let timer = null
    const q = new URLSearchParams({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE })
    if (status !== 'all') q.set('status', status)

    async function load() {
      try {
        const d = await api(`/handler/conversations?${q}`)
        if (!cancelled) { setList(d.conversations); setError('') }
      } catch (err) {
        if (!cancelled) setError(err.message)
      }
      // Refresh so new chats and new "waiting" marks show up on their own.
      if (!cancelled && !document.hidden) timer = setTimeout(load, REFRESH_MS)
    }
    const onVisible = () => { if (!document.hidden) { clearTimeout(timer); load() } }

    load()
    document.addEventListener('visibilitychange', onVisible)
    return () => {
      cancelled = true
      clearTimeout(timer)
      document.removeEventListener('visibilitychange', onVisible)
    }
  }, [status, page])

  function update(next) {
    const p = new URLSearchParams()
    if (next.status !== 'open') p.set('status', next.status)
    if (next.page > 1) p.set('page', next.page)
    setParams(p)
    window.scrollTo(0, 0)
  }

  const waiting = list?.filter((c) => c.awaiting_reply && c.status === 'open').length ?? 0

  return (
    <>
      <div className="title-row">
        <h1>Anonymous chats</h1>
        <div className="field inline-field">
          <label htmlFor="cstatus">Show</label>
          <select id="cstatus" value={status} onChange={(e) => update({ status: e.target.value, page: 1 })}>
            <option value="open">Open</option>
            <option value="closed">Closed</option>
            <option value="all">All</option>
          </select>
        </div>
      </div>
      <p className="muted small">
        People here are anonymous. You see a code name only; their name, email
        and department are never shown to you.
      </p>
      {waiting > 0 && (
        <p className="waiting-summary">{waiting} conversation{waiting === 1 ? ' is' : 's are'} waiting for a reply</p>
      )}

      <ErrorBox error={error} />
      {list === null && !error && <p className="muted">Loading…</p>}
      {list?.length === 0 && <p className="muted">No conversations here.</p>}

      <ul className="list">
        {list?.map((c) => {
          const needsReply = c.awaiting_reply && c.status === 'open'
          return (
            <li key={c.id}>
              <Link className={`card row-card link-card ${needsReply ? 'needs-reply' : ''}`} to={`/handler/chats/${c.id}`}>
                <div className="grow">
                  <strong className="pseudo">{c.pseudonym}</strong>
                  {needsReply && <span className="badge badge-waiting">Waiting for reply</span>}
                  <div className="muted small">
                    Last active {formatDay(c.last_activity_on)} · {c.last_seq} message{c.last_seq === 1 ? '' : 's'}
                  </div>
                </div>
                <span className={`badge ${c.status === 'open' ? 'badge-active' : ''}`}>
                  {c.status === 'open' ? 'Open' : 'Closed'}
                </span>
              </Link>
            </li>
          )
        })}
      </ul>

      {list && (page > 1 || list.length === PAGE_SIZE) && (
        <nav className="pager" aria-label="Pages">
          <button className="btn btn-secondary" disabled={page <= 1}
            onClick={() => update({ status, page: page - 1 })}>← Previous</button>
          <span className="muted small">Page {page}</span>
          {/* The API gives no total here: a full page means there may be more. */}
          <button className="btn btn-secondary" disabled={list.length < PAGE_SIZE}
            onClick={() => update({ status, page: page + 1 })}>Next →</button>
        </nav>
      )}
    </>
  )
}
