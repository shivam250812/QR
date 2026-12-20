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

// limit: the server's maximum, in characters. Deliberately not maxLength:
// the browser silently cuts pasted text at maxLength (losing the end of a
// complaint without a word), and it counts emoji and some Indian-script
// characters as 2 while the server counts 1. Instead we show a counter
// near the limit and let the server's message explain if it's over.
export function TextArea({ label, hint, id, rows = 4, limit, value, ...input }) {
  const count = limit ? [...(value ?? '')].length : 0 // characters, as the server counts
  const showCount = limit && count > limit * 0.8
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      <textarea id={id} rows={rows} value={value} aria-describedby={showCount ? `${id}-count` : undefined} {...input} />
      {hint && <small className="muted">{hint}</small>}
      {showCount && (
        <small id={`${id}-count`} className={count > limit ? 'over' : 'muted'} aria-live="polite">
          {count.toLocaleString()} / {limit.toLocaleString()} characters
          {count > limit && ` (${(count - limit).toLocaleString()} too many)`}
        </small>
      )}
    </div>
  )
}
