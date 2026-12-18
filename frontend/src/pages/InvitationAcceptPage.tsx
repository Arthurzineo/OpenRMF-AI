import { type FormEvent, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { ApiError, apiClient } from '../lib/apiClient';

export function InvitationAcceptPage() {
  const [token] = useState(
    () => new URLSearchParams(window.location.hash.slice(1)).get('token') ?? '',
  );
  useEffect(() => {
    if (token) window.history.replaceState(null, '', '/invitations/accept');
  }, [token]);
  const [email, setEmail] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [accepted, setAccepted] = useState(false);
  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setError(null);
    try {
      await apiClient.post('/invitations/accept', {
        token,
        email,
        name,
        password,
      });
      setPassword('');
      setAccepted(true);
      window.history.replaceState(null, '', '/invitations/accept');
    } catch (caught) {
      setError(
        caught instanceof ApiError
          ? caught.message
          : 'Could not accept invitation.',
      );
    } finally {
      setBusy(false);
    }
  }
  return (
    <main className="wf auth-page">
      <section
        className="card org-select-card"
        aria-labelledby="invitation-title"
      >
        <h1 className="h1" id="invitation-title">
          Accept administrator invitation
        </h1>
        {accepted ? (
          <p role="status">
            Institution activated. <Link to="/login">Sign in</Link> to continue.
          </p>
        ) : (
          <>
            <p className="muted">
              Use the invited email address. If you already have an account,
              enter its current password.
            </p>
            {!token ? (
              <p role="alert">
                The invitation link has no token. Request a new invitation.
              </p>
            ) : (
              <form
                onSubmit={(event) => void submit(event)}
                className="login-form"
              >
                <label>
                  Email
                  <input
                    className="inp"
                    type="email"
                    autoComplete="email"
                    value={email}
                    onChange={(event) => setEmail(event.target.value)}
                    required
                  />
                </label>
                <label>
                  Name
                  <input
                    className="inp"
                    autoComplete="name"
                    value={name}
                    onChange={(event) => setName(event.target.value)}
                    required
                  />
                </label>
                <label>
                  Password
                  <input
                    className="inp"
                    type="password"
                    autoComplete="new-password"
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                    required
                  />
                </label>
                {error ? <p role="alert">{error}</p> : null}
                <button className="btn acc" disabled={busy} type="submit">
                  {busy ? 'Activating…' : 'Activate institution'}
                </button>
              </form>
            )}
          </>
        )}
      </section>
    </main>
  );
}
