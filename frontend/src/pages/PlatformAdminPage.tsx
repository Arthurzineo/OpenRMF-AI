import { type FormEvent, useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { useAuth } from '../context/AuthContext';
import { ApiError, apiClient } from '../lib/apiClient';

type Role = 'owner' | 'operator' | 'auditor';
interface PlatformOrg {
  id: string;
  name: string;
  slug: string;
  status: 'pending_activation' | 'active' | 'suspended';
  members_band: string;
  projects_band: string;
  has_admin: boolean;
  as_of: string;
}
interface Summary {
  organizations: number;
  active: number;
  pending: number;
  suspended: number;
  delivery_pending: number;
  delivery_failed: number;
  as_of: string;
}
interface AuditEvent {
  id: string;
  action: string;
  entity_type: string;
  entity_id: string | null;
  reason_code?: string;
  created_at: string;
}
interface PageMeta {
  page: number;
  total_pages: number;
}

function message(error: unknown): string {
  return error instanceof ApiError
    ? error.message
    : 'Operation could not be completed. Try again.';
}

export function PlatformAdminPage() {
  const { logout } = useAuth();
  const [role, setRole] = useState<Role | null>(null);
  const [denied, setDenied] = useState(false);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [summary, setSummary] = useState<Summary | null>(null);
  const [orgs, setOrgs] = useState<PlatformOrg[]>([]);
  const [audit, setAudit] = useState<AuditEvent[]>([]);
  const [page, setPage] = useState(1);
  const [totalPages, setTotalPages] = useState(1);
  const [auditPage, setAuditPage] = useState(1);
  const [totalAuditPages, setTotalAuditPages] = useState(1);
  const [name, setName] = useState('');
  const [adminEmail, setAdminEmail] = useState('');
  const [busy, setBusy] = useState(false);
  const [pendingStatus, setPendingStatus] = useState<{
    orgId: string;
    kind: 'suspend' | 'resume';
  } | null>(null);
  const [reasonCode, setReasonCode] = useState('');
  const [notice, setNotice] = useState<string | null>(null);
  const [createKey, setCreateKey] = useState(() => crypto.randomUUID());

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const identity = await apiClient.get<{ role: Role }>('/platform/me');
      if (!identity) throw new Error('Missing platform identity');
      setRole(identity.role);
      const [metrics, list, events] = await Promise.all([
        apiClient.get<Summary>('/platform/summary'),
        apiClient.withMeta.get<PlatformOrg[]>(
          `/platform/organizations?page=${page}&page_size=20`,
        ),
        identity.role !== 'operator'
          ? apiClient.withMeta.get<AuditEvent[]>(
              `/platform/audit?page=${auditPage}&page_size=20`,
            )
          : Promise.resolve(null),
      ]);
      setSummary(metrics);
      setOrgs(list?.data ?? []);
      setTotalPages(
        Math.max(1, (list?.meta as PageMeta | undefined)?.total_pages ?? 1),
      );
      setAudit(events?.data ?? []);
      setTotalAuditPages(
        Math.max(1, (events?.meta as PageMeta | undefined)?.total_pages ?? 1),
      );
    } catch (caught) {
      if (
        caught instanceof ApiError &&
        (caught.status === 403 || caught.status === 404)
      )
        setDenied(true);
      else setError(message(caught));
    } finally {
      setLoading(false);
    }
  }, [page, auditPage]);

  useEffect(() => {
    const timer = window.setTimeout(() => void load(), 0);
    return () => window.clearTimeout(timer);
  }, [load]);

  async function createOrganization(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setBusy(true);
    setNotice(null);
    setError(null);
    try {
      await apiClient.post(
        '/platform/organizations',
        { name, admin_email: adminEmail },
        { headers: { 'Idempotency-Key': createKey } },
      );
      setName('');
      setAdminEmail('');
      setCreateKey(crypto.randomUUID());
      setNotice(
        'Institution created pending activation. The first administrator invitation is queued for delivery.',
      );
      await load();
    } catch (caught) {
      setError(message(caught));
    } finally {
      setBusy(false);
    }
  }

  async function action(
    org: PlatformOrg,
    kind: 'resend' | 'suspend' | 'resume',
    reason?: string,
  ) {
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const path = kind === 'resend' ? `invitations/resend` : kind;
      await apiClient.post(
        `/platform/organizations/${org.id}/${path}`,
        kind === 'resend' ? undefined : { reason_code: reason },
      );
      setPendingStatus(null);
      setReasonCode('');
      setNotice(
        kind === 'resend'
          ? 'New invitation queued; previous invitation revoked.'
          : `Institution ${kind === 'suspend' ? 'suspended' : 'resumed'}.`,
      );
      await load();
    } catch (caught) {
      setError(
        kind === 'resend' && caught instanceof ApiError && caught.status === 409
          ? 'Check that activation is still pending and wait at least 5 minutes between invitations.'
          : message(caught),
      );
    } finally {
      setBusy(false);
    }
  }

  if (denied)
    return (
      <main className="wf">
        <h1>Platform access denied</h1>
        <p>This account has no platform operator permission.</p>
        <Link to="/dashboard">Return to workspace</Link>
      </main>
    );
  return (
    <main className="wf platform-admin">
      <header className="platform-admin-header">
        <div>
          <p className="label">OpenRMF AI / Platform</p>
          <h1 className="h1">Institution administration</h1>
          <p className="muted">
            Only institutional metadata and banded activity are shown. No tenant
            content is available here.
          </p>
        </div>
        <div>
          <span className="badge">{role ?? 'Checking access'}</span>{' '}
          <Link className="btn sm" to="/dashboard">
            Workspace
          </Link>{' '}
          <button className="btn sm" onClick={logout} type="button">
            Log out
          </button>
        </div>
      </header>
      {loading && !summary ? (
        <p role="status">Loading platform information…</p>
      ) : null}
      {error ? (
        <div role="alert" className="login-error">
          {error}{' '}
          <button className="btn sm" onClick={() => void load()} type="button">
            Retry
          </button>
        </div>
      ) : null}
      {notice ? <p role="status">{notice}</p> : null}
      {summary ? (
        <section
          aria-label="Platform totals"
          className="platform-admin-metrics"
        >
          <div className="card">
            <strong>{summary.organizations}</strong>
            <span>Institutions</span>
          </div>
          <div className="card">
            <strong>{summary.active}</strong>
            <span>Active</span>
          </div>
          <div className="card">
            <strong>{summary.pending}</strong>
            <span>Pending activation</span>
          </div>
          <div className="card">
            <strong>{summary.suspended}</strong>
            <span>Suspended</span>
          </div>
          <div className="card">
            <strong>{summary.delivery_pending}</strong>
            <span>Invitations awaiting delivery</span>
          </div>
          <div className="card">
            <strong>{summary.delivery_failed}</strong>
            <span>Invitation delivery retries</span>
          </div>
        </section>
      ) : null}
      {role !== 'auditor' && role ? (
        <section className="card" aria-labelledby="platform-create-title">
          <h2 id="platform-create-title">Register institution</h2>
          <p className="muted">
            Creates a pending institution and queues an invitation for its first
            administrator.
          </p>
          <form
            onSubmit={(event) => void createOrganization(event)}
            className="platform-admin-form"
          >
            <label>
              Institution name
              <input
                className="inp"
                value={name}
                onChange={(event) => setName(event.target.value)}
                minLength={2}
                maxLength={200}
                required
              />
            </label>
            <label>
              First administrator email
              <input
                className="inp"
                type="email"
                value={adminEmail}
                onChange={(event) => setAdminEmail(event.target.value)}
                required
              />
            </label>
            <button className="btn acc" disabled={busy} type="submit">
              Create and invite
            </button>
          </form>
        </section>
      ) : null}
      {role ? (
        <section className="card" aria-labelledby="platform-orgs-title">
          <h2 id="platform-orgs-title">Institutions</h2>
          {orgs.length === 0 && !loading ? (
            <p>No institutions on this page.</p>
          ) : null}
          <div className="platform-admin-list">
            {orgs.map((org) => (
              <article className="platform-admin-org" key={org.id}>
                <div>
                  <h3>{org.name}</h3>
                  <p className="muted mono">{org.slug}</p>
                  <p>
                    Status: <strong>{org.status.replace('_', ' ')}</strong>
                  </p>
                  <p>
                    Members: {org.members_band} · Projects: {org.projects_band}{' '}
                    · Active admin: {org.has_admin ? 'yes' : 'no'}
                  </p>
                </div>
                {role !== 'auditor' ? (
                  <div className="platform-admin-actions">
                    {org.status === 'pending_activation' ? (
                      <button
                        className="btn sm"
                        disabled={busy}
                        onClick={() => void action(org, 'resend')}
                        type="button"
                      >
                        Resend invitation
                      </button>
                    ) : null}
                    {org.status === 'active' ? (
                      <button
                        className="btn sm"
                        disabled={busy}
                        onClick={() => {
                          setPendingStatus({ orgId: org.id, kind: 'suspend' });
                          setReasonCode('');
                        }}
                        type="button"
                      >
                        Suspend
                      </button>
                    ) : null}
                    {org.status === 'suspended' ? (
                      <button
                        className="btn sm"
                        disabled={busy}
                        onClick={() => {
                          setPendingStatus({ orgId: org.id, kind: 'resume' });
                          setReasonCode('');
                        }}
                        type="button"
                      >
                        Resume
                      </button>
                    ) : null}
                    {pendingStatus?.orgId === org.id ? (
                      <form
                        onSubmit={(event) => {
                          event.preventDefault();
                          if (reasonCode)
                            void action(org, pendingStatus.kind, reasonCode);
                        }}
                      >
                        <p>
                          {pendingStatus.kind === 'suspend'
                            ? 'Suspend'
                            : 'Resume'}{' '}
                          {org.name}?
                        </p>
                        <label>
                          Reason for status change
                          <select
                            className="inp"
                            value={reasonCode}
                            onChange={(event) =>
                              setReasonCode(event.target.value)
                            }
                            required
                          >
                            <option value="">Select a reason</option>
                            <option value="request">Institution request</option>
                            <option value="policy">Policy decision</option>
                            <option value="operational">
                              Operational issue
                            </option>
                          </select>
                        </label>
                        <button
                          className="btn sm"
                          disabled={busy}
                          type="submit"
                        >
                          Confirm {pendingStatus.kind}
                        </button>{' '}
                        <button
                          className="btn sm"
                          disabled={busy}
                          onClick={() => setPendingStatus(null)}
                          type="button"
                        >
                          Cancel
                        </button>
                      </form>
                    ) : null}
                  </div>
                ) : null}
              </article>
            ))}
          </div>
          <nav
            aria-label="Institution pages"
            className="platform-admin-pagination"
          >
            <button
              className="btn sm"
              disabled={page <= 1 || loading}
              onClick={() => setPage(page - 1)}
              type="button"
            >
              Previous
            </button>
            <span>
              Page {page} of {totalPages}
            </span>
            <button
              className="btn sm"
              disabled={page >= totalPages || loading}
              onClick={() => setPage(page + 1)}
              type="button"
            >
              Next
            </button>
          </nav>
        </section>
      ) : null}
      {role !== 'operator' && role ? (
        <section className="card" aria-labelledby="platform-audit-title">
          <h2 id="platform-audit-title">Recent platform changes</h2>
          {audit.length === 0 ? (
            <p>No platform changes found.</p>
          ) : (
            <ul>
              {audit.map((item) => (
                <li key={item.id}>
                  {new Date(item.created_at).toLocaleString()} — {item.action} (
                  {item.entity_type})
                  {item.reason_code ? ` — ${item.reason_code}` : ''}
                </li>
              ))}
            </ul>
          )}
          <nav
            aria-label="Platform audit pages"
            className="platform-admin-pagination"
          >
            <button
              className="btn sm"
              disabled={auditPage <= 1 || loading}
              onClick={() => setAuditPage(auditPage - 1)}
              type="button"
            >
              Previous
            </button>
            <span>
              Page {auditPage} of {totalAuditPages}
            </span>
            <button
              className="btn sm"
              disabled={auditPage >= totalAuditPages || loading}
              onClick={() => setAuditPage(auditPage + 1)}
              type="button"
            >
              Next
            </button>
          </nav>
        </section>
      ) : null}
    </main>
  );
}
