import { useCallback, useEffect, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { api } from '../../api.js'
import { ErrorBox, Field } from '../../components/Form.jsx'

// QR invites: the only way employees can join.
export default function Invites() {
  const [invites, setInvites] = useState(null)
  const [loadError, setLoadError] = useState('')
  const [shown, setShown] = useState(null) // invite whose QR is open

  const load = useCallback(() => {
    api('/admin/invites')
      .then((d) => {
        setInvites(d.invites)
        setLoadError('')
      })
      .catch((err) => setLoadError(err.message))
  }, [])

  useEffect(load, [load])

  return (
    <>
      <h1>QR invites</h1>
      <p className="muted">
        Employees join by scanning a QR code. Print one for a notice board, or share the link.
      </p>

      <NewInvite onCreated={(inv) => { load(); setShown(inv) }} />

      {shown && <QrPoster invite={shown} onClose={() => setShown(null)} />}

      <h2>All invites</h2>
      <ErrorBox error={loadError} />
      {invites === null && !loadError && <p className="muted">Loading…</p>}
      {invites?.length === 0 && <p className="muted">No invites yet.</p>}
      <ul className="list">
        {invites?.map((inv) => (
          <InviteRow key={inv.id} invite={inv} onShow={() => setShown(inv)} onChanged={load} />
        ))}
      </ul>
    </>
  )
}

function NewInvite({ onCreated }) {
  const [form, setForm] = useState({ label: '', maxUses: '', expires: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      const inv = await api('/admin/invites', {
        method: 'POST',
        body: {
          label: form.label.trim() || null,
          max_uses: form.maxUses ? Number(form.maxUses) : null,
          // datetime-local is the Admin's local time; send it as an exact instant.
          expires_at: form.expires ? new Date(form.expires).toISOString() : null,
        },
      })
      setForm({ label: '', maxUses: '', expires: '' })
      onCreated(inv)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card" onSubmit={handleSubmit} noValidate>
      <h2>New invite</h2>
      <Field id="label" label="Label (optional)" placeholder="e.g. Pune office notice board" maxLength={100}
        value={form.label} onChange={set('label')} />
      <div className="row">
        <Field id="maxUses" label="Max sign-ups (optional)" type="number" min="1" inputMode="numeric"
          hint="Blank = no limit" value={form.maxUses} onChange={set('maxUses')} />
        <Field id="expires" label="Expires (optional)" type="datetime-local"
          hint="Blank = never" value={form.expires} onChange={set('expires')} />
      </div>
      <ErrorBox error={error} />
      <button className="btn" disabled={busy}>{busy ? 'Creating…' : 'Create invite'}</button>
    </form>
  )
}

const stateLabel = { active: 'Active', expired: 'Expired', used_up: 'Used up', revoked: 'Revoked' }

function InviteRow({ invite, onShow, onChanged }) {
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function revoke() {
    if (!window.confirm('Revoke this invite? The QR code will stop working for everyone.')) return
    setError('')
    setBusy(true)
    try {
      await api(`/admin/invites/${invite.id}/revoke`, { method: 'POST' })
      onChanged()
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <li className="card row-card">
      <div className="grow">
        <strong>{invite.label || 'Untitled invite'}</strong>{' '}
        <span className={`badge badge-${invite.state}`}>{stateLabel[invite.state] ?? invite.state}</span>
        <div className="muted small">
          {invite.use_count}{invite.max_uses ? ` / ${invite.max_uses}` : ''} joined
          {' · '}
          {invite.expires_at ? `expires ${new Date(invite.expires_at).toLocaleString()}` : 'no expiry'}
          {' · '}by {invite.created_by}
        </div>
        <ErrorBox error={error} />
      </div>
      <div className="actions">
        {invite.state === 'active' && (
          <>
            <button className="btn btn-secondary" onClick={onShow}>Show QR</button>
            <button className="btn btn-danger" onClick={revoke} disabled={busy}>Revoke</button>
          </>
        )}
      </div>
    </li>
  )
}

function joinUrl(token) {
  return `${window.location.origin}/join/${token}`
}

// The printable poster. Print CSS hides everything else on the page.
function QrPoster({ invite, onClose }) {
  const url = joinUrl(invite.token)
  const [copied, setCopied] = useState(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(url)
      setCopied(true)
    } catch {
      // Clipboard needs https or localhost; the link is visible to copy by hand.
    }
  }

  return (
    <section className="card qr-poster" aria-label="Invite QR code">
      <h2>{invite.label || 'Join Ungender'}</h2>
      <p className="print-only">Scan to join and raise a workplace concern safely.</p>
      <QRCodeSVG value={url} size={240} level="M" marginSize={2} className="qr" title="Invite QR code" />
      <p className="url small">{url}</p>
      <div className="actions no-print">
        <button className="btn" onClick={() => window.print()}>Print</button>
        <button className="btn btn-secondary" onClick={copy}>{copied ? 'Copied' : 'Copy link'}</button>
        <button className="btn-link" onClick={onClose}>Close</button>
      </div>
    </section>
  )
}
