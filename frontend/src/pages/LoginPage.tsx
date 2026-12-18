import { type FormEvent, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { CircleHero } from '../components/CircleHero/CircleHero';
import { useAuth } from '../context/AuthContext';
import { ApiError, apiClient } from '../lib/apiClient';

export function LoginPage() {
  const { login, loading } = useAuth();
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [enterprise, setEnterprise] = useState(false);
  const [publicRegistration, setPublicRegistration] = useState(false);
  useEffect(() => {
    let active = true;
    void apiClient
      .get<{ public_registration: boolean; enterprise_login?: boolean }>(
        '/auth/capabilities',
      )
      .then((value) => {
        if (active) setEnterprise(value?.enterprise_login === true);
        if (active) setPublicRegistration(value?.public_registration === true);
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
      await login(email, password);
    } catch (caught) {
      setError(
        caught instanceof ApiError ? caught.message : 'Unable to log in.',
      );
    } finally {
      setSubmitting(false);
    }
  }

  const isDisabled = loading || submitting;

  return (
    <main className="wf auth-page">
      <section className="auth-shell" aria-labelledby="login-title">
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
          <h1 className="h1 auth-title" id="login-title">
            Sign in to your workspace
          </h1>
          <p className="muted auth-copy">
            Operationalize the NIST AI Risk Management Framework - Govern, Map,
            Measure, Manage.
          </p>
          {enterprise ? (
            <a className="btn acc auth-submit" href="/api/v1/auth/oidc/start">
              Continue with enterprise SSO
            </a>
          ) : (
            <form className="login-form" onSubmit={handleSubmit}>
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
                  autoComplete="current-password"
                  className="inp"
                  disabled={isDisabled}
                  onChange={(event) => setPassword(event.target.value)}
                  placeholder="********"
                  required
                  type="password"
                  value={password}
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
                {submitting ? 'Signing in...' : 'Sign in'}
              </button>
            </form>
          )}
          {publicRegistration && (
            <div className="auth-divider">
              <hr />
              <span className="dim mono">OR</span>
              <hr />
            </div>
          )}
          {publicRegistration ? (
            <Link className="btn auth-link-button" to="/register">
              Create new workspace
            </Link>
          ) : null}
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
