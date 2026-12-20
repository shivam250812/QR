import { useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router'
import { api } from '../api.js'
import { homeFor, useAuth } from '../auth.jsx'
import { ErrorBox, Field } from '../components/Form.jsx'

// /join/:token — the page the QR code opens.
// Step 1: ask the API whether the invite is usable, so a dead QR fails
//         before anyone types anything.
// Step 2: the registration form. The API checks the token again on submit
//         (it may expire or fill up in between), so that error is shown too.
export default function Join() {
  const { token } = useParams()
  const { setUser } = useAuth()
  const navigate = useNavigate()

  const [invite, setInvite] = useState('checking') // checking | valid | invalid
  const [inviteError, setInviteError] = useState('')
  const [form, setForm] = useState({ name: '', email: '', department: '', password: '', confirm: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    let cancelled = false
    api(`/invites/${encodeURIComponent(token)}`)
      .then(() => !cancelled && setInvite('valid'))
      .catch((err) => {
        if (cancelled) return
        setInviteError(err.message)
        setInvite('invalid')
      })
    return () => {
      cancelled = true
    }
  }, [token])

  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    // The only check done here: the server can't know what you meant to type.
    // Every other rule (email, length, invite) comes from the API's message.
    if (form.password !== form.confirm) {
      setError("The two passwords don't match.")
      return
    }
    setBusy(true)
    try {
      const user = await api('/register', {
        method: 'POST',
        body: {
          token,
          name: form.name,
          email: form.email,
          password: form.password,
          department: form.department.trim() || null,
        },
      })
      setUser(user) // register also logs you in
      navigate(homeFor(user), { replace: true })
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  if (invite === 'checking') {
    return <main className="auth-page"><p className="muted" role="status">Checking your invite…</p></main>
  }

  if (invite === 'invalid') {
    return (
      <main className="auth-page">
        <div className="card narrow">
          <h1>Can't join with this code</h1>
          <ErrorBox error={inviteError} />
          <p className="muted small">Already have an account? <Link to="/login">Log in</Link></p>
        </div>
      </main>
    )
  }

  return (
    <main className="auth-page">
      <div className="card narrow">
        <h1>Create your account</h1>
        <p className="muted">
          Use this account to raise a concern or talk to a Case Handler. Chats can be
          anonymous: Case Handlers see a code name, not your name.
        </p>
        <form onSubmit={handleSubmit} noValidate>
          <Field id="name" label="Full name" autoComplete="name" required maxLength={200}
            value={form.name} onChange={set('name')} />
          <Field id="email" label="Work email" type="email" autoComplete="email" required
            value={form.email} onChange={set('email')} />
          <Field id="department" label="Department (optional)" autoComplete="organization-title" maxLength={200}
            value={form.department} onChange={set('department')} />
          <Field id="password" label="Password" type="password" autoComplete="new-password" required
            hint="At least 8 characters." value={form.password} onChange={set('password')} />
          <Field id="confirm" label="Confirm password" type="password" autoComplete="new-password" required
            value={form.confirm} onChange={set('confirm')} />
          <ErrorBox error={error} />
          <button className="btn" disabled={busy || !form.name || !form.email || !form.password}>
            {busy ? 'Creating account…' : 'Create account'}
          </button>
        </form>
        <p className="muted small">Already have an account? <Link to="/login">Log in</Link></p>
      </div>
    </main>
  )
}
