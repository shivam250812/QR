import { Link, useLocation, useParams } from 'react-router'
import { formatInstant } from '../../complaints.js'
import { ErrorBox } from '../../components/Form.jsx'
import Composer from '../../components/Composer.jsx'
import { usePolledChat, useStickToBottom } from '../../usePolledChat.js'
import { AnonymityNotice } from './Chats.jsx'

// The User's side of one conversation. Polling lives in usePolledChat,
// shared with the Handler chat.
export default function Chat() {
  const { id } = useParams()
  const location = useLocation()
  // Set when we just created this chat, so the first message shows at once.
  const { conv, setConv, messages, merge, loadError, offline, refresh } =
    usePolledChat(`/conversations/${id}/messages`, location.state?.started)
  const jumpToBottom = useStickToBottom(messages.length)

  if (loadError) {
    return (
      <>
        <p><Link to="/me/chats">← Conversations</Link></p>
        <ErrorBox error={loadError} />
      </>
    )
  }
  if (!conv) return <p className="muted">Loading…</p>

  return (
    <div className="chat">
      <p><Link to="/me/chats">← Conversations</Link></p>
      <AnonymityNotice pseudonym={conv.pseudonym} />

      <ol className="messages" aria-live="polite">
        {messages.map((m) => (
          <li key={m.seq} className={`bubble ${m.sender_role === 'user' ? 'mine' : 'theirs'}`}>
            <span className="sender">{m.sender_role === 'user' ? 'You' : 'Case Handler'}</span>
            <p className="prewrap">{m.body}</p>
            <time className="small" dateTime={m.created_at}>{formatInstant(m.created_at)}</time>
          </li>
        ))}
      </ol>

      {offline && <p className="muted small" role="status">Connection lost. Retrying…</p>}

      {conv.status === 'open' ? (
        <Composer postPath={`/conversations/${id}/messages`}
          onSent={(m) => { jumpToBottom(); merge([m]) }}
          onConflict={() => { setConv({ ...conv, status: 'closed' }); refresh() }} />
      ) : (
        <p className="notice">
          A Case Handler has closed this conversation. If you need to talk again,{' '}
          <Link to="/me/chats">start a new one</Link>.
        </p>
      )}
    </div>
  )
}
