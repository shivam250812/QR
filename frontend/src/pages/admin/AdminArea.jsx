import { Navigate, NavLink, Route, Routes } from 'react-router'
import Accounts from './Accounts.jsx'
import Invites from './Invites.jsx'

// Everything under /admin. App.jsx has already checked: logged in,
// password changed, role = admin. Admins manage accounts and invites only;
// no screen here reads complaints or chats (the API doesn't allow it either).
export default function AdminArea() {
  return (
    <>
      <nav className="tabs" aria-label="Admin">
        <NavLink to="/admin/handlers">Case Handlers</NavLink>
        <NavLink to="/admin/users">Employees</NavLink>
        <NavLink to="/admin/invites">QR invites</NavLink>
      </nav>
      <Routes>
        <Route index element={<Navigate to="handlers" replace />} />
        {/* key: switching tabs starts the page fresh (search, messages, passwords). */}
        <Route path="handlers" element={<Accounts key="handler" kind="handler" />} />
        <Route path="users" element={<Accounts key="user" kind="user" />} />
        <Route path="invites" element={<Invites />} />
      </Routes>
    </>
  )
}
