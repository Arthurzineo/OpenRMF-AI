import { PolicyVersions } from '../components/PolicyVersions';
import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';
import { useSearchParams } from 'react-router-dom';

import { EntityEvidences } from '../components/EntityEvidences';
import { UserSelect } from '../components/UserSelect';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient } from '../lib/apiClient';
import { formatOwnerName } from '../lib/owners';
import { ActionGovernanceEdit, useCan } from '../lib/rbac';
import { useOrgMembers } from '../lib/useOrgMembers';

const GOVERNANCE_TYPES = [
  'ai_policy',
  'roles_responsibilities',
  'risk_appetite',
  'approval_criteria',
  'review_frequency',
  'documentation_requirement',
  'incident_response_criteria',
  'other',
] as const;

const GOVERNANCE_STATUSES = [
  'draft',
  'active',
  'under_review',
  'deprecated',
] as const;

type GovernanceType = (typeof GOVERNANCE_TYPES)[number];
type GovernanceStatus = (typeof GOVERNANCE_STATUSES)[number];

interface GovernanceItem {
  severity_limit?: number;
  id: string;
  organization_id: string;
  type: GovernanceType;
  title: string;
  description: string | null;
  status: GovernanceStatus;
  maturity_level: number | null;
  owner_user_id: string | null;
  last_review_at: string | null;
  next_review_at: string | null;
  evidence_required: boolean;
  created_at: string;
  updated_at: string;
}

interface GovernanceFormState {
  severity_limit: string;
  type: GovernanceType;
  title: string;
  description: string;
  status: GovernanceStatus;
  maturity_level: string;
  owner_user_id: string;
  last_review_at: string;
  next_review_at: string;
  evidence_required: boolean;
}

type DrawerMode = 'create' | 'edit';

const emptyForm: GovernanceFormState = {
  type: 'ai_policy',
  title: '',
  severity_limit: '',
  description: '',
  status: 'draft',
  maturity_level: '',
  owner_user_id: '',
  last_review_at: '',
  next_review_at: '',
  evidence_required: false,
};

const typeLabels: Record<GovernanceType, string> = {
  ai_policy: 'AI Policy',
  roles_responsibilities: 'Roles & Responsibilities',
  risk_appetite: 'Risk Appetite',
  approval_criteria: 'Approval Criteria',
  review_frequency: 'Review Frequency',
  documentation_requirement: 'Documentation Requirement',
  incident_response_criteria: 'Incident Response Criteria',
  other: 'Other',
};

const statusLabels: Record<GovernanceStatus, string> = {
  draft: 'Draft',
  active: 'Active',
  under_review: 'Under review',
  deprecated: 'Deprecated',
};

const statusBadgeClass: Record<GovernanceStatus, string> = {
  draft: 'med',
  active: 'low',
  under_review: 'high',
  deprecated: '',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'GOVERNANCE_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load governance.',
    status: 0,
  });
}

function toDateInput(value: string | null) {
  if (!value) {
    return '';
  }

  return value.slice(0, 10);
}

function dateInputToTimestamp(value: string) {
  return value ? `${value}T00:00:00Z` : null;
}

function formatDate(value: string | null) {
  if (!value) {
    return 'Not set';
  }

  const dateOnly = value.slice(0, 10);
  const date = new Date(`${dateOnly}T00:00:00Z`);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeZone: 'UTC',
  }).format(date);
}

function isPastDate(value: string | null) {
  if (!value) {
    return false;
  }

  const dateOnly = value.slice(0, 10);
  const today = new Date().toISOString().slice(0, 10);

  return dateOnly < today;
}

function itemToForm(item: GovernanceItem): GovernanceFormState {
  return {
    type: item.type,
    title: item.title,
    severity_limit: item.severity_limit?.toString() ?? '',
    description: item.description ?? '',
    status: item.status,
    maturity_level:
      item.maturity_level == null ? '' : String(item.maturity_level),
    owner_user_id: item.owner_user_id ?? '',
    last_review_at: toDateInput(item.last_review_at),
    next_review_at: toDateInput(item.next_review_at),
    evidence_required: item.evidence_required,
  };
}

function formToPayload(form: GovernanceFormState) {
  return {
    type: form.type,
    ...(form.type === 'risk_appetite'
      ? { severity_limit: Number(form.severity_limit) }
      : {}),
    title: form.title.trim(),
    description: form.description.trim() || null,
    status: form.status,
    maturity_level:
      form.maturity_level === '' ? null : Number(form.maturity_level),
    owner_user_id: form.owner_user_id.trim() || null,
    last_review_at: dateInputToTimestamp(form.last_review_at),
    next_review_at: dateInputToTimestamp(form.next_review_at),
    evidence_required: form.evidence_required,
  };
}

