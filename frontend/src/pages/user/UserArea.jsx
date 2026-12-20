import { Link, NavLink, Route, Routes } from 'react-router'
import { useAuth } from '../../auth.jsx'
import NewComplaint from './NewComplaint.jsx'
import MyComplaints from './MyComplaints.jsx'
import ComplaintDetail from './ComplaintDetail.jsx'
import Chats from './Chats.jsx'
import Chat from './Chat.jsx'

// Everything under /me. App.jsx has already checked: logged in, password
// changed, role = user.
export default function UserArea() {
  return (
    <>
      <nav className="tabs" aria-label="Your area">
        <NavLink to="/me" end>Home</NavLink>
        <NavLink to="/me/complaints">Complaints</NavLink>
        <NavLink to="/me/chats">Anonymous chat</NavLink>
      </nav>
      <Routes>
        <Route index element={<Overview />} />
        <Route path="complaints" element={<MyComplaints />} />
        <Route path="complaints/new" element={<NewComplaint />} />
        <Route path="complaints/:id" element={<ComplaintDetail />} />
        <Route path="chats" element={<Chats />} />
        <Route path="chats/:id" element={<Chat />} />
      </Routes>
    </>
  )
}

function Overview() {
  const { user } = useAuth()
  return (
    <>
      <h1>Hello, {user.name}</h1>
      <p className="muted">Two ways to get help. You can use either, or both.</p>
      <div className="grid">
        <section className="card">
          <h2>Raise a complaint</h2>
          <p className="muted">
            A formal complaint to the Internal Committee under the PoSH Act. Case
            Handlers will know it's from you, so they can look into it.
          </p>
          <Link className="btn" to="/me/complaints/new">Raise a complaint</Link>
        </section>
        <section className="card">
          <h2>Talk anonymously</h2>
          <p className="muted">
            Not sure yet? Chat with a Case Handler. They see a random code name,
            not your name.
          </p>
          <Link className="btn btn-secondary" to="/me/chats">Open chats</Link>
        </section>
      </div>
    </>
  )
}
