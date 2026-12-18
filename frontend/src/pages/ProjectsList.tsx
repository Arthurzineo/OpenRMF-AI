import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';
import { useNavigate } from 'react-router-dom';

import { UserSelect } from '../components/UserSelect';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient, type ApiMeta } from '../lib/apiClient';
import { formatOwnerName } from '../lib/owners';
import {
  ActionProjectCreate,
  ActionProjectEditOwn,
  Can,
  useCan,
} from '../lib/rbac';
import { useOrgMembers } from '../lib/useOrgMembers';

const AI_TYPES = [
  'llm_chatbot',
  'rag',
  'classical_ml',
  'computer_vision',
  'recommendation_system',
  'autonomous_agent',
  'third_party_ai',
  'security_ai',
  'other',
] as const;

const PROJECT_STATUSES = [
  'draft',
  'under_assessment',
  'approved',
  'in_production',
  'suspended',
  'retired',
] as const;

const CRITICALITIES = ['low', 'medium', 'high', 'critical'] as const;

const ENVIRONMENTS = [
  'ideation',
  'development',
  'homologation',
  'production',
  'suspended',
  'retired',
] as const;

const PAGE_SIZE = 10;

type AIType = (typeof AI_TYPES)[number];
type ProjectStatus = (typeof PROJECT_STATUSES)[number];
type Criticality = (typeof CRITICALITIES)[number];
type Environment = (typeof ENVIRONMENTS)[number];

interface Project {
  id: string;
  organization_id: string;
  name: string;
  description: string | null;
  owner_user_id: string | null;
  department: string | null;
  ai_type: AIType;
  model_name: string | null;
  provider: string | null;
  purpose: string | null;
  input_data: string | null;
  output_data: string | null;
  affected_users: string | null;
  environment: Environment | null;
  status: ProjectStatus;
  criticality: Criticality | null;
  created_at: string;
  updated_at: string;
}

interface ProjectsMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

interface ProjectFormState {
  name: string;
  description: string;
  owner_user_id: string;
  department: string;
  ai_type: AIType;
  model_name: string;
  provider: string;
  purpose: string;
  input_data: string;
  output_data: string;
  affected_users: string;
  environment: Environment | '';
  status: ProjectStatus;
  criticality: Criticality | '';
}

const emptyForm: ProjectFormState = {
  name: '',
  description: '',
  owner_user_id: '',
  department: '',
  ai_type: 'llm_chatbot',
  model_name: '',
  provider: '',
  purpose: '',
  input_data: '',
  output_data: '',
  affected_users: '',
  environment: '',
  status: 'draft',
  criticality: '',
};

const aiTypeLabels: Record<AIType, string> = {
  llm_chatbot: 'LLM chatbot',
  rag: 'RAG',
  classical_ml: 'Classical ML',
  computer_vision: 'Computer vision',
  recommendation_system: 'Recommendation',
  autonomous_agent: 'Autonomous agent',
  third_party_ai: 'Third-party AI',
  security_ai: 'Security AI',
  other: 'Other',
};

const statusLabels: Record<ProjectStatus, string> = {
  draft: 'Draft',
  under_assessment: 'Under assessment',
  approved: 'Approved',
  in_production: 'In production',
  suspended: 'Suspended',
  retired: 'Retired',
};

const criticalityLabels: Record<Criticality, string> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  critical: 'Critical',
};

const environmentLabels: Record<Environment, string> = {
  ideation: 'Ideation',
  development: 'Development',
  homologation: 'Homologation',
  production: 'Production',
  suspended: 'Suspended',
  retired: 'Retired',
};

const statusBadgeClass: Record<ProjectStatus, string> = {
  draft: 'med',
  under_assessment: 'high',
  approved: 'gov',
  in_production: 'low',
  suspended: 'crit',
  retired: '',
};

const criticalityBadgeClass: Record<Criticality, string> = {
  low: 'low',
  medium: 'med',
  high: 'high',
  critical: 'crit',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'PROJECTS_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load projects.',
    status: 0,
  });
}

function normalizeMeta(
  meta: ApiMeta | undefined,
  fallbackPage: number,
): ProjectsMeta {
  const value =
    meta && typeof meta === 'object' ? (meta as Partial<ProjectsMeta>) : {};

  return {
    page: typeof value.page === 'number' ? value.page : fallbackPage,
    page_size:
      typeof value.page_size === 'number' ? value.page_size : PAGE_SIZE,
    total: typeof value.total === 'number' ? value.total : 0,
    total_pages: typeof value.total_pages === 'number' ? value.total_pages : 0,
  };
}

