import { useState } from 'react'
import { api } from '../api.js'
import { ErrorBox } from './Form.jsx'

const MAX_CHARS = 4000

// Message box shared by the User and Handler chats.
// postPath: where to POST {body}. onSent(message) gets the API's reply.
// onConflict(): the API said 409, i.e. the conversation is no longer open.
export default function Composer({ postPath, onSent, onConflict, placeholder = 'Write a message…' }) {
  const [body, setBody] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const count = [...body].length // characters, as the server counts them

  async function send(e) {
    e?.preventDefault()
    if (busy) return
    setError('')
    setBusy(true)
    try {
      const m = await api(postPath, { method: 'POST', body: { body } })
      setBody('')
      onSent(m)
    } catch (err) {
      setError(err.message)
      if (err.status === 409) onConflict?.()
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="composer" onSubmit={send} noValidate>
      <label htmlFor="msg" className="visually-hidden">Message</label>
      <textarea id="msg" rows={2} placeholder={placeholder} value={body}
        onChange={(e) => { setBody(e.target.value); setError('') }}
        // Ctrl/Cmd+Enter sends; plain Enter is a new line (phones have no Shift).
        onKeyDown={(e) => { if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) send() }} />
      <button className="btn" disabled={busy || !body.trim()}>{busy ? 'Sending…' : 'Send'}</button>
      {count > MAX_CHARS - 500 && (
        <small className={count > MAX_CHARS ? 'over' : 'muted'}>{count.toLocaleString()} / 4,000</small>
      )}
      <ErrorBox error={error} />
    </form>
  )
}
