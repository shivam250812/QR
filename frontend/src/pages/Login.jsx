import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router'
import { homeFor, useAuth } from '../auth.jsx'
import { ErrorBox, Field } from '../components/Form.jsx'

export default function Login() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const location = useLocation()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      const user = await login(email, password)
      // Go back to the page that sent us here, but only if it's in this
      // person's own area; otherwise their home.
      const home = homeFor(user)
      const from = location.state?.from
      navigate(from && !user.must_change_password && from.startsWith(home) ? from : home, {
        replace: true,
      })
    } catch (err) {
      setError(err.message)
      setBusy(false)
    }
  }

  return (
    <main className="auth-page">
      <div className="card narrow">
        <h1>Ungender</h1>
        <p className="muted">Log in to continue.</p>
        <form onSubmit={handleSubmit} noValidate>
          <Field id="email" label="Email" type="email" autoComplete="email" required
            value={email} onChange={(e) => setEmail(e.target.value)} />
          <Field id="password" label="Password" type="password" autoComplete="current-password" required
            value={password} onChange={(e) => setPassword(e.target.value)} />
          <ErrorBox error={error} />
          <button className="btn" disabled={busy || !email || !password}>
            {busy ? 'Logging in…' : 'Log in'}
          </button>
        </form>
        <p className="muted small">New here? Scan the QR code shared by your organisation to join.</p>
      </div>
    </main>
  )
}
