import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type ReactNode,
} from 'react';
import { Link } from 'react-router-dom';

import {
  CircleHero,
  type CircleFunction,
} from '../components/CircleHero/CircleHero';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { Skeleton, SkeletonTable } from '../components/feedback/Skeleton';
import { ApiError, apiClient, type ApiMeta } from '../lib/apiClient';
import {
  emptyGroups,
  formatPercentValue,
  averageLevel,
  normalizeGroups,
  toPercent,
  type GroupedProfileItems,
} from './orgProfile/orgProfileModel';
import {
  overallTargetProgress,
  targetProgressByFunction,
} from './orgProfile/orgProfileMetrics';

interface DashboardSummary {
  alerts?: {
    reviews_due: number;
    expiring_evidence: number;
    severity_limit: number;
    above_limit: number;
  };
  projects: {
    total: number;
    in_production: number;
    under_assessment: number;
    high_criticality: number;
  };
  risks: {
    total: number;
    critical: number;
    high: number;
    medium: number;
    low: number;
    without_owner: number;
    overdue_actions: number;
  };
  profile: {
    current_score: number;
    target_score: number;
    progress_percentage: number;
    scores_by_function: Partial<Record<CircleFunction, number>>;
  };
  evidences: {
    total: number;
    pending: number;
    expired: number;
  };
}

interface Metric {
  label: string;
  value: number | string;
}

const SEVERITY_PAGE_SIZE = 3;

type SeverityLabel = 'low' | 'medium' | 'high' | 'critical';

interface DashboardRisk {
  id: string;
  title: string;
  severity?: number | null;
  severity_label?: SeverityLabel | '';
  status: string;
}

interface RisksMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

const severityLabels: Record<SeverityLabel, string> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  critical: 'Critical',
};

const severityBadgeClass: Record<SeverityLabel, string> = {
  low: 'low',
  medium: 'med',
  high: 'high',
  critical: 'crit',
};

const FUNCTION_LABELS: Record<CircleFunction, string> = {
  govern: 'Govern',
  map: 'Map',
  measure: 'Measure',
  manage: 'Manage',
};

const FUNCTION_BADGES: Record<CircleFunction, string> = {
  govern: 'gov',
  map: 'map',
  measure: 'meas',
  manage: 'man',
};

const FUNCTION_COLORS: Record<CircleFunction, string> = {
  govern: 'var(--accent)',
  map: 'var(--green)',
  measure: 'var(--gold)',
  manage: 'var(--navy)',
};

const FUNCTION_ORDER: CircleFunction[] = ['govern', 'map', 'measure', 'manage'];

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'DASHBOARD_UNAVAILABLE',
    message:
      error instanceof Error
        ? error.message
        : 'Could not load the dashboard summary.',
    status: 0,
  });
}

function normalizeRisksMeta(
  meta: ApiMeta | undefined,
  fallbackPage: number,
): RisksMeta {
  const value =
    meta && typeof meta === 'object' ? (meta as Partial<RisksMeta>) : {};

  return {
    page: typeof value.page === 'number' ? value.page : fallbackPage,
    page_size:
      typeof value.page_size === 'number'
        ? value.page_size
        : SEVERITY_PAGE_SIZE,
    total: typeof value.total === 'number' ? value.total : 0,
    total_pages: typeof value.total_pages === 'number' ? value.total_pages : 0,
  };
}

function formatScore(value: number) {
  return value.toFixed(1);
}

function formatStatus(value: string) {
  const spaced = value.replace(/_/g, ' ').trim();
  return spaced ? spaced.charAt(0).toUpperCase() + spaced.slice(1) : value;
}

function scoreToPercent(value: number) {
  return Math.max(0, Math.min(100, (value / 5) * 100));
}

function SummaryCard({
  title,
  value,
  metrics,
  footer,
  to,
}: {
  title: string;
  value: number | string;
  metrics: Metric[];
  footer?: ReactNode;
  to?: string;
}) {
  const content = (
    <>
      <p className="label">{title}</p>
      <div className="dashboard-summary-value">{value}</div>
      <dl className="dashboard-summary-metrics">
        {metrics.map((metric) => (
          <div key={metric.label}>
            <dt>{metric.label}</dt>
            <dd>{metric.value}</dd>
          </div>
        ))}
      </dl>
      {footer}
    </>
  );

  if (to) {
    return (
      <Link
        className="card dashboard-summary-card dashboard-summary-card-link"
        to={to}
      >
        {content}
      </Link>
    );
  }

  return <article className="card dashboard-summary-card">{content}</article>;
}