export function GovernancePage() {
  const canEdit = useCan(ActionGovernanceEdit);
  const toast = useToast();
  const { members } = useOrgMembers();
  const [searchParams] = useSearchParams();
  const [items, setItems] = useState<GovernanceItem[]>([]);
  const [typeFilter, setTypeFilter] = useState<GovernanceType | ''>(() => {
    const requestedType = searchParams.get('type');
    return GOVERNANCE_TYPES.includes(requestedType as GovernanceType)
      ? (requestedType as GovernanceType)
      : '';
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [drawerMode, setDrawerMode] = useState<DrawerMode | null>(null);
  const [editingItem, setEditingItem] = useState<GovernanceItem | null>(null);
  const [form, setForm] = useState<GovernanceFormState>(emptyForm);
  const [saving, setSaving] = useState(false);

  const dashboardAlert = searchParams.get('alert') === 'reviews_due';
  const listPath = useMemo(() => {
    const params = new URLSearchParams();
    if (dashboardAlert) params.set('alert', 'reviews_due');
    if (typeFilter) {
      params.set('type', typeFilter);
    }

    const query = params.toString();
    return `/governance/items${query ? `?${query}` : ''}`;
  }, [dashboardAlert, typeFilter]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.get<GovernanceItem[]>(listPath);
      setItems(response ?? []);
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [listPath]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadItems();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadItems]);

  function openCreateDrawer() {
    setEditingItem(null);
    setForm(emptyForm);
    setDrawerMode('create');
  }

  function openEditDrawer(item: GovernanceItem) {
    setEditingItem(item);
    setForm(itemToForm(item));
    setDrawerMode('edit');
  }

  function closeDrawer() {
    if (saving) {
      return;
    }

    setDrawerMode(null);
    setEditingItem(null);
    setForm(emptyForm);
  }

  async function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!drawerMode) {
      return;
    }

    setSaving(true);
    try {
      const payload = formToPayload(form);
      if (drawerMode === 'create') {
        await apiClient.post<GovernanceItem>('/governance/items', payload);
        toast.info('Governance item created');
      } else if (editingItem) {
        await apiClient.put<GovernanceItem>(
          `/governance/items/${editingItem.id}`,
          payload,
        );
        toast.info('Governance item updated');
      }

      setDrawerMode(null);
      setEditingItem(null);
      setForm(emptyForm);
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function deleteItem(item: GovernanceItem) {
    const confirmed = window.confirm(
      `Delete governance item "${item.title}"? This permanently removes the artifact, its linked evidences, and its review schedule. This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    try {
      await apiClient.delete<null>(`/governance/items/${item.id}`);
      toast.info('Governance item deleted');
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    }
  }

  const activeCount = items.filter((item) => item.status === 'active').length;
  const overdueCount = items.filter((item) =>
    isPastDate(item.next_review_at),
  ).length;
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );

  return (
    <section className="governance-page">
      <header className="governance-page-header">
        <div>
          <h1 className="h1">Governance</h1>
          {dashboardAlert && (
            <p>
              Reviews overdue or due in 30 days ·{' '}
              <a href="/governance">Clear alert filter</a>
            </p>
          )}
          <p className="muted governance-page-subtitle">
            Global AI RMF artifacts for the active organization.
          </p>
        </div>
        <div className="governance-page-actions">
          <span className="mono dim">
            {items.length} ITEMS · {activeCount} ACTIVE · {overdueCount} OVERDUE
          </span>
          {canEdit ? (
            <button
              className="btn acc"
              type="button"
              onClick={openCreateDrawer}
            >
              New artifact
            </button>
          ) : null}
        </div>
      </header>

      <div className="card governance-filter-card">
        <label
          className="governance-filter-label"
          htmlFor="governance-type-filter"
        >
          <span className="label">Type</span>
          <select
            className="inp"
            id="governance-type-filter"
            value={typeFilter}
            onChange={(event) =>
              setTypeFilter(event.target.value as GovernanceType | '')
            }
          >
            <option value="">All types</option>
            {GOVERNANCE_TYPES.map((type) => (
              <option value={type} key={type}>
                {typeLabels[type]}
              </option>
            ))}
          </select>
        </label>
      </div>

      {loading ? <SkeletonTable rows={6} /> : null}
      {!loading && error ? (
        <ErrorPanel error={error} onRetry={loadItems} />
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <section className="card governance-empty">
          <p className="label">Empty governance</p>
          <h2 className="h2">No governance items match this filter.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <section className="card governance-table-card">
          <table className="tbl">
            <thead>
              <tr>
                <th>Title</th>
                <th>Type</th>
                <th>Status</th>
                <th>Owner</th>
                <th>Maturity</th>
                <th>Next review</th>
                {canEdit ? <th>Actions</th> : null}
              </tr>
            </thead>
            <tbody>
              {items.map((item) => {
                const overdue = isPastDate(item.next_review_at);

                return (
                  <tr key={item.id}>
                    <td>
                      <div className="governance-title-cell">
                        <strong>{item.title}</strong>
                        {item.description ? (
                          <span className="muted">{item.description}</span>
                        ) : null}
                      </div>
                    </td>
                    <td>{typeLabels[item.type]}</td>
                    <td>
                      <span className={`bdg ${statusBadgeClass[item.status]}`}>
                        {statusLabels[item.status]}
                      </span>
                    </td>
                    <td>
                      {formatOwnerName(item.owner_user_id, ownerNamesById)}
                    </td>
                    <td>
                      {item.maturity_level == null
                        ? 'Not set'
                        : `${item.maturity_level} / 5`}
                    </td>
                    <td>
                      <span className={`bdg ${overdue ? 'crit' : ''}`}>
                        {formatDate(item.next_review_at)}
                      </span>
                    </td>
                    {canEdit ? (
                      <td>
                        <div className="governance-row-actions">
                          <button
                            className="btn sm"
                            type="button"
                            onClick={() => openEditDrawer(item)}
                          >
                            Edit
                          </button>
                          <button
                            className="btn sm gh"
                            type="button"
                            onClick={() => void deleteItem(item)}
                          >
                            Delete
                          </button>
                        </div>
                      </td>
                    ) : null}
                  </tr>
                );
              })}
            </tbody>
          </table>
        </section>
      ) : null}

      {drawerMode ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeDrawer}
        >
          <aside
            aria-label={
              drawerMode === 'create'
                ? 'Create governance item'
                : 'Edit governance item'
            }
            className="drawer"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitForm(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">
                    {drawerMode === 'create' ? 'New artifact' : 'Edit artifact'}
                  </p>
                  <h2 className="h2">Governance item</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeDrawer}
                  disabled={saving}
                >
                  Close
                </button>
              </div>

              <label className="drawer-field">
                <span>Title</span>
                <input
                  className="inp"
                  required
                  value={form.title}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      title: event.target.value,
                    }))
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Type</span>
                <select
                  className="inp"
                  value={form.type}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      type: event.target.value as GovernanceType,
                    }))
                  }
                >
                  {GOVERNANCE_TYPES.map((type) => (
                    <option value={type} key={type}>
                      {typeLabels[type]}
                    </option>
                  ))}
                </select>
              </label>

              {form.type === 'risk_appetite' && (
                <label className="drawer-field">
                  <span>Maximum risk severity (1–25)</span>
                  <input
                    className="inp"
                    type="number"
                    min="1"
                    max="25"
                    placeholder="No automatic comparison"
                    value={form.severity_limit}
                    onChange={(e) =>
                      setForm({ ...form, severity_limit: e.target.value })
                    }
                  />
                  <small>
                    The lowest active limit applies. Activating any positive
                    limit permanently requires independent production and
                    evidence approval in this organization. Removing every limit
                    blocks new releases.
                  </small>
                </label>
              )}
              <label className="drawer-field">
                <span>Status</span>
                <select
                  className="inp"
                  value={form.status}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      status: event.target.value as GovernanceStatus,
                    }))
                  }
                >
                  {GOVERNANCE_STATUSES.map((status) => (
                    <option value={status} key={status}>
                      {statusLabels[status]}
                    </option>
                  ))}
                </select>
              </label>

              <label className="drawer-field">
                <span>Description</span>
                <textarea
                  className="inp governance-textarea"
                  rows={4}
                  value={form.description}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      description: event.target.value,
                    }))
                  }
                />
              </label>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Maturity</span>
                  <input
                    className="inp"
                    max="5"
                    min="0"
                    type="number"
                    value={form.maturity_level}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        maturity_level: event.target.value,
                      }))
                    }
                  />
                </label>

                <label className="drawer-field">
                  <span>Evidence required</span>
                  <select
                    className="inp"
                    value={form.evidence_required ? 'yes' : 'no'}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        evidence_required: event.target.value === 'yes',
                      }))
                    }
                  >
                    <option value="no">No</option>
                    <option value="yes">Yes</option>
                  </select>
                </label>
              </div>

              <label className="drawer-field">
                <span>Owner</span>
                <UserSelect
                  disabled={!canEdit || saving}
                  value={form.owner_user_id || null}
                  onChange={(userId) =>
                    setForm((current) => ({
                      ...current,
                      owner_user_id: userId ?? '',
                    }))
                  }
                />
              </label>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Last review</span>
                  <input
                    className="inp"
                    type="date"
                    value={form.last_review_at}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        last_review_at: event.target.value,
                      }))
                    }
                  />
                </label>

                <label className="drawer-field">
                  <span>Next review</span>
                  <input
                    className="inp"
                    type="date"
                    value={form.next_review_at}
                    onChange={(event) =>
                      setForm((current) => ({
                        ...current,
                        next_review_at: event.target.value,
                      }))
                    }
                  />
                </label>
              </div>

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeDrawer}
                  disabled={saving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={saving}>
                  {saving ? 'Saving...' : 'Save'}
                </button>
              </div>
            </form>
            {drawerMode === 'edit' && editingItem ? (
              <>
                <PolicyVersions key={editingItem.id} id={editingItem.id} />
                {editingItem.evidence_required ? (
                  <p className="muted">Evidence required for this item.</p>
                ) : null}
                <EntityEvidences
                  entityType="governance_item"
                  entityId={editingItem.id}
                  title="Governance evidences"
                />
              </>
            ) : null}
          </aside>
        </div>
      ) : null}
    </section>
  );
}
