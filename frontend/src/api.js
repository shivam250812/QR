// The one place the frontend talks to the Go API.
//
// - Always JSON: POSTs always carry a JSON body ({} when there's nothing to
//   send), because the API refuses any POST that isn't application/json.
//   That refusal is also our CSRF guard, so we never send forms.
// - Always the session cookie: credentials 'same-origin'. The Vite proxy (dev)
//   and a same-host deploy keep the API on our origin, so no CORS is needed.
// - Always a readable error: the API answers {"error": "..."} written for
//   people, so ApiError.message is that text, ready to show as-is.

export class ApiError extends Error {
  constructor(status, message) {
    super(message)
    this.status = status
  }
}

// Called on any 401 so the app can drop the stale user and go to login.
let onUnauthorized = () => {}
export function setUnauthorizedHandler(fn) {
  onUnauthorized = fn
}

export async function api(path, { method = 'GET', body } = {}) {
  const init = {
    method,
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  }
  if (method !== 'GET') {
    init.headers['Content-Type'] = 'application/json'
    init.body = JSON.stringify(body ?? {})
  }

  let res
  try {
    res = await fetch(`/api${path}`, init)
  } catch {
    throw new ApiError(0, "Can't reach the server. Check your connection and try again.")
  }

  if (res.status === 204) return null

  let data = null
  try {
    data = await res.json()
  } catch {
    // Not JSON: a proxy error page, or the API is down.
  }

  if (!res.ok) {
    // A 401 from login itself means "wrong password", not "session expired".
    if (res.status === 401 && path !== '/login') onUnauthorized()
    const message =
      data?.error ||
      (res.status >= 500
        ? 'Something went wrong on our side. Please try again.'
        : `Request failed (${res.status}).`)
    throw new ApiError(res.status, message)
  }
  return data
}