function ProfileOverallBars({
  loading,
  toTarget,
  toPerfect,
}: {
  loading: boolean;
  toTarget: number | null;
  toPerfect: number;
}) {
  return (
    <div className="dashboard-summary-bars">
      <div className="dashboard-function-bar">
        <div className="dashboard-function-bar-label">
          <span>Progress to target</span>
          <span className="mono">
            {loading ? '...' : formatPercentValue(toTarget)}
          </span>
        </div>
        <div
          className="prg dashboard-function-progress"
          role="progressbar"
          aria-valuenow={toTarget ?? 0}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-label="Overall progress to target"
        >
          <div className="f" style={{ width: `${toTarget ?? 0}%` }} />
        </div>
      </div>
      <div className="dashboard-function-bar">
        <div className="dashboard-function-bar-label dashboard-function-bar-label-secondary">
          <span>% to perfect</span>
          <span className="mono">
            {loading ? '...' : formatPercentValue(toPerfect)}
          </span>
        </div>
        <div
          className="prg dashboard-function-bar-secondary"
          role="progressbar"
          aria-valuenow={toPerfect}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-label="Overall percent to perfect"
        >
          <div className="f" style={{ width: `${toPerfect}%` }} />
        </div>
      </div>
    </div>
  );
}

export function DashboardPage() {
  const [summary, setSummary] = useState<DashboardSummary | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [activeCircleFunction, setActiveCircleFunction] =
    useState<CircleFunction>('govern');
  const [selectedSeverity, setSelectedSeverity] =
    useState<SeverityLabel | null>('critical');
  const [severityPage, setSeverityPage] = useState(1);
  const [severityRisks, setSeverityRisks] = useState<DashboardRisk[]>([]);
  const [severityMeta, setSeverityMeta] = useState<RisksMeta>({
    page: 1,
    page_size: SEVERITY_PAGE_SIZE,
    total: 0,
    total_pages: 0,
  });
  const [severityLoading, setSeverityLoading] = useState(true);
  const [severityError, setSeverityError] = useState<ApiError | null>(null);
  const [profileGroups, setProfileGroups] = useState<GroupedProfileItems>(() =>
    emptyGroups(),
  );
  const [profileGroupsLoading, setProfileGroupsLoading] = useState(true);
  const [profileGroupsError, setProfileGroupsError] = useState<unknown>(null);

  const loadSummary = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response =
        await apiClient.get<DashboardSummary>('/dashboard/summary');
      setSummary(response);
    } catch (caughtError) {
      setError(toApiError(caughtError));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadSummary();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadSummary]);

  useEffect(() => {
    let cancelled = false;

    void apiClient
      .get<Partial<GroupedProfileItems>>('/profile/current')
      .then((response) => {
        if (!cancelled) {
          setProfileGroups(normalizeGroups(response));
        }
      })
      .catch((caughtError: unknown) => {
        if (!cancelled) {
          setProfileGroupsError(caughtError);
        }
      })
      .finally(() => {
        if (!cancelled) {
          setProfileGroupsLoading(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, []);

  useEffect(() => {
    if (!selectedSeverity) {
      return;
    }

    let cancelled = false;
    const params = new URLSearchParams({
      severity: selectedSeverity,
      page: String(severityPage),
      page_size: String(SEVERITY_PAGE_SIZE),
    });

    void apiClient.withMeta
      .get<DashboardRisk[]>(`/risks?${params.toString()}`)
      .then((response) => {
        if (cancelled) {
          return;
        }
        setSeverityRisks(response?.data ?? []);
        setSeverityMeta(normalizeRisksMeta(response?.meta, severityPage));
      })
      .catch((caughtError: unknown) => {
        if (!cancelled) {
          setSeverityRisks([]);
          setSeverityError(toApiError(caughtError));
        }
      })
      .finally(() => {
        if (!cancelled) {
          setSeverityLoading(false);
        }
      });

    return () => {
      cancelled = true;
    };
  }, [selectedSeverity, severityPage]);

  const activeScore =
    summary?.profile.scores_by_function[activeCircleFunction] ?? 0;
  const maturityRows = useMemo(
    () =>
      FUNCTION_ORDER.map((functionName) => ({
        key: functionName,
        label: FUNCTION_LABELS[functionName],
        score: summary?.profile.scores_by_function[functionName] ?? 0,
      })),
    [summary],
  );
  const targetProgress = useMemo(
    () => targetProgressByFunction(profileGroups),
    [profileGroups],
  );
  const overallToTarget = useMemo(
    () => overallTargetProgress(profileGroups),
    [profileGroups],
  );
  const overallToPerfect = useMemo(
    () =>
      toPercent(
        averageLevel(Object.values(profileGroups).flat(), 'current_level'),
      ),
    [profileGroups],
  );

  function toggleSeverity(severity: SeverityLabel) {
    const nextSeverity = selectedSeverity === severity ? null : severity;
    setSelectedSeverity(nextSeverity);
    setSeverityPage(1);
    if (!nextSeverity) {
      setSeverityLoading(false);
      return;
    }

    setSeverityRisks([]);
    setSeverityError(null);
    setSeverityLoading(true);
    setSeverityMeta({
      page: 1,
      page_size: SEVERITY_PAGE_SIZE,
      total: 0,
      total_pages: 0,
    });
  }

  function goToSeverityPage(nextPage: number) {
    setSeverityPage(nextPage);
    setSeverityError(null);
    setSeverityLoading(true);
  }

  if (loading) {
    return (
      <section className="dashboard-stack" aria-label="Dashboard carregando">
        <div className="card dashboard-loading-card">
          <Skeleton variant="text" className="dashboard-skeleton-label" />
          <Skeleton className="dashboard-skeleton-title" />
        </div>
        <div className="dashboard-card-grid">
          {Array.from({ length: 4 }, (_, index) => (
            <Skeleton key={index} className="dashboard-summary-skeleton" />
          ))}
        </div>
        <SkeletonTable rows={4} />
      </section>
    );
  }

  if (error || !summary) {
    return <ErrorPanel error={error} onRetry={loadSummary} />;
  }

  return (
    <section className="dashboard-stack">
      <header className="dashboard-page-header">
        <div>
          <h1 className="h1">Executive overview</h1>
          <p className="muted dashboard-page-subtitle">
            AI risk posture across {summary.projects.total} projects
          </p>
        </div>
        <span className="mono dim dashboard-updated">LIVE SUMMARY</span>
      </header>
      <OperationalQueue />
      {summary.alerts &&
        (summary.alerts.reviews_due > 0 ||
          summary.alerts.expiring_evidence > 0 ||
          summary.alerts.above_limit > 0) && (
          <aside
            className="card dashboard-alerts"
            aria-label="Attention required"
          >
            <strong>Needs attention</strong>
            {summary.alerts.expiring_evidence > 0 && (
              <Link to="/evidence?alert=expiring_evidence">
                {summary.alerts.expiring_evidence} evidence item
                {summary.alerts.expiring_evidence === 1 ? '' : 's'} expiring
                within 30 days
              </Link>
            )}
            {summary.alerts.reviews_due > 0 && (
              <Link to="/governance?alert=reviews_due">
                {summary.alerts.reviews_due} governance review
                {summary.alerts.reviews_due === 1 ? '' : 's'} overdue or due
                within 30 days
              </Link>
            )}
            {summary.alerts.above_limit > 0 && (
              <Link to="/risks?alert=above_limit">
                {summary.alerts.above_limit} risk
                {summary.alerts.above_limit === 1 ? '' : 's'} above severity
                limit {summary.alerts.severity_limit}
              </Link>
            )}
          </aside>
        )}

      <div className="dashboard-card-grid">
        <SummaryCard
          title="Projects"
          to="/projects"
          value={summary.projects.total}
          metrics={[
            { label: 'In production', value: summary.projects.in_production },
            {
              label: 'Under assessment',
              value: summary.projects.under_assessment,
            },
            {
              label: 'High criticality',
              value: summary.projects.high_criticality,
            },
          ]}
        />
        <SummaryCard
          title="Risks"
          to="/risks"
          value={summary.risks.total}
          metrics={[
            { label: 'Critical', value: summary.risks.critical },
            { label: 'High', value: summary.risks.high },
            {
              label: 'Medium / Low',
              value: `${summary.risks.medium} / ${summary.risks.low}`,
            },
            { label: 'Without owner', value: summary.risks.without_owner },
            { label: 'Overdue actions', value: summary.risks.overdue_actions },
          ]}
        />
        <SummaryCard
          title="Profile"
          to="/profile/current"
          value={`${formatScore(summary.profile.current_score)} / 5`}
          metrics={[]}
          footer={
            profileGroupsError ? null : (
              <ProfileOverallBars
                loading={profileGroupsLoading}
                toPerfect={overallToPerfect}
                toTarget={overallToTarget}
              />
            )
          }
        />
        <SummaryCard
          title="Evidences"
          to="/evidence"
          value={summary.evidences.total}
          metrics={[
            { label: 'Pending', value: summary.evidences.pending },
            { label: 'Expired', value: summary.evidences.expired },
          ]}
        />
      </div>

      <div className="dashboard-main-grid">
        <section className="card dashboard-maturity-card">
          <div className="dashboard-section-heading">
            <div>
              <p className="label">AI RMF</p>
              <h2 className="h2">Maturity by function</h2>
            </div>
            <span className={`bdg ${FUNCTION_BADGES[activeCircleFunction]}`}>
              {FUNCTION_LABELS[activeCircleFunction]} {formatScore(activeScore)}{' '}
              / 5
            </span>
          </div>
          <div className="dashboard-circle-layout">
            <CircleHero
              activeFunction={activeCircleFunction}
              onSelectFunction={setActiveCircleFunction}
            />
            <div className="dashboard-function-list">
              {maturityRows.map((row) => (
                <button
                  className="dashboard-function-row"
                  key={row.key}
                  type="button"
                  aria-pressed={activeCircleFunction === row.key}
                  onClick={() => setActiveCircleFunction(row.key)}
                >
                  <span className="dashboard-function-row-head">
                    <strong>{row.label}</strong>
                    <span className="mono">{formatScore(row.score)} / 5</span>
                  </span>
                  {!profileGroupsError ? (
                    <span className="dashboard-function-bar">
                      <span className="dashboard-function-bar-label">
                        <span>Progress to target</span>
                        <span
                          className="mono"
                          style={{ color: FUNCTION_COLORS[row.key] }}
                        >
                          {profileGroupsLoading
                            ? '...'
                            : formatPercentValue(targetProgress[row.key])}
                        </span>
                      </span>
                      <span
                        className="prg dashboard-function-progress"
                        role="progressbar"
                        aria-valuenow={targetProgress[row.key] ?? 0}
                        aria-valuemin={0}
                        aria-valuemax={100}
                        aria-label={`${row.label} progress to target`}
                      >
                        <span
                          className="f"
                          style={{
                            background: FUNCTION_COLORS[row.key],
                            width: `${targetProgress[row.key] ?? 0}%`,
                          }}
                        />
                      </span>
                    </span>
                  ) : null}
                  <span className="dashboard-function-bar">
                    <span className="dashboard-function-bar-label dashboard-function-bar-label-secondary">
                      <span>% to perfect (/5)</span>
                      <span className="mono">
                        {formatPercentValue(scoreToPercent(row.score))}
                      </span>
                    </span>
                    <span
                      className="prg dashboard-function-bar-secondary"
                      role="progressbar"
                      aria-valuenow={scoreToPercent(row.score)}
                      aria-valuemin={0}
                      aria-valuemax={100}
                      aria-label={`${row.label} percent to perfect`}
                    >
                      <span
                        className="f"
                        style={{ width: `${scoreToPercent(row.score)}%` }}
                      />
                    </span>
                  </span>
                </button>
              ))}
            </div>
          </div>
        </section>

        <section className="card dashboard-severity-card">
          <div className="dashboard-section-heading">
            <h2 className="h2">Risks by severity</h2>
          </div>
          <div className="dashboard-severity-bars">
            {[
              { label: 'Low', value: summary.risks.low, className: 'low' },
              {
                label: 'Medium',
                value: summary.risks.medium,
                className: 'med',
              },
              { label: 'High', value: summary.risks.high, className: 'high' },
              {
                label: 'Critical',
                value: summary.risks.critical,
                className: 'crit',
              },
            ].map((severity) => {
              const maxRiskCount = Math.max(
                summary.risks.low,
                summary.risks.medium,
                summary.risks.high,
                summary.risks.critical,
                1,
              );
              const height = Math.max(4, (severity.value / maxRiskCount) * 100);

              return (
                <button
                  title={`Show ${severity.value} ${severity.label} risks`}
                  aria-pressed={
                    selectedSeverity === severity.label.toLowerCase()
                  }
                  className={`dashboard-severity-bar${
                    selectedSeverity === severity.label.toLowerCase()
                      ? ' is-selected'
                      : ''
                  }`}
                  key={severity.label}
                  type="button"
                  onClick={() =>
                    toggleSeverity(
                      severity.label.toLowerCase() as SeverityLabel,
                    )
                  }
                >
                  <div className="dashboard-severity-track">
                    <span
                      className={`dashboard-severity-fill ${severity.className}`}
                      style={{ height: `${height}%` }}
                    />
                  </div>
                  <span className="mono">{severity.value}</span>
                  <span className="dim">{severity.label}</span>
                </button>
              );
            })}
          </div>
          {selectedSeverity ? (
            <div className="dashboard-severity-drilldown">
              <div className="dashboard-severity-drilldown-heading">
                <h3 className="h3">
                  {severityLabels[selectedSeverity]} risks -{' '}
                  {severityMeta.total}
                </h3>
                {severityError ? (
                  <span className="dim">Unable to load risks</span>
                ) : null}
              </div>
              <div className="dashboard-severity-drilldown-list">
                {severityLoading ? (
                  <p className="muted">Loading risks...</p>
                ) : severityError ? (
                  <p className="muted">Could not load risks.</p>
                ) : severityMeta.total === 0 ? (
                  <p className="muted">No risks with this severity.</p>
                ) : (
                  severityRisks.map((risk) => (
                    <div className="dashboard-severity-risk" key={risk.id}>
                      <Link
                        className="dashboard-severity-risk-link"
                        to={`/risks/${risk.id}`}
                      >
                        {risk.title}
                      </Link>
                      <span className="dashboard-severity-risk-meta">
                        <span
                          className={`bdg ${severityBadgeClass[selectedSeverity]}`}
                        >
                          {risk.severity_label
                            ? severityLabels[risk.severity_label]
                            : severityLabels[selectedSeverity]}
                        </span>
                        <span className="dim">{formatStatus(risk.status)}</span>
                      </span>
                    </div>
                  ))
                )}
              </div>
              <footer
                aria-label="Severity risk pagination"
                className="dashboard-severity-pagination"
              >
                <span className="mono dim">
                  Page {severityMeta.total_pages === 0 ? 0 : severityMeta.page}{' '}
                  of {severityMeta.total_pages}
                </span>
                <div className="dashboard-severity-pagination-actions">
                  <button
                    className="btn sm"
                    disabled={severityMeta.page <= 1}
                    type="button"
                    onClick={() =>
                      goToSeverityPage(Math.max(1, severityMeta.page - 1))
                    }
                  >
                    Prev
                  </button>
                  <button
                    className="btn sm"
                    disabled={
                      severityMeta.total_pages === 0 ||
                      severityMeta.page >= severityMeta.total_pages
                    }
                    type="button"
                    onClick={() => goToSeverityPage(severityMeta.page + 1)}
                  >
                    Next
                  </button>
                </div>
              </footer>
            </div>
          ) : null}
        </section>
      </div>
    </section>
  );
}

interface OperationalTask {
  seq: number;
  project_id: string;
  name: string;
  kind: string;
  overdue: boolean;
  severity?: string;
  due_at: string;
}
function OperationalQueue() {
  const [tasks, setTasks] = useState<OperationalTask[] | null>(null);
  const [failed, setFailed] = useState(false);
  async function load() {
    setFailed(false);
    setTasks(null);
    try {
      setTasks(
        (await apiClient.get<OperationalTask[]>('/operations/attention')) ?? [],
      );
    } catch {
      setFailed(true);
    }
  }
  return (
    <details
      className="card operations"
      onToggle={(e) => {
        if (e.currentTarget.open) void load();
      }}
    >
      <summary>
        Operational queue · incidents, approvals and upcoming reviews
      </summary>
      {failed ? (
        <p role="alert">Could not load queue.</p>
      ) : tasks === null ? (
        <p>Loading…</p>
      ) : tasks.length === 0 ? (
        <p>No pending items.</p>
      ) : (
        <>
          <p>First 100 by deadline. Open a project to review its controls.</p>
          {tasks.map((t) => (
            <p key={t.seq}>
              <Link to={'/projects/' + t.project_id}>{t.name}</Link> ·{' '}
              {t.kind === 'approve'
                ? 'Renew approval'
                : t.kind === 'submit'
                  ? 'Approval requested'
                  : 'Incident: ' + t.severity}{' '}
              · {t.overdue ? 'Overdue' : 'Due'}{' '}
              {new Date(t.due_at).toLocaleString()}
            </p>
          ))}
        </>
      )}
    </details>
  );
}
