import { BrowserRouter, Navigate, Route, Routes, useLocation } from 'react-router'
import { AuthProvider, homeFor, useAuth } from './auth.jsx'
import Layout from './components/Layout.jsx'
import Login from './pages/Login.jsx'
import Join from './pages/Join.jsx'
import ChangePassword from './pages/ChangePassword.jsx'
import UserArea from './pages/user/UserArea.jsx'
import HandlerArea from './pages/handler/HandlerArea.jsx'
import AdminArea from './pages/admin/AdminArea.jsx'
import NotFound from './pages/NotFound.jsx'

export default function App() {
  return (
    <AuthProvider>
      <BrowserRouter>
        <Routes>
          <Route path="/login" element={<PublicOnly><Login /></PublicOnly>} />
          <Route path="/join/:token" element={<PublicOnly><Join /></PublicOnly>} />

          <Route element={<Layout />}>
            <Route path="/change-password" element={<RequireAuth><ChangePassword /></RequireAuth>} />
            <Route path="/me/*" element={<RequireRole role="user"><UserArea /></RequireRole>} />
            <Route path="/handler/*" element={<RequireRole role="handler"><HandlerArea /></RequireRole>} />
            <Route path="/admin/*" element={<RequireRole role="admin"><AdminArea /></RequireRole>} />
          </Route>

          <Route path="/" element={<Home />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </BrowserRouter>
    </AuthProvider>
  )
}

function Checking() {
  return <p className="center muted" role="status">Loading…</p>
}

// "/" just forwards everyone to the right place.
function Home() {
  const { user } = useAuth()
  if (user === undefined) return <Checking />
  return <Navigate to={homeFor(user)} replace />
}

// Login and join pages: a logged-in person is sent to their own area.
function PublicOnly({ children }) {
  const { user } = useAuth()
  if (user === undefined) return <Checking />
  if (user) return <Navigate to={homeFor(user)} replace />
  return children
}

function RequireAuth({ children }) {
  const { user } = useAuth()
  const location = useLocation()
  if (user === undefined) return <Checking />
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  return children
}

// Order matters: logged in → password changed → right role.
// A temporary password blocks every area, not just the first page,
// so typing /handler in the address bar still lands on /change-password.
// (The API enforces the same rules; this only keeps the screens honest.)
function RequireRole({ role, children }) {
  const { user } = useAuth()
  const location = useLocation()
  if (user === undefined) return <Checking />
  if (!user) return <Navigate to="/login" replace state={{ from: location.pathname }} />
  if (user.must_change_password) return <Navigate to="/change-password" replace />
  if (user.role !== role) return <Navigate to={homeFor(user)} replace />
  return children
}
