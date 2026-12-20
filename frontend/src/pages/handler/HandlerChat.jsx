import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { api } from '../../api.js'
import { formatDay } from '../../complaints.js'
import { ErrorBox } from '../../components/Form.jsx'
import Composer from '../../components/Composer.jsx'
import { usePolledChat, useStickToBottom } from '../../usePolledChat.js'

// The Handler's side of one anonymous conversation. Same polling as the User
// chat (usePolledChat). Everything shown comes from the Handler endpoints,
// whose responses have no field for the reporter's identity, and only
// day-level dates.
// React Router reuses this page when only :id changes; the key makes a
// different conversation start fresh (messages, seq position, forms) instead of
// mixing with the previous one.
export default function HandlerChat() {
  const { id } = useParams()
  return <HandlerChatView key={id} id={id} />
}

function HandlerChatView({ id }) {
  const base = `/handler/conversations/${id}`
  const { conv, setConv, messages, merge, loadError, offline, refresh } = usePolledChat(`${base}/messages`)
  const jumpToBottom = useStickToBottom(messages.length)
  const [closeError, setCloseError] = useState('')
  const [closing, setClosing] = useState(false)

  async function close() {
    if (!window.confirm(
      `Close the conversation with ${conv.pseudonym}?\n\nThey won't be able to send more messages here. ` +
      'They can still start a new conversation.')) return
    setCloseError('')
    setClosing(true)
    try {
      await api(`${base}/close`, { method: 'POST' })
      setConv({ ...conv, status: 'closed' })
    } catch (err) {
      setCloseError(err.message)
      refresh() // e.g. 409: someone else already closed it
    } finally {
      setClosing(false)
    }
  }

  if (loadError) {
    return (
      <>
        <p><Link to="/handler/chats">← Anonymous chats</Link></p>
        <ErrorBox error={loadError} />
      </>
    )
  }
  if (!conv) return <p className="muted">Loading…</p>

  const open = conv.status === 'open'

  return (
    <div className="chat">
      <p><Link to="/handler/chats">← Anonymous chats</Link></p>
      <div className="title-row">
        <h1 className="pseudo-title"><span className="pseudo">{conv.pseudonym}</span></h1>
        <span className="title-actions">
          <span className={`badge ${open ? 'badge-active' : ''}`}>{open ? 'Open' : 'Closed'}</span>
          {/* Up here, not under the message box: the sticky composer covered it,
              and it's safer far from Send on a phone. */}
          {open && (
            <button className="btn-link danger-link" onClick={close} disabled={closing}>
              {closing ? 'Closing…' : 'Close conversation'}
            </button>
          )}
        </span>
      </div>
      <ErrorBox error={closeError} />
      <p className="muted small">
        Started {formatDay(conv.started_on)}. This person is anonymous. Don't ask for details
        that would identify them unless they choose to share.
      </p>

      <ol className="messages" aria-live="polite">
        {messages.map((m, i) => (
          <DayAndBubble key={m.seq} m={m} prev={messages[i - 1]} pseudonym={conv.pseudonym} />
        ))}
      </ol>

      {offline && <p className="muted small" role="status">Connection lost. Retrying…</p>}

      {open ? (
        <Composer postPath={`${base}/messages`} placeholder="Write a reply…"
          onSent={(m) => { jumpToBottom(); merge([m]) }}
          onConflict={() => { setConv({ ...conv, status: 'closed' }); refresh() }} />
      ) : (
        <p className="notice">This conversation is closed.</p>
      )}
    </div>
  )
}

// Messages carry a date, not a time (the API gives Handlers day-level dates
// only), so the date is shown once per day as a divider.
function DayAndBubble({ m, prev, pseudonym }) {
  const fromReporter = m.sender_role === 'user'
  return (
    <>
      {prev?.sent_on !== m.sent_on && (
        <li className="day-divider"><span>{formatDay(m.sent_on)}</span></li>
      )}
      <li className={`bubble ${fromReporter ? 'theirs' : 'mine'}`}>
        <span className="sender">{fromReporter ? pseudonym : m.handler_name}</span>
        <p className="prewrap">{m.body}</p>
      </li>
    </>
  )
}
