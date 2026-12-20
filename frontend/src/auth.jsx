import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { api, setUnauthorizedHandler } from './api.js'

// Who is logged in. The cookie is HttpOnly, so JavaScript can't read it:
// GET /api/me is the only way to know, and the server stays the authority.
// user: undefined = still checking, null = logged out, object = logged in.
const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(undefined)

  useEffect(() => {
    setUnauthorizedHandler(() => setUser(null))
    api('/me')
      .then(setUser)
      .catch(() => setUser(null))
  }, [])

  const login = useCallback(async (email, password) => {
    const u = await api('/login', { method: 'POST', body: { email, password } })
    setUser(u)
    return u
  }, [])

  const logout = useCallback(async () => {
    try {
      await api('/logout', { method: 'POST' })
    } finally {
      // Even if the call fails, forget the user here; the cookie expires anyway.
      setUser(null)
    }
  }, [])

  const value = useMemo(() => ({ user, setUser, login, logout }), [user, login, logout])
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

export function useAuth() {
  return useContext(AuthContext)
}

// Each role has exactly one home. Used after login, register and password change.
export function homeFor(user) {
  if (!user) return '/login'
  if (user.must_change_password) return '/change-password'
  return { admin: '/admin', handler: '/handler', user: '/me' }[user.role] ?? '/login'
}
