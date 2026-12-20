import { useState } from 'react'
import { Link, Outlet, useNavigate } from 'react-router'
import { homeFor, useAuth } from '../auth.jsx'

const roleLabel = { admin: 'Admin', handler: 'Case Handler', user: 'Employee' }

// Shell for every logged-in page: app name, who you are, log out.
export default function Layout() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  const [leaving, setLeaving] = useState(false)

  async function handleLogout() {
    setLeaving(true)
    await logout()
    navigate('/login', { replace: true })
  }

  return (
    <>
      <header className="topbar">
        <Link to={homeFor(user)} className="brand">Ungender</Link>
        {user && (
          <div className="who">
            <span className="who-name">
              {user.name} <span className="muted">· {roleLabel[user.role]}</span>
            </span>
            <button className="btn-link" onClick={handleLogout} disabled={leaving}>
              {leaving ? 'Logging out…' : 'Log out'}
            </button>
          </div>
        )}
      </header>
      <main className="page">
        <Outlet />
      </main>
    </>
  )
}
