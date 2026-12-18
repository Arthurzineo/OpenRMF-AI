import { type FormEvent, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { CircleHero } from '../components/CircleHero/CircleHero';
import { useAuth } from '../context/AuthContext';
import { ApiError, apiClient } from '../lib/apiClient';

interface RegisterResponse {
  user_id: string;
  organization_id: string;
}

const registrationErrorMessage =
  'Unable to complete registration. Try another email or sign in to an existing workspace.';

export function RegisterPage() {
  const { loading, login } = useAuth();
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [organizationName, setOrganizationName] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [registrationEnabled, setRegistrationEnabled] = useState(false);
  useEffect(() => {
    let active = true;
    void apiClient
      .get<{ public_registration: boolean }>('/auth/capabilities')
      .then((value) => {
        if (active) setRegistrationEnabled(value?.public_registration === true);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError(null);
    setSubmitting(true);

    try {
      await apiClient.post<RegisterResponse>('/auth/register', {
        name,
        email,
        password,
        organization_name: organizationName,
      });
      await login(email, password);
    } catch (caught) {
      if (caught instanceof ApiError && caught.status === 409) {
        setError(registrationErrorMessage);
      } else {
        setError(
          caught instanceof ApiError
            ? caught.message
            : 'Unable to create workspace.',
        );
      }
    } finally {
      setSubmitting(false);
    }
  }

  const isDisabled = loading || submitting;

  if (!registrationEnabled)
    return (
      <main className="wf auth-page">
        <section className="card org-select-card">
          <h1>Public registration unavailable</h1>
          <p>
            New institutions are created through platform administration and
            invitation.
          </p>
          <Link to="/login">Sign in</Link>
        </section>
      </main>
    );

  return (
    <main className="wf auth-page">
      <section className="auth-shell" aria-labelledby="register-title">
        <div className="auth-panel">
          <div className="auth-brand">
            <div className="auth-brand-mark" aria-hidden="true">
              <span />
            </div>
            <div>
              <div className="auth-brand-name">OpenRMF AI</div>
              <div className="dim mono">open source / NIST AI RMF</div>
            </div>
          </div>
          <h1 className="h1 auth-title" id="register-title">
            Create your workspace
          </h1>
          <p className="muted auth-copy">
            Start with an admin account and the organization that will own your
            AI risk program.
          </p>
          <form className="login-form" onSubmit={handleSubmit}>
            <label className="login-field">
              <span className="label">Name</span>
              <input
                autoComplete="name"
                className="inp"
                disabled={isDisabled}
                onChange={(event) => setName(event.target.value)}
                placeholder="Jane Doe"
                required
                type="text"
                value={name}
              />
            </label>
            <label className="login-field">
              <span className="label">Email</span>
              <input
                autoComplete="email"
                className="inp"
                disabled={isDisabled}
                onChange={(event) => setEmail(event.target.value)}
                placeholder="you@org.com"
                required
                type="email"
                value={email}
              />
            </label>
            <label className="login-field">
              <span className="label">Password</span>
              <input
                autoComplete="new-password"
                className="inp"
                disabled={isDisabled}
                onChange={(event) => setPassword(event.target.value)}
                placeholder="********"
                required
                type="password"
                value={password}
              />
            </label>
            <label className="login-field">
              <span className="label">Organization</span>
              <input
                autoComplete="organization"
                className="inp"
                disabled={isDisabled}
                onChange={(event) => setOrganizationName(event.target.value)}
                placeholder="Acme RMF"
                required
                type="text"
                value={organizationName}
              />
            </label>
            {error ? (
              <p className="login-error" role="alert">
                {error}
              </p>
            ) : null}
            <button
              className="btn acc auth-submit"
              disabled={isDisabled}
              type="submit"
            >
              {submitting ? 'Creating workspace...' : 'Create workspace'}
            </button>
          </form>
          <div className="auth-secondary-action">
            <span className="dim">Already have a workspace?</span>
            <Link to="/login">Sign in</Link>
          </div>
        </div>
        <aside className="auth-visual" aria-label="AI RMF functions">
          <CircleHero size={280} />
          <div className="mono dim auth-visual-caption">
            GOVERN / MAP / MEASURE / MANAGE
          </div>
        </aside>
      </section>
    </main>
  );
}
