import { useEffect, useRef, useState } from 'react'

// Shows a temporary password exactly once. It lives only in React state:
// never in the URL, localStorage or a re-fetchable API (the server keeps only
// a bcrypt hash and sends Cache-Control: no-store). Dismiss it, leave the
// page or reload, and it's gone for good.
export default function OneTimePassword({ account, password, reason, onDismiss }) {
  const [copied, setCopied] = useState(false)
  const [copyFailed, setCopyFailed] = useState(false)
  const ref = useRef(null)

  // Bring it into view: it may appear above where the Admin clicked.
  useEffect(() => {
    ref.current?.scrollIntoView({ block: 'center', behavior: 'smooth' })
    ref.current?.focus()
  }, [])

  async function copy() {
    try {
      await navigator.clipboard.writeText(password)
      setCopied(true)
      setCopyFailed(false)
    } catch {
      setCopyFailed(true) // clipboard needs https or localhost; select by hand
    }
  }

  function dismiss() {
    if (!copied && !window.confirm(
      "You haven't copied the password. Once you close this it can't be shown again; " +
      "you'd have to reset the password. Close anyway?")) return
    onDismiss()
  }

  return (
    <section className="card one-time" ref={ref} tabIndex={-1} aria-labelledby="otp-title">
      <h2 id="otp-title">{reason}</h2>
      <p>
        Temporary password for <strong>{account.name}</strong> ({account.email}):
      </p>
      <div className="otp-row">
        <code className="otp" aria-label="Temporary password">{password}</code>
        <button className="btn" onClick={copy}>{copied ? 'Copied ✓' : 'Copy'}</button>
      </div>
      {copyFailed && <p className="small">Couldn't copy automatically. Select the password and copy it by hand.</p>}
      <p className="otp-warning" role="alert">
        <strong>This password will not be shown again.</strong> Copy it now and give it to
        {' '}{account.name} privately. They'll be asked to
        choose their own password the first time they log in.
      </p>
      {!account.is_active && (
        <p className="small"><strong>This account is deactivated.</strong> Reactivate it, or this password won't let them log in.</p>
      )}
      <button className="btn btn-secondary" onClick={dismiss}>I've copied it. Close</button>
    </section>
  )
}
