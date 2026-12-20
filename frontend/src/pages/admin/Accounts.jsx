import { useCallback, useEffect, useRef, useState } from 'react'
import { useSearchParams } from 'react-router'
import { api } from '../../api.js'
import { useAuth } from '../../auth.jsx'
import { formatInstant } from '../../complaints.js'
import { ErrorBox, Field } from '../../components/Form.jsx'
import OneTimePassword from './OneTimePassword.jsx'

const PAGE_SIZE = 20

const KINDS = {
  handler: {
    title: 'Case Handlers',
    listPath: '/admin/handlers',
    noun: 'Case Handler',
    // What survives deactivation, said in the confirm so the Admin knows nothing is lost.
    kept: 'Their notes and replies stay on the cases.',
  },
  user: {
    title: 'Employees',
    listPath: '/admin/users',
    noun: 'employee',
    kept: 'Their complaints and conversations are kept.',
  },
}

// One page for both lists: search (name or email), active filter and paging
// all go to the API (?q=&active=&limit=&offset=) and live in the URL.
export default function Accounts({ kind }) {
  const cfg = KINDS[kind]
  const { user: me } = useAuth()
  const [params, setParams] = useSearchParams()
  const q = params.get('q') ?? ''
  const active = params.get('active') ?? '' // '' | 'true' | 'false'
  const page = Math.max(1, Number(params.get('page')) || 1)

  const [data, setData] = useState(null) // { accounts, total }
  const [loadError, setLoadError] = useState('')
  const [reload, setReload] = useState(0)
  const [result, setResult] = useState('') // "what happened" after an action
  const [secret, setSecret] = useState(null) // { account, password, reason }, shown once
  const [searchText, setSearchText] = useState(q)
  const debounce = useRef(null)

  useEffect(() => {
    let cancelled = false
    const p = new URLSearchParams({ limit: PAGE_SIZE, offset: (page - 1) * PAGE_SIZE })
    if (q) p.set('q', q)
    if (active) p.set('active', active)
    api(`${cfg.listPath}?${p}`)
      .then((d) => { if (!cancelled) { setData(d); setLoadError('') } })
      .catch((err) => !cancelled && setLoadError(err.message))
    return () => {
      cancelled = true
    }
  }, [cfg.listPath, q, active, page, reload])

  const refresh = useCallback(() => setReload((n) => n + 1), [])

  function update(next) {
    const p = new URLSearchParams()
    const v = { q, active, page, ...next }
    if (v.q) p.set('q', v.q)
    if (v.active) p.set('active', v.active)
    if (v.page > 1) p.set('page', v.page)
    setParams(p, { replace: 'q' in next }) // typing shouldn't fill the Back history
  }

  function onSearch(e) {
    const text = e.target.value
    setSearchText(text)
    clearTimeout(debounce.current)
    debounce.current = setTimeout(() => update({ q: text.trim(), page: 1 }), 300)
  }

  const total = data?.total ?? 0
  const pages = Math.max(1, Math.ceil(total / PAGE_SIZE))
  const first = total === 0 ? 0 : (page - 1) * PAGE_SIZE + 1
  const last = Math.min(page * PAGE_SIZE, total)

  return (
    <>
      <h1>{cfg.title}</h1>

      {kind === 'handler' && (
        <NewHandler onCreated={(res) => {
          setResult('')
          setSecret({ account: res.account, password: res.temporary_password, reason: `Case Handler ${res.account.name} created` })
          refresh()
        }} />
      )}

      {secret && <OneTimePassword {...secret} onDismiss={() => setSecret(null)} />}
      {result && <p className="success" role="status">{result}</p>}

      <div className="filters">
        <div className="field">
          <label htmlFor="q">Search</label>
          <input id="q" type="search" placeholder="Name or email" value={searchText} onChange={onSearch} maxLength={200} />
        </div>
        <div className="field inline-field">
          <label htmlFor="active">Show</label>
          <select id="active" value={active} onChange={(e) => update({ active: e.target.value, page: 1 })}>
            <option value="">All</option>
            <option value="true">Active</option>
            <option value="false">Deactivated</option>
          </select>
        </div>
      </div>

      <ErrorBox error={loadError} />
      {!data && !loadError && <p className="muted">Loading…</p>}
      {data && total === 0 && (
        <p className="muted">{q || active ? 'No accounts match.' : `No ${cfg.noun}s yet.`}</p>
      )}

      <ul className="list">
        {data?.accounts.map((a) => (
          <AccountRow key={a.id} account={a} kind={kind} isSelf={a.id === me.id || a.role === 'admin'}
            onResult={(msg) => { setSecret(null); setResult(msg); refresh() }}
            onSecret={(s) => { setResult(''); setSecret(s); refresh() }} />
        ))}
      </ul>

      {total > PAGE_SIZE && (
        <nav className="pager" aria-label="Pages">
          <button className="btn btn-secondary" disabled={page <= 1} onClick={() => update({ page: page - 1 })}>← Previous</button>
          <span className="muted small">{first}–{last} of {total}</span>
          <button className="btn btn-secondary" disabled={page >= pages} onClick={() => update({ page: page + 1 })}>Next →</button>
        </nav>
      )}
      {data && total > 0 && total <= PAGE_SIZE && <p className="muted small">{total} account{total === 1 ? '' : 's'}</p>}
    </>
  )
}

