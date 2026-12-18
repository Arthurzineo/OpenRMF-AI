import { useSearchParams } from 'react-router-dom';
import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';
import { Link, useNavigate } from 'react-router-dom';

import { RiskForm } from '../components/RiskForm';
import {
  emptyRiskForm,
  RISK_STATUSES,
  riskFormToPayload,
  riskStatusLabels,
  treatmentDecisionLabels,
  type RiskFormCategory,
  type RiskFormState,
  type RiskStatus,
  type TreatmentDecision,
} from '../lib/riskForm';
import { ProjectSelect } from '../components/ProjectSelect';
import { UserSelect } from '../components/UserSelect';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient, type ApiMeta } from '../lib/apiClient';
import { formatOwnerName } from '../lib/owners';
import { RISK_CATEGORIES, riskCategoryLabels } from '../lib/riskCategories';
import { ActionRiskCreate, Can } from '../lib/rbac';
import { useOrgMembers } from '../lib/useOrgMembers';
import { useOrgProjects } from '../lib/useOrgProjects';

const SEVERITIES = ['critical', 'high', 'medium', 'low'] as const;
const PAGE_SIZE = 10;

type SeverityLabel = (typeof SEVERITIES)[number];
type Category = RiskFormCategory;

interface Risk {
  id: string;
  organization_id: string;
  project_id: string | null;
  map_assessment_id: string | null;
  title: string;
  description: string | null;
  source: string;
  category: Category;
  cause: string | null;
  consequence: string | null;
  impact: number | null;
  probability: number | null;
  severity?: number | null;
  severity_label?: SeverityLabel | '';
  owner_user_id: string | null;
  status: RiskStatus;
  treatment_decision: TreatmentDecision | null;
  created_at: string;
  updated_at: string;
}

interface RisksMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

const severityLabels: Record<SeverityLabel, string> = {
  critical: 'Critical',
  high: 'High',
  medium: 'Medium',
  low: 'Low',
};

const severityBadgeClass: Record<SeverityLabel, string> = {
  critical: 'crit',
  high: 'high',
  medium: 'med',
  low: 'low',
};

const statusBadgeClass: Record<RiskStatus, string> = {
  new: 'med',
  under_review: 'high',
  measured: 'map',
  treatment_planned: 'gov',
  in_treatment: 'high',
  accepted: 'low',
  mitigated: 'low',
  monitoring: 'map',
  closed: '',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'RISKS_UNAVAILABLE',
    message: error instanceof Error ? error.message : 'Could not load risks.',
    status: 0,
  });
}

function normalizeMeta(
  meta: ApiMeta | undefined,
  fallbackPage: number,
): RisksMeta {
  const value =
    meta && typeof meta === 'object' ? (meta as Partial<RisksMeta>) : {};

  return {
    page: typeof value.page === 'number' ? value.page : fallbackPage,
    page_size:
      typeof value.page_size === 'number' ? value.page_size : PAGE_SIZE,
    total: typeof value.total === 'number' ? value.total : 0,
    total_pages: typeof value.total_pages === 'number' ? value.total_pages : 0,
  };
}

