import { useState } from 'react'
import { useNavigate } from 'react-router'
import { api } from '../api.js'
import { homeFor, useAuth } from '../auth.jsx'
import { ErrorBox, Field } from '../components/Form.jsx'

// Used two ways:
// - forced: a Handler (or anyone after an Admin reset) has a temporary password.
//   RequireRole sends them here from every area until they change it.
// - voluntary: anyone logged in can open it.
export default function ChangePassword() {
  const { user, setUser } = useAuth()
  const navigate = useNavigate()
  const forced = user.must_change_password
  const [form, setForm] = useState({ current: '', next: '', confirm: '' })
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    if (form.next !== form.confirm) {
      setError("The two new passwords don't match.")
      return
    }
    setBusy(true)
    try {
      await api('/me/password', {
        method: 'POST',
        body: { current_password: form.current, new_password: form.next },
      })
      // Ask the server rather than flipping the flag ourselves.
      const fresh = await api('/me')
      setUser(fresh)
      navigate(homeFor(fresh), { replace: true })
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  return (
    <div className="card narrow">
      <h1>{forced ? 'Choose your own password' : 'Change password'}</h1>
      {forced && (
        <p className="notice">
          You signed in with a temporary password from your Admin. Set your own
          password before you continue.
        </p>
      )}
      <form onSubmit={handleSubmit} noValidate>
        <Field id="current" label={forced ? 'Temporary password' : 'Current password'} type="password"
          autoComplete="current-password" required value={form.current} onChange={set('current')} />
        <Field id="next" label="New password" type="password" autoComplete="new-password" required
          hint="At least 8 characters." value={form.next} onChange={set('next')} />
        <Field id="confirm" label="Confirm new password" type="password" autoComplete="new-password" required
          value={form.confirm} onChange={set('confirm')} />
        <ErrorBox error={error} />
        <button className="btn" disabled={busy || !form.current || !form.next}>
          {busy ? 'Saving…' : 'Save password'}
        </button>
      </form>
    </div>
  )
}