function NewHandler({ onCreated }) {
  const [form, setForm] = useState({ name: '', email: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      const res = await api('/admin/handlers', { method: 'POST', body: form })
      setForm({ name: '', email: '' })
      onCreated(res)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  return (
    <form className="card" onSubmit={handleSubmit} noValidate>
      <h2>Add a Case Handler</h2>
      <div className="row">
        <Field id="h-name" label="Name" autoComplete="off" maxLength={200}
          value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} />
        <Field id="h-email" label="Email" type="email" autoComplete="off"
          value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} />
      </div>
      <p className="muted small">
        You'll get a temporary password to give them. Case Handlers can read every complaint,
        including who filed it.
      </p>
      <ErrorBox error={error} />
      <button className="btn" disabled={busy || !form.name || !form.email}>{busy ? 'Adding…' : 'Add Case Handler'}</button>
    </form>
  )
}

function AccountRow({ account: a, kind, isSelf, onResult, onSecret }) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function act(action) {
    const kept = KINDS[kind].kept
    const confirms = {
      deactivate: `Deactivate ${a.name}?\n\nThey'll be logged out immediately on every device and can't log in until you reactivate them. ${kept}`,
      reactivate: `Reactivate ${a.name}?\n\nThey'll be able to log in again with their existing password.`,
      'reset-password': `Reset ${a.name}'s password?\n\nTheir current password stops working and they'll be logged out on every device. You'll get a temporary password to give them.`,
    }
    if (!window.confirm(confirms[action])) return
    setError('')
    setBusy(true)
    try {
      const res = await api(`/admin/accounts/${a.id}/${action}`, { method: 'POST' })
      if (action === 'deactivate') {
        onResult(`${a.name} has been deactivated and logged out of every device. ${kept}`)
      } else if (action === 'reactivate') {
        onResult(`${a.name} has been reactivated and can log in again.`)
      } else {
        onSecret({
          account: res.account,
          password: res.temporary_password,
          reason: `${a.name}'s password has been reset. They've been logged out everywhere.`,
        })
      }
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false) // the row stays mounted across the refresh (same key)
    }
  }

  return (
    <li className="card row-card">
      <div className="grow">
        <strong>{a.name}</strong>{' '}
        <span className={`badge ${a.is_active ? 'badge-active' : 'badge-inactive'}`}>{a.is_active ? 'Active' : 'Deactivated'}</span>
        {a.must_change_password && <span className="badge badge-temp">Temporary password</span>}
        <div className="small">{a.email}</div>
        <div className="muted small">
          {kind === 'user' && (a.department ? `${a.department} · ` : 'No department · ')}
          Joined {formatInstant(a.created_at)}
        </div>
        <ErrorBox error={error} />
      </div>
      {isSelf ? (
        <span className="muted small">Your account</span>
      ) : (
        <div className="actions">
          {a.is_active
            ? <button className="btn btn-danger" disabled={busy} onClick={() => act('deactivate')}>Deactivate</button>
            : <button className="btn btn-secondary" disabled={busy} onClick={() => act('reactivate')}>Reactivate</button>}
          <button className="btn btn-secondary" disabled={busy} onClick={() => act('reset-password')}>Reset password</button>
        </div>
      )}
    </li>
  )
}
