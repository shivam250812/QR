import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '../../api.js'
import { formatInstant } from '../../complaints.js'
import { ErrorBox, TextArea } from '../../components/Form.jsx'

export function AnonymityNotice({ pseudonym }) {
  return (
    <div className="anon" role="note">
      <strong>
        {pseudonym ? <>Case Handlers see you as <span className="pseudo">{pseudonym}</span></>
          : 'Case Handlers see a random code name, not your name'}
      </strong>
      <p>
        They never see your name, email or department, and they can't tell
        which code name is yours. What you write can still identify you, so
        share personal details only if you choose to.
      </p>
    </div>
  )
}

export default function Chats() {
  const navigate = useNavigate()
  const [list, setList] = useState(null)
  const [loadError, setLoadError] = useState('')
  const [body, setBody] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    api('/conversations')
      .then((d) => setList(d.conversations))
      .catch((err) => setLoadError(err.message))
  }, [])

  async function start(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      // Starting needs a first message: the API never creates empty chats.
      const res = await api('/conversations', { method: 'POST', body: { body } })
      navigate(`/me/chats/${res.conversation.id}`, { state: { started: res } })
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  return (
    <>
      <h1>Anonymous chat</h1>
      <AnonymityNotice />

      <form className="card" onSubmit={start} noValidate>
        <h2>Start a new conversation</h2>
        <p className="muted small">Each new conversation gets its own new code name.</p>
        <TextArea id="first" label="Your first message" rows={4} maxLength={4000}
          placeholder="e.g. Something happened at work and I'm not sure what to do."
          value={body} onChange={(e) => setBody(e.target.value)} />
        <ErrorBox error={error} />
        <button className="btn" disabled={busy}>{busy ? 'Starting…' : 'Start conversation'}</button>
      </form>

      <h2>Your conversations</h2>
      <ErrorBox error={loadError} />
      {list === null && !loadError && <p className="muted">Loading…</p>}
      {list?.length === 0 && <p className="muted">No conversations yet.</p>}
      <ul className="list">
        {list?.map((c) => (
          <li key={c.id}>
            <Link className="card row-card link-card" to={`/me/chats/${c.id}`}>
              <div className="grow">
                <strong>{c.pseudonym}</strong>
                <div className="muted small">
                  {c.last_seq} message{c.last_seq === 1 ? '' : 's'} · last activity {formatInstant(c.last_activity_at)}
                </div>
              </div>
              <span className={`badge ${c.status === 'open' ? 'badge-active' : ''}`}>
                {c.status === 'open' ? 'Open' : 'Closed'}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </>
  )
}
