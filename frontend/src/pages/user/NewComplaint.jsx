import { useState } from 'react'
import { Link, useNavigate } from 'react-router'
import { api } from '../../api.js'
import { HARASSMENT_TYPES, looksLate, todayYMD } from '../../complaints.js'
import { ErrorBox, Field, TextArea } from '../../components/Form.jsx'

const empty = {
  incident_date: '',
  location: '',
  harassment_types: [],
  description: '',
  respondent_name: '',
  respondent_role: '',
  witnesses: '',
  is_ongoing: false,
}

export default function NewComplaint() {
  const navigate = useNavigate()
  const [form, setForm] = useState(empty)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const set = (key) => (e) => setForm({ ...form, [key]: e.target.value })
  const toggleType = (key) =>
    setForm({
      ...form,
      harassment_types: form.harassment_types.includes(key)
        ? form.harassment_types.filter((k) => k !== key)
        : [...form.harassment_types, key],
    })

  // Shown as soon as the date and the "still happening" box say so,
  // so the person knows before they submit. Submitting stays allowed.
  const late = looksLate(form.incident_date, form.is_ongoing)

  async function handleSubmit(e) {
    e.preventDefault()
    setError('')
    setBusy(true)
    try {
      const blankToNull = (s) => s.trim() || null
      const res = await api('/complaints', {
        method: 'POST',
        body: {
          ...form,
          respondent_name: blankToNull(form.respondent_name),
          respondent_role: blankToNull(form.respondent_role),
          witnesses: blankToNull(form.witnesses),
        },
      })
      navigate(`/me/complaints/${res.complaint.id}`, { replace: true, state: { justFiled: true } })
    } catch (err) {
      setError(err.message)
      setBusy(false)
      // Long form on a phone: make sure the error is seen.
      requestAnimationFrame(() => document.querySelector('[role=alert]')?.scrollIntoView({ block: 'center' }))
    }
  }

  return (
    <>
      <p><Link to="/me/complaints">← My complaints</Link></p>
      <h1>Raise a complaint</h1>
      <p className="muted">
        This goes to the Internal Committee's Case Handlers, with your name. Only
        Case Handlers can read it; your Admin can't.
      </p>

      <form className="card" onSubmit={handleSubmit} noValidate>
        <Field id="incident_date" label="When did it happen?" type="date" required max={todayYMD()}
          hint="If it happened more than once, the date of the most recent incident."
          value={form.incident_date} onChange={set('incident_date')} />

        <label className="check">
          <input type="checkbox" checked={form.is_ongoing}
            onChange={(e) => setForm({ ...form, is_ongoing: e.target.checked })} />
          It is still happening
        </label>

        {late && (
          <div className="notice" role="status">
            <strong>This is more than 3 months ago.</strong> The PoSH Act asks for complaints
            within 3 months of the last incident, but the Internal Committee can accept a
            later one if something stopped you from filing sooner. You can still submit,
            and you can add a note afterwards explaining the delay.
          </div>
        )}

        <Field id="location" label="Where did it happen?" required maxLength={500}
          placeholder="e.g. 3rd floor meeting room, a work trip, online chat"
          value={form.location} onChange={set('location')} />

        <fieldset className="field">
          <legend>What happened? Choose all that apply.</legend>
          {HARASSMENT_TYPES.map((t) => (
            <label key={t.key} className="check">
              <input type="checkbox" checked={form.harassment_types.includes(t.key)}
                onChange={() => toggleType(t.key)} />
              {t.label}
            </label>
          ))}
        </fieldset>

        <TextArea id="description" label="Describe what happened" rows={6} maxLength={10000}
          hint="In your own words. Include anything you think matters."
          value={form.description} onChange={set('description')} />

        <h2>The person involved (optional)</h2>
        <div className="row">
          <Field id="respondent_name" label="Their name" maxLength={200}
            value={form.respondent_name} onChange={set('respondent_name')} />
          <Field id="respondent_role" label="Their role or team" maxLength={200}
            value={form.respondent_role} onChange={set('respondent_role')} />
        </div>

        <TextArea id="witnesses" label="Witnesses (optional)" rows={3} maxLength={2000}
          hint="Anyone who saw or heard it, or whom you told."
          value={form.witnesses} onChange={set('witnesses')} />

        <ErrorBox error={error} />
        <button className="btn" disabled={busy}>{busy ? 'Submitting…' : 'Submit complaint'}</button>
      </form>
    </>
  )
}
