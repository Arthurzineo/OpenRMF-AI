import { ObservationImport } from './ObservationImport';
import { useState, type FormEvent } from 'react';
import { apiClient } from '../lib/apiClient';

interface Details {
  kind: string;
  note: string;
  version?: string;
  dimension?: string;
  metric?: string;
  target?: number;
  result?: number;
  comparator?: string;
  severity?: string;
  exception?: boolean;
}
interface Entry {
  id: string;
  kind: string;
  actor_id: string;
  created_at: string;
  due_at?: string;
  details: Details;
  investigated?: boolean;
  overdue?: boolean;
  current?: boolean;
}
interface Review {
  controlled: boolean;
  threshold: number;
  above: boolean;
  blockers: string[];
  decision: Entry | null;
  incidents: Entry[];
  history: Entry[];
  risks: {
    id: string;
    title: string;
    inherent_score: number | null;
    residual_score: number | null;
  }[];
}
const names: Record<string, string> = {
  test: 'Record TEVV result',
  submit: 'Request production approval',
  approve: 'Approve and mark in production',
  reject: 'Reject request',
  incident: 'Report incident',
  investigate: 'Record investigation',
  resolve: 'Resolve incident',
  suspend: 'Suspend project',
  monitor: 'Record monitoring review',
};
export function OperationalReview({
  id,
  canWrite,
  canDecide,
  reload,
}: {
  id: string;
  canWrite: boolean;
  canDecide: boolean;
  reload: () => void;
}) {
  const [state, setState] = useState<Review | null>(null);
  const [kind, setKind] = useState('test');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const path = '/projects/' + id + '/operations';
  async function refresh() {
    setBusy(true);
    setError('');
    try {
      setState(await apiClient.get<Review>(path));
    } catch {
      setError('Unable to load operational review.');
      setState(null);
    } finally {
      setBusy(false);
    }
  }
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const form = e.currentTarget;
    const body: Record<string, unknown> = { kind };
    new FormData(form).forEach((v, k) => {
      body[k] = ['target', 'result', 'days'].includes(k)
        ? Number(v)
        : k === 'exception'
          ? true
          : v;
    });
    if (kind === 'approve' || kind === 'reject')
      body.reference = state?.decision?.id;
    setBusy(true);
    setError('');
    try {
      await apiClient.post(path, body);
      form.reset();
      setKind('test');
      if (kind === 'approve' || kind === 'suspend') reload();
      await refresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Unable to record event.');
      setBusy(false);
    }
  }
  return (
    <details
      className="card operations"
      onToggle={(e) => {
        if (e.currentTarget.open) void refresh();
      }}
    >
      <summary>
        <strong>Operational review</strong>
      </summary>
      {busy && <p role="status">Updating review…</p>}
      {error && <p role="alert">{error}</p>}
      {state && (
        <>
          <p>
            {state.controlled
              ? 'Controlled release · independent approval required'
              : 'Inventory mode · activate a positive risk appetite policy to enforce release controls'}{' '}
            · Limit: {state.threshold || 'not set'}
          </p>
          {state.decision && (
            <p>
              Latest decision: <strong>{state.decision.kind}</strong> ·{' '}
              {state.decision.details.version}{' '}
              {state.decision.due_at &&
                ' · Review by ' +
                  new Date(state.decision.due_at).toLocaleDateString()}{' '}
              {['approve', 'submit'].includes(state.decision.kind) &&
                !state.decision.current &&
                ' · Expired or context changed — reassess'}
            </p>
          )}
          {state.blockers.includes(
            'Complete or approve the active MAP assessment.',
          ) && (
            <p>
              MAP requires purpose, context, indirect users, benefits, non-AI
              alternatives, impacts, limitations and human oversight.
            </p>
          )}
          <ul>
            {state.blockers.map((b) => (
              <li key={b}>{b}</li>
            ))}
          </ul>
          {state.risks.map((r) => (
            <p key={r.id}>
              <a href={'/risks/' + r.id}>{r.title}</a> · Inherent:{' '}
              {r.inherent_score ?? '—'} → residual: {r.residual_score ?? '—'}
            </p>
          ))}
          {state.above && (
            <p>
              Residual risk exceeds policy. Explicit exception and independent
              approval required.
            </p>
          )}
          {state.incidents.map((i) => (
            <p key={i.id}>
              <strong>
                {i.details.severity} · {i.overdue ? 'Overdue' : 'Open'} ·{' '}
                {i.investigated ? 'Investigated' : 'Awaiting investigation'}
              </strong>{' '}
              {i.details.note} · Due:{' '}
              {i.due_at && new Date(i.due_at).toLocaleString()}
            </p>
          ))}
          {canWrite && (
            <form onSubmit={save}>
              <label>
                Operational event
                <select
                  className="inp"
                  value={kind}
                  onChange={(e) => setKind(e.target.value)}
                >
                  {Object.entries(names)
                    .filter(
                      ([k]) =>
                        (canDecide ||
                          !['approve', 'reject', 'resolve', 'suspend'].includes(
                            k,
                          )) &&
                        (!['approve', 'reject'].includes(k) ||
                          state.decision?.kind === 'submit') &&
                        (!['investigate', 'resolve'].includes(k) ||
                          state.incidents.length > 0),
                    )
                    .map(([k, label]) => (
                      <option key={k} value={k}>
                        {label}
                      </option>
                    ))}
                </select>
              </label>
              <fieldset key={kind} disabled={busy}>
                {['test', 'monitor'].includes(kind) && (
                  <ObservationImport monitor={kind === 'monitor'} />
                )}
                {['test', 'submit'].includes(kind) && (
                  <label>
                    Model version
                    <input
                      className="inp"
                      name="version"
                      required
                      maxLength={120}
                    />
                  </label>
                )}
                {kind === 'test' && (
                  <>
                    <label>
                      Dimension
                      <select className="inp" name="dimension">
                        {[
                          'bias',
                          'robustness',
                          'privacy',
                          'security',
                          'performance',
                        ].map((x) => (
                          <option key={x}>{x}</option>
                        ))}
                      </select>
                    </label>
                    <label>
                      Metric and unit
                      <input
                        className="inp"
                        name="metric"
                        required
                        maxLength={240}
                      />
                    </label>
                    <label>
                      Acceptance rule
                      <select className="inp" name="comparator">
                        <option value="min">Minimum</option>
                        <option value="max">Maximum</option>
                      </select>
                    </label>
                    <label>
                      Target
                      <input
                        className="inp"
                        type="number"
                        step="any"
                        name="target"
                        required
                      />
                    </label>
                    <label>
                      Observed value
                      <input
                        className="inp"
                        type="number"
                        step="any"
                        name="result"
                        required
                      />
                    </label>
                  </>
                )}
                {kind === 'submit' && (
                  <label>
                    Validity in days from submission
                    <input
                      className="inp"
                      type="number"
                      name="days"
                      required
                      min={1}
                      max={365}
                      defaultValue={30}
                    />
                  </label>
                )}
                {state.above && ['submit', 'approve'].includes(kind) && (
                  <label>
                    <input type="checkbox" name="exception" required /> I
                    explicitly acknowledge the above-limit residual risk.
                    Explain the exception below.
                  </label>
                )}
                {kind === 'incident' && (
                  <label>
                    Incident severity
                    <select className="inp" name="severity">
                      {['critical', 'high', 'medium', 'low'].map((x) => (
                        <option key={x}>{x}</option>
                      ))}
                    </select>
                  </label>
                )}
                {['investigate', 'resolve'].includes(kind) && (
                  <label>
                    Open incident
                    <select className="inp" name="reference" required>
                      {state.incidents.map((i) => (
                        <option key={i.id} value={i.id}>
                          {i.details.note}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                <label>
                  {kind === 'investigate'
                    ? 'Root cause and impact'
                    : kind === 'resolve'
                      ? 'Corrective actions and validation'
                      : kind === 'test'
                        ? 'Test method, data and limitations'
                        : 'Rationale and follow-up'}
                  <textarea
                    className="inp"
                    name="note"
                    required
                    minLength={5}
                    maxLength={3000}
                  />
                </label>
                <button className="btn" disabled={busy}>
                  {names[kind]}
                </button>
              </fieldset>
            </form>
          )}
          <h3>Latest 50 events</h3>
          {state.history.map((h) => (
            <article key={h.id}>
              <strong>
                {h.kind} · {h.details.version} {h.details.dimension}{' '}
                {h.details.exception ? ' · Exception' : ''}
              </strong>{' '}
              · {new Date(h.created_at).toLocaleString()} ·{' '}
              {h.actor_id.slice(0, 8)}
              {h.details.metric && (
                <p>
                  {h.details.metric}: {h.details.result} ({h.details.comparator}{' '}
                  {h.details.target})
                </p>
              )}
              <p>{h.details.note}</p>
            </article>
          ))}
        </>
      )}
    </details>
  );
}