function compactId(value: string | null | undefined) {
  if (!value) {
    return 'Unassigned';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function formatProjectName(
  value: string | null | undefined,
  namesById: Map<string, string>,
) {
  if (!value) {
    return 'No project';
  }

  return namesById.get(value) ?? compactId(value);
}

function formatDate(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(date);
}

export function RiskRegister() {
  const navigate = useNavigate();
  const toast = useToast();
  const { members } = useOrgMembers();
  const { projects } = useOrgProjects();
  const [items, setItems] = useState<Risk[]>([]);
  const [meta, setMeta] = useState<RisksMeta>({
    page: 1,
    page_size: PAGE_SIZE,
    total: 0,
    total_pages: 0,
  });
  const [severityFilter, setSeverityFilter] = useState<SeverityLabel | ''>('');
  const [statusFilter, setStatusFilter] = useState<RiskStatus | ''>('');
  const [categoryFilter, setCategoryFilter] = useState<Category | ''>('');
  const [projectFilter, setProjectFilter] = useState('');
  const [ownerFilter, setOwnerFilter] = useState('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<RiskFormState>(emptyRiskForm);
  const [saving, setSaving] = useState(false);

  const [searchParams] = useSearchParams();
  const dashboardAlert = searchParams.get('alert') === 'above_limit';
  const listPath = useMemo(() => {
    const params = new URLSearchParams({
      page: String(page),
      page_size: String(PAGE_SIZE),
    });
    if (dashboardAlert) params.set('alert', 'above_limit');

    if (severityFilter) {
      params.append('severity', severityFilter);
    }
    if (statusFilter) {
      params.set('status', statusFilter);
    }
    if (categoryFilter) {
      params.set('category', categoryFilter);
    }
    if (projectFilter.trim()) {
      params.set('project_id', projectFilter.trim());
    }
    if (ownerFilter.trim()) {
      params.set('owner_user_id', ownerFilter.trim());
    }

    return `/risks?${params.toString()}`;
  }, [
    dashboardAlert,
    categoryFilter,
    ownerFilter,
    page,
    projectFilter,
    severityFilter,
    statusFilter,
  ]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.withMeta.get<Risk[]>(listPath);
      setItems(response?.data ?? []);
      setMeta(normalizeMeta(response?.meta, page));
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [listPath, page]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadItems();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadItems]);

  function resetToFirstPage() {
    setPage(1);
  }

  function openCreateModal() {
    setForm(emptyRiskForm);
    setModalOpen(true);
  }

  function closeCreateModal() {
    if (saving) {
      return;
    }

    setModalOpen(false);
    setForm(emptyRiskForm);
  }

  async function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);

    try {
      const created = await apiClient.post<Risk>(
        '/risks',
        riskFormToPayload(form),
      );
      toast.info('Risk created');
      setModalOpen(false);
      setForm(emptyRiskForm);

      if (created?.id) {
        navigate(`/risks/${created.id}`);
      } else {
        await loadItems();
      }
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  const canGoPrevious = meta.page > 1;
  const canGoNext = meta.total_pages > 0 && meta.page < meta.total_pages;
  const totalLabel = `${meta.total} risk${meta.total === 1 ? '' : 's'}`;
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );
  const projectNamesById = useMemo(
    () => new Map(projects.map((project) => [project.id, project.name])),
    [projects],
  );
  const visibleSeverityCounts = items.reduce<Record<SeverityLabel, number>>(
    (counts, item) => {
      if (item.severity_label) {
        counts[item.severity_label] += 1;
      }
      return counts;
    },
    { critical: 0, high: 0, medium: 0, low: 0 },
  );

  return (
    <section className="risk-register-page">
      <header className="risk-register-header">
        <div>
          <h1 className="h1">Risk Register</h1>
          {dashboardAlert && (
            <p>
              Open risks above the active severity limit ·{' '}
              <a href="/risks">Clear alert filter</a>
            </p>
          )}
          <p className="muted risk-register-subtitle">
            Consolidated view of manual, Map and imported risks across AI
            projects.
          </p>
        </div>
        <div className="risk-register-actions">
          <span className="mono dim">{totalLabel}</span>
          <Link
            aria-label="View risk appetite policy in governance"
            className="btn sm gh"
            to="/governance?type=risk_appetite"
          >
            Risk appetite policy
          </Link>
          <Can action={ActionRiskCreate}>
            <button className="btn acc" type="button" onClick={openCreateModal}>
              New risk
            </button>
          </Can>
        </div>
      </header>

      <section
        className="risk-register-severity-row"
        aria-label="Visible severity counts"
      >
        {SEVERITIES.map((severity) => (
          <span
            className={`bdg ${severityBadgeClass[severity]}`}
            key={severity}
          >
            {visibleSeverityCounts[severity]} {severityLabels[severity]}
          </span>
        ))}
      </section>

      <section
        className="card risk-register-filter-card"
        aria-label="Risk filters"
      >
        <label
          className="risk-register-filter-label"
          htmlFor="risks-severity-filter"
        >
          <span className="label">Severity</span>
          <select
            className="inp"
            id="risks-severity-filter"
            value={severityFilter}
            onChange={(event) => {
              setSeverityFilter(event.target.value as SeverityLabel | '');
              resetToFirstPage();
            }}
          >
            <option value="">All severities</option>
            {SEVERITIES.map((severity) => (
              <option value={severity} key={severity}>
                {severityLabels[severity]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="risk-register-filter-label"
          htmlFor="risks-status-filter"
        >
          <span className="label">Status</span>
          <select
            className="inp"
            id="risks-status-filter"
            value={statusFilter}
            onChange={(event) => {
              setStatusFilter(event.target.value as RiskStatus | '');
              resetToFirstPage();
            }}
          >
            <option value="">All statuses</option>
            {RISK_STATUSES.map((status) => (
              <option value={status} key={status}>
                {riskStatusLabels[status]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="risk-register-filter-label"
          htmlFor="risks-category-filter"
        >
          <span className="label">Category</span>
          <select
            className="inp"
            id="risks-category-filter"
            value={categoryFilter}
            onChange={(event) => {
              setCategoryFilter(event.target.value as Category | '');
              resetToFirstPage();
            }}
          >
            <option value="">All categories</option>
            {RISK_CATEGORIES.map((category) => (
              <option value={category} key={category}>
                {riskCategoryLabels[category]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="risk-register-filter-label"
          htmlFor="risks-project-filter"
        >
          <span className="label">Project</span>
          <ProjectSelect
            id="risks-project-filter"
            value={projectFilter || null}
            emptyLabel="All projects"
            onChange={(projectId) => {
              setProjectFilter(projectId ?? '');
              resetToFirstPage();
            }}
          />
        </label>

        <label
          className="risk-register-filter-label"
          htmlFor="risks-owner-filter"
        >
          <span className="label">Owner</span>
          <UserSelect
            id="risks-owner-filter"
            value={ownerFilter || null}
            emptyLabel="All owners"
            onChange={(userId) => {
              setOwnerFilter(userId ?? '');
              resetToFirstPage();
            }}
          />
        </label>
      </section>

      {loading ? <SkeletonTable rows={6} /> : null}
      {!loading && error ? (
        <ErrorPanel error={error} onRetry={loadItems} />
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <section className="card risk-register-empty">
          <p className="label">Risk Register</p>
          <h2 className="h2">No risks match these filters.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <section className="card risk-register-table-card">
          <table className="tbl">
            <thead>
              <tr>
                <th>ID</th>
                <th>Title</th>
                <th>Project</th>
                <th>Source</th>
                <th>Category</th>
                <th>I</th>
                <th>P</th>
                <th>Severity</th>
                <th>Owner</th>
                <th>Status</th>
                <th>Treatment</th>
                <th>Updated</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr
                  key={item.id}
                  onClick={() => navigate(`/risks/${item.id}`)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault();
                      navigate(`/risks/${item.id}`);
                    }
                  }}
                  tabIndex={0}
                >
                  <td className="mono dim">{compactId(item.id)}</td>
                  <td>
                    <div className="projects-title-cell">
                      <strong>{item.title}</strong>
                      {item.description ? (
                        <span className="muted">{item.description}</span>
                      ) : null}
                    </div>
                  </td>
                  <td>
                    {formatProjectName(item.project_id, projectNamesById)}
                  </td>
                  <td>
                    <span className="bdg map">{item.source}</span>
                  </td>
                  <td>{riskCategoryLabels[item.category]}</td>
                  <td className="mono">{item.impact ?? '-'}</td>
                  <td className="mono">{item.probability ?? '-'}</td>
                  <td>
                    {item.severity_label ? (
                      <span
                        className={`bdg ${severityBadgeClass[item.severity_label]}`}
                      >
                        {item.severity ?? '-'} -{' '}
                        {severityLabels[item.severity_label]}
                      </span>
                    ) : (
                      <span className="muted">Not measured</span>
                    )}
                  </td>
                  <td>{formatOwnerName(item.owner_user_id, ownerNamesById)}</td>
                  <td>
                    <span className={`bdg ${statusBadgeClass[item.status]}`}>
                      {riskStatusLabels[item.status]}
                    </span>
                  </td>
                  <td>
                    {item.treatment_decision ? (
                      treatmentDecisionLabels[item.treatment_decision]
                    ) : (
                      <span className="muted">Not set</span>
                    )}
                  </td>
                  <td className="mono dim">{formatDate(item.updated_at)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ) : null}

      {!loading && !error ? (
        <footer
          className="risk-register-pagination"
          aria-label="Risk pagination"
        >
          <span className="mono dim">
            Page {meta.total_pages === 0 ? 0 : meta.page} of {meta.total_pages}{' '}
            - {totalLabel}
          </span>
          <div className="risk-register-pagination-actions">
            <button
              className="btn sm"
              type="button"
              disabled={!canGoPrevious}
              onClick={() => setPage((current) => Math.max(1, current - 1))}
            >
              Prev
            </button>
            <button
              className="btn sm"
              type="button"
              disabled={!canGoNext}
              onClick={() => setPage((current) => current + 1)}
            >
              Next
            </button>
          </div>
        </footer>
      ) : null}

      {modalOpen ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeCreateModal}
        >
          <section
            aria-label="Create risk"
            className="project-modal card"
            role="dialog"
            aria-modal="true"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <RiskForm
              form={form}
              saving={saving}
              onClose={closeCreateModal}
              onSubmit={(event) => void submitForm(event)}
              setForm={setForm}
            />
          </section>
        </div>
      ) : null}
    </section>
  );
}
