import { Navigate, NavLink, Route, Routes } from 'react-router'
import Complaints from './Complaints.jsx'
import Complaint from './Complaint.jsx'
import Inbox from './Inbox.jsx'
import HandlerChat from './HandlerChat.jsx'

// Everything under /handler. App.jsx has already checked: logged in,
// password changed, role = handler.
export default function HandlerArea() {
  return (
    <>
      <nav className="tabs" aria-label="Case Handler">
        <NavLink to="/handler/complaints">Complaints</NavLink>
        <NavLink to="/handler/chats">Anonymous chats</NavLink>
      </nav>
      <Routes>
        <Route index element={<Navigate to="complaints" replace />} />
        <Route path="complaints" element={<Complaints />} />
        <Route path="complaints/:id" element={<Complaint />} />
        <Route path="chats" element={<Inbox />} />
        <Route path="chats/:id" element={<HandlerChat />} />
      </Routes>
    </>
  )
}