function compactId(value: string | null) {
  if (!value) {
    return 'Unassigned';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function formatDate(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(date);
}

function optionalString(value: string) {
  return value.trim() || null;
}

function formToPayload(form: ProjectFormState) {
  return {
    name: form.name.trim(),
    description: optionalString(form.description),
    owner_user_id: optionalString(form.owner_user_id),
    department: optionalString(form.department),
    ai_type: form.ai_type,
    model_name: optionalString(form.model_name),
    provider: optionalString(form.provider),
    purpose: optionalString(form.purpose),
    input_data: optionalString(form.input_data),
    output_data: optionalString(form.output_data),
    affected_users: optionalString(form.affected_users),
    environment: form.environment || null,
    status: form.status,
    criticality: form.criticality || null,
  };
}

export function ProjectsList() {
  const navigate = useNavigate();
  const toast = useToast();
  const canDeleteProject = useCan(ActionProjectEditOwn);
  const { members } = useOrgMembers();
  const [items, setItems] = useState<Project[]>([]);
  const [meta, setMeta] = useState<ProjectsMeta>({
    page: 1,
    page_size: PAGE_SIZE,
    total: 0,
    total_pages: 0,
  });
  const [aiTypeFilter, setAiTypeFilter] = useState<AIType | ''>('');
  const [statusFilter, setStatusFilter] = useState<ProjectStatus | ''>('');
  const [environmentFilter, setEnvironmentFilter] = useState<Environment | ''>(
    '',
  );
  const [supplierFilter, setSupplierFilter] = useState('');
  const [criticalityFilter, setCriticalityFilter] = useState<Criticality | ''>(
    '',
  );
  const [ownerFilter, setOwnerFilter] = useState('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [modalOpen, setModalOpen] = useState(false);
  const [form, setForm] = useState<ProjectFormState>(emptyForm);
  const [saving, setSaving] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);

  const listPath = useMemo(() => {
    const params = new URLSearchParams({
      page: String(page),
      page_size: String(PAGE_SIZE),
    });

    if (aiTypeFilter) {
      params.set('ai_type', aiTypeFilter);
    }
    if (statusFilter) {
      params.set('status', statusFilter);
    }
    if (environmentFilter) {
      params.set('environment', environmentFilter);
    }
    if (supplierFilter.trim()) {
      params.set('provider', supplierFilter.trim());
    }
    if (criticalityFilter) {
      params.set('criticality', criticalityFilter);
    }
    if (ownerFilter.trim()) {
      params.set('owner_user_id', ownerFilter.trim());
    }

    return `/projects?${params.toString()}`;
  }, [
    aiTypeFilter,
    criticalityFilter,
    environmentFilter,
    ownerFilter,
    page,
    statusFilter,
    supplierFilter,
  ]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.withMeta.get<Project[]>(listPath);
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
    setForm(emptyForm);
    setModalOpen(true);
  }

  function closeCreateModal() {
    if (saving) {
      return;
    }

    setModalOpen(false);
    setForm(emptyForm);
  }

  async function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setSaving(true);

    try {
      const created = await apiClient.post<Project>(
        '/projects',
        formToPayload(form),
      );
      toast.info('Project created');
      setModalOpen(false);
      setForm(emptyForm);

      if (created?.id) {
        navigate(`/projects/${created.id}`);
      } else {
        await loadItems();
      }
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function deleteProject(project: Project) {
    if (!canDeleteProject || deletingId) {
      return;
    }

    const confirmed = window.confirm(
      `Delete project "${project.name}"? This deletion is permanent. Map Assessments and their evidences, plus project evidences, will be deleted. Existing risks and their measurements/actions remain, but lose the project and Map links. This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    setDeletingId(project.id);
    try {
      await apiClient.delete(`/projects/${project.id}`);
      toast.info('Project deleted');
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setDeletingId(null);
    }
  }

  const canGoPrevious = meta.page > 1;
  const canGoNext = meta.total_pages > 0 && meta.page < meta.total_pages;
  const totalLabel = `${meta.total} project${meta.total === 1 ? '' : 's'}`;
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );

  return (
    <section className="projects-page">
      <header className="projects-page-header">
        <div>
          <h1 className="h1">AI Projects</h1>
          <p className="muted projects-page-subtitle">
            Map each AI system before measuring and managing risk.
          </p>
        </div>
        <div className="projects-page-actions">
          <span className="mono dim">{totalLabel}</span>
          <Can action={ActionProjectCreate}>
            <button className="btn acc" type="button" onClick={openCreateModal}>
              New project
            </button>
          </Can>
        </div>
      </header>

      <section
        className="card projects-filter-card"
        aria-label="Project filters"
      >
        <label
          className="projects-filter-label"
          htmlFor="projects-ai-type-filter"
        >
          <span className="label">Type</span>
          <select
            className="inp"
            id="projects-ai-type-filter"
            value={aiTypeFilter}
            onChange={(event) => {
              setAiTypeFilter(event.target.value as AIType | '');
              resetToFirstPage();
            }}
          >
            <option value="">All types</option>
            {AI_TYPES.map((type) => (
              <option value={type} key={type}>
                {aiTypeLabels[type]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="projects-filter-label"
          htmlFor="projects-environment-filter"
        >
          <span className="label">Environment</span>
          <select
            className="inp"
            id="projects-environment-filter"
            value={environmentFilter}
            onChange={(event) => {
              setEnvironmentFilter(event.target.value as Environment | '');
              resetToFirstPage();
            }}
          >
            <option value="">All environments</option>
            {ENVIRONMENTS.map((environment) => (
              <option key={environment} value={environment}>
                {environmentLabels[environment]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="projects-filter-label"
          htmlFor="projects-supplier-filter"
        >
          <span className="label">Supplier</span>
          <input
            className="inp"
            id="projects-supplier-filter"
            maxLength={200}
            placeholder="Search supplier"
            value={supplierFilter}
            onChange={(event) => {
              setSupplierFilter(event.target.value);
              resetToFirstPage();
            }}
          />
        </label>

        <label
          className="projects-filter-label"
          htmlFor="projects-status-filter"
        >
          <span className="label">Status</span>
          <select
            className="inp"
            id="projects-status-filter"
            value={statusFilter}
            onChange={(event) => {
              setStatusFilter(event.target.value as ProjectStatus | '');
              resetToFirstPage();
            }}
          >
            <option value="">All statuses</option>
            {PROJECT_STATUSES.map((status) => (
              <option value={status} key={status}>
                {statusLabels[status]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="projects-filter-label"
          htmlFor="projects-criticality-filter"
        >
          <span className="label">Criticality</span>
          <select
            className="inp"
            id="projects-criticality-filter"
            value={criticalityFilter}
            onChange={(event) => {
              setCriticalityFilter(event.target.value as Criticality | '');
              resetToFirstPage();
            }}
          >
            <option value="">All criticalities</option>
            {CRITICALITIES.map((criticality) => (
              <option value={criticality} key={criticality}>
                {criticalityLabels[criticality]}
              </option>
            ))}
          </select>
        </label>

        <label
          className="projects-filter-label projects-owner-filter"
          htmlFor="projects-owner-filter"
        >
          <span className="label">Owner</span>
          <UserSelect
            id="projects-owner-filter"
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
        <section className="card projects-empty">
          <p className="label">Empty inventory</p>
          <h2 className="h2">No projects match these filters.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <section className="card projects-table-card">
          <table className="tbl">
            <thead>
              <tr>
                <th>ID</th>
                <th>Project</th>
                <th>AI Type</th>
                <th>Owner</th>
                <th>Dept</th>
                <th>Supplier</th>
                <th>Env</th>
                <th>Status</th>
                <th>Criticality</th>
                <th>Updated</th>
                <th></th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr
                  key={item.id}
                  onClick={() => navigate(`/projects/${item.id}`)}
                  onKeyDown={(event) => {
                    if (event.key === 'Enter' || event.key === ' ') {
                      event.preventDefault();
                      navigate(`/projects/${item.id}`);
                    }
                  }}
                  tabIndex={0}
                >
                  <td className="mono dim">{compactId(item.id)}</td>
                  <td>
                    <div className="projects-title-cell">
                      <strong>{item.name}</strong>
                      {item.description ? (
                        <span className="muted">{item.description}</span>
                      ) : null}
                    </div>
                  </td>
                  <td>
                    <span className="bdg map">
                      {aiTypeLabels[item.ai_type]}
                    </span>
                  </td>
                  <td>{formatOwnerName(item.owner_user_id, ownerNamesById)}</td>
                  <td className="muted">{item.department || 'Not set'}</td>
                  <td className="muted">{item.provider || 'Not set'}</td>
                  <td className="muted">
                    {item.environment
                      ? environmentLabels[item.environment]
                      : 'Not set'}
                  </td>
                  <td>
                    <span className={`bdg ${statusBadgeClass[item.status]}`}>
                      {statusLabels[item.status]}
                    </span>
                  </td>
                  <td>
                    {item.criticality ? (
                      <span
                        className={`bdg ${criticalityBadgeClass[item.criticality]}`}
                      >
                        {criticalityLabels[item.criticality]}
                      </span>
                    ) : (
                      <span className="muted">Not set</span>
                    )}
                  </td>
                  <td className="mono dim">{formatDate(item.updated_at)}</td>
                  <td>
                    {canDeleteProject ? (
                      <button
                        className="btn sm gh"
                        disabled={deletingId === item.id}
                        type="button"
                        onClick={(event) => {
                          event.stopPropagation();
                          void deleteProject(item);
                        }}
                      >
                        {deletingId === item.id ? 'Deleting...' : 'Delete'}
                      </button>
                    ) : (
                      <span className="dim">›</span>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ) : null}

      {!loading && !error ? (
        <footer
          className="projects-pagination"
          aria-label="Projects pagination"
        >
          <span className="mono dim">
            Page {meta.total_pages === 0 ? 0 : meta.page} of {meta.total_pages}{' '}
            · {totalLabel}
          </span>
          <div className="projects-pagination-actions">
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
            aria-label="Create project"
            className="project-modal card"
            role="dialog"
            aria-modal="true"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitForm(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">New project</p>
                  <h2 className="h2">AI project inventory</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeCreateModal}
                  disabled={saving}
                >
                  Close
                </button>
              </div>

              <label className="drawer-field">
                <span>Name</span>
                <input
                  className="inp"
                  required
                  value={form.name}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      name: event.target.value,
                    }))
                  }
                />
              </label>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>AI type</span>
                  <select
                    className="inp"
                    value={form.ai_type}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        ai_type: event.target.value as AIType,
                      }))
                    }
                  >
                    {AI_TYPES.map((type) => (
                      <option value={type} key={type}>
                        {aiTypeLabels[type]}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="drawer-field">
                  <span>Status</span>
                  <select
                    className="inp"
                    value={form.status}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        status: event.target.value as ProjectStatus,
                      }))
                    }
                  >
                    {PROJECT_STATUSES.filter(
                      (status) => status !== 'retired',
                    ).map((status) => (
                      <option value={status} key={status}>
                        {statusLabels[status]}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Criticality</span>
                  <select
                    className="inp"
                    value={form.criticality}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        criticality: event.target.value as Criticality | '',
                      }))
                    }
                  >
                    <option value="">Not set</option>
                    {CRITICALITIES.map((criticality) => (
                      <option value={criticality} key={criticality}>
                        {criticalityLabels[criticality]}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="drawer-field">
                  <span>Environment</span>
                  <select
                    className="inp"
                    value={form.environment}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        environment: event.target.value as Environment | '',
                      }))
                    }
                  >
                    <option value="">Not set</option>
                    {ENVIRONMENTS.map((environment) => (
                      <option value={environment} key={environment}>
                        {environmentLabels[environment]}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Owner</span>
                  <UserSelect
                    value={form.owner_user_id || null}
                    onChange={(userId) =>
                      setForm((current) => ({
                        ...current,
                        owner_user_id: userId ?? '',
                      }))
                    }
                  />
                </label>

                <label className="drawer-field">
                  <span>Department</span>
                  <input
                    className="inp"
                    value={form.department}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        department: event.target.value,
                      }))
                    }
                  />
                </label>
              </div>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Model name</span>
                  <input
                    className="inp"
                    value={form.model_name}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        model_name: event.target.value,
                      }))
                    }
                  />
                </label>

                <label className="drawer-field">
                  <span>Provider</span>
                  <input
                    className="inp"
                    value={form.provider}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        provider: event.target.value,
                      }))
                    }
                  />
                </label>
              </div>

              <label className="drawer-field">
                <span>Description</span>
                <textarea
                  className="inp project-textarea"
                  rows={3}
                  value={form.description}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      description: event.target.value,
                    }))
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Purpose</span>
                <textarea
                  className="inp project-textarea"
                  rows={3}
                  value={form.purpose}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      purpose: event.target.value,
                    }))
                  }
                />
              </label>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Input data</span>
                  <textarea
                    className="inp project-textarea"
                    rows={3}
                    value={form.input_data}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        input_data: event.target.value,
                      }))
                    }
                  />
                </label>

                <label className="drawer-field">
                  <span>Output data</span>
                  <textarea
                    className="inp project-textarea"
                    rows={3}
                    value={form.output_data}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        output_data: event.target.value,
                      }))
                    }
                  />
                </label>
              </div>

              <label className="drawer-field">
                <span>Affected users</span>
                <input
                  className="inp"
                  value={form.affected_users}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      affected_users: event.target.value,
                    }))
                  }
                />
              </label>

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeCreateModal}
                  disabled={saving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={saving}>
                  {saving ? 'Saving...' : 'Create'}
                </button>
              </div>
            </form>
          </section>
        </div>
      ) : null}
    </section>
  );
}
