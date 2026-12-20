import { Link } from 'react-router'

export default function NotFound() {
  return (
    <main className="auth-page">
      <div className="card narrow">
        <h1>Page not found</h1>
        <p><Link to="/">Go to your home page</Link></p>
      </div>
    </main>
  )
}
