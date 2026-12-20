// Small shared form pieces, so every page shows errors the same way.

export function ErrorBox({ error }) {
  if (!error) return null
  // role="alert" makes screen readers announce the server's message.
  return <p className="error" role="alert">{error}</p>
}

export function Field({ label, hint, id, ...input }) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <input id={id} {...input} />
      {hint && <small className="muted">{hint}</small>}
    </div>
  )
}

export function TextArea({ label, hint, id, rows = 4, ...input }) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <textarea id={id} rows={rows} {...input} />
      {hint && <small className="muted">{hint}</small>}
    </div>
  )
}
