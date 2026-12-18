import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';
import { Link, useNavigate, useParams } from 'react-router-dom';

import { AuditTrailDrawer } from '../components/audit/AuditTrailDrawer';
import { EntityEvidences } from '../components/EntityEvidences';
import {
  ManagementActionForm,
  type ManagementActionResponse,
} from '../components/ManagementActionForm';
import { ProjectSelect } from '../components/ProjectSelect';
import { UserSelect } from '../components/UserSelect';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { Skeleton, SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient } from '../lib/apiClient';
import { formatOwnerName } from '../lib/owners';
import {
  RISK_CATEGORIES,
  riskCategoryLabels,
  type RiskCategory,
} from '../lib/riskCategories';
import {
  ActionAuditRead,
  ActionManagementEdit,
  ActionMeasurementCreate,
  ActionRiskEdit,
  Can,
  useCan,
} from '../lib/rbac';
import { useOrgMembers } from '../lib/useOrgMembers';

type SeverityLabel = 'critical' | 'high' | 'medium' | 'low';
type RiskStatus =
  | 'new'
  | 'under_review'
  | 'measured'
  | 'treatment_planned'
  | 'in_treatment'
  | 'accepted'
  | 'mitigated'
  | 'monitoring'
  | 'closed';
type TreatmentDecision =
  | 'mitigate'
  | 'accept'
  | 'transfer'
  | 'avoid'
  | 'monitor';

interface Risk {
  id: string;
  project_id: string | null;
  title: string;
  description: string | null;
  source: string;
  category: string;
  cause: string | null;
  consequence: string | null;
  impact: number | null;
  probability: number | null;
  severity?: number | null;
  severity_label?: SeverityLabel | '';
  owner_user_id: string | null;
  status: string;
  treatment_decision: string | null;
  created_at: string;
  updated_at: string;
}

interface RiskEditFormState {
  project_id: string;
  title: string;
  description: string;
  category: RiskCategory;
  cause: string;
  consequence: string;
  impact: string;
  probability: string;
  owner_user_id: string;
  status: RiskStatus;
  treatment_decision: TreatmentDecision | '';
}

interface Measurement {
  id: string;
  risk_id: string;
  inherent_impact: number | null;
  inherent_probability: number | null;
  inherent_score?: number | null;
  residual_impact: number | null;
  residual_probability: number | null;
  residual_score?: number | null;
  confidence_level: string | null;
  detectability: string | null;
  existing_controls: string | null;
  notes: string | null;
  measured_by: string | null;
  created_at: string;
  updated_at: string;
}

interface ManagementAction {
  id: string;
  risk_id: string | null;
  profile_item_id: string | null;
  title: string;
  description: string | null;
  treatment_decision: string | null;
  owner_user_id: string | null;
  due_date: string | null;
  priority: string | null;
  status: string;
  expected_evidence: string | null;
  residual_risk_notes: string | null;
  created_at: string;
  updated_at: string;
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

const riskStatuses: RiskStatus[] = [
  'new',
  'under_review',
  'measured',
  'treatment_planned',
  'in_treatment',
  'accepted',
  'mitigated',
  'monitoring',
  'closed',
];

const treatmentDecisions: TreatmentDecision[] = [
  'mitigate',
  'accept',
  'transfer',
  'avoid',
  'monitor',
];

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'RISK_DETAIL_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load this risk.',
    status: 0,
  });
}

function compactId(value: string | null | undefined) {
  if (!value) {
    return 'Unassigned';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function formatDate(value: string | null | undefined) {
  if (!value) {
    return 'Not set';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(date);
}

function sentence(value: string | null | undefined) {
  return value?.trim() || 'Not provided';
}

function badgeLabel(value: string | null | undefined) {
  return value ? value.replaceAll('_', ' ') : 'Not set';
}

function pluralize(count: number, singular: string, plural: string) {
  return count === 1 ? singular : plural;
}

function optionalString(value: string) {
  return value.trim() || null;
}

function optionalInt(value: string) {
  const trimmed = value.trim();
  return trimmed ? Number(trimmed) : null;
}

function riskToEditForm(risk: Risk): RiskEditFormState {
  return {
    project_id: risk.project_id ?? '',
    title: risk.title,
    description: risk.description ?? '',
    category: risk.category as RiskCategory,
    cause: risk.cause ?? '',
    consequence: risk.consequence ?? '',
    impact: risk.impact == null ? '' : String(risk.impact),
    probability: risk.probability == null ? '' : String(risk.probability),
    owner_user_id: risk.owner_user_id ?? '',
    status: risk.status as RiskStatus,
    treatment_decision: (risk.treatment_decision ?? '') as
      | TreatmentDecision
      | '',
  };
}

function editFormToPayload(form: RiskEditFormState) {
  return {
    project_id: optionalString(form.project_id),
    title: form.title.trim(),
    description: optionalString(form.description),
    category: form.category,
    cause: optionalString(form.cause),
    consequence: optionalString(form.consequence),
    impact: optionalInt(form.impact),
    probability: optionalInt(form.probability),
    owner_user_id: optionalString(form.owner_user_id),
    status: form.status,
    treatment_decision: form.treatment_decision || null,
  };
}

function mutationErrorMessage(error: unknown) {
  if (error instanceof ApiError) {
    if (error.status === 403) {
      return 'You do not have permission to edit this risk.';
    }
    if (error.status === 404) {
      return 'This risk was not found.';
    }
    if (error.status === 422) {
      return error.message || 'Check the risk fields and try again.';
    }
    return error.message;
  }

  return error instanceof Error ? error.message : 'Could not update this risk.';
}

export function RiskDetail() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const toast = useToast();
  const riskId = id ?? '';
  const [risk, setRisk] = useState<Risk | null>(null);
  const [measurements, setMeasurements] = useState<Measurement[]>([]);
  const [actions, setActions] = useState<ManagementAction[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);
  const [auditOpen, setAuditOpen] = useState(false);
  const [actionFormOpen, setActionFormOpen] = useState(false);
  const [editingAction, setEditingAction] =
    useState<ManagementActionResponse | null>(null);
  const [editingRisk, setEditingRisk] = useState(false);
  const [riskForm, setRiskForm] = useState<RiskEditFormState | null>(null);
  const [riskSaving, setRiskSaving] = useState(false);
  const [riskDeleting, setRiskDeleting] = useState(false);
  const [deletingMeasurementId, setDeletingMeasurementId] = useState<
    string | null
  >(null);
  const canEditMeasurements = useCan(ActionRiskEdit);
  const canManageActions = useCan(ActionManagementEdit);
  const { members } = useOrgMembers();
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );

  const loadDetail = useCallback(async () => {
    if (!riskId) {
      setError(
        new ApiError({
          code: 'RISK_ID_REQUIRED',
          message: 'Invalid risk.',
          status: 0,
        }),
      );
      setLoading(false);
      return;
    }

    setLoading(true);
    setError(null);

    try {
      const [loadedRisk, loadedMeasurements, loadedActions] = await Promise.all(
        [
          apiClient.get<Risk>(`/risks/${riskId}`),
          apiClient.get<Measurement[]>(`/risks/${riskId}/measurements/`),
          apiClient.withMeta.get<ManagementAction[]>(
            `/risks/${riskId}/actions?page=1&page_size=100`,
          ),
        ],
      );

      setRisk(loadedRisk);
      setMeasurements(loadedMeasurements ?? []);
      setActions(loadedActions?.data ?? []);
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [riskId]);

  const loadActions = useCallback(async () => {
    if (!riskId) {
      return;
    }

    const loadedActions = await apiClient.withMeta.get<ManagementAction[]>(
      `/risks/${riskId}/actions?page=1&page_size=100`,
    );
    setActions(loadedActions?.data ?? []);
  }, [riskId]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadDetail();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadDetail]);

  function openRiskEditor() {
    if (!risk) {
      return;
    }
    setRiskForm(riskToEditForm(risk));
    setEditingRisk(true);
  }

  function closeRiskEditor() {
    if (riskSaving || riskDeleting) {
      return;
    }
    setEditingRisk(false);
    setRiskForm(null);
  }

  function updateRiskForm<K extends keyof RiskEditFormState>(
    field: K,
    value: RiskEditFormState[K],
  ) {
    setRiskForm((current) =>
      current ? { ...current, [field]: value } : current,
    );
  }

  async function submitRiskEdit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!risk || !riskForm || riskSaving) {
      return;
    }

    setRiskSaving(true);
    try {
      const updated = await apiClient.put<Risk>(
        `/risks/${risk.id}`,
        editFormToPayload(riskForm),
      );
      if (updated) {
        setRisk(updated);
      } else {
        await loadDetail();
      }
      toast.info('Risk updated');
      setEditingRisk(false);
      setRiskForm(null);
    } catch (incomingError) {
      toast.error(mutationErrorMessage(incomingError));
      if (incomingError instanceof ApiError && incomingError.status === 404) {
        navigate('/risks');
      }
    } finally {
      setRiskSaving(false);
    }
  }

  async function deleteRisk() {
    if (!risk || riskDeleting) {
      return;
    }

    const measurementCount = measurements.length;
    const actionCount = actions.length;
    const confirmed = window.confirm(
      `Delete risk "${risk.title}"? This permanently deletes ${measurementCount} ${pluralize(
        measurementCount,
        'measurement',
        'measurements',
      )} and ${actionCount} ${pluralize(
        actionCount,
        'treatment action',
        'treatment actions',
      )}. Evidence linked to this risk, its measurements, and its treatment actions is also deleted. Deleted treatment actions disappear from Kanban. This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    setRiskDeleting(true);
    try {
      await apiClient.delete(`/risks/${risk.id}`);
      toast.info('Risk deleted');
      navigate('/risks');
    } catch (incomingError) {
      toast.error(mutationErrorMessage(incomingError));
      if (incomingError instanceof ApiError && incomingError.status === 404) {
        navigate('/risks');
      }
    } finally {
      setRiskDeleting(false);
    }
  }

  async function deleteMeasurement(item: Measurement) {
    if (deletingMeasurementId || !risk) return;
    if (
      !window.confirm(
        `Delete measurement ${compactId(item.id)}? The risk score will be restored from the latest remaining scored measurement, or cleared if none remains. Evidence linked to this measurement is deleted and its file cleanup is asynchronous. This cannot be undone.`,
      )
    )
      return;

    setDeletingMeasurementId(item.id);
    try {
      await apiClient.delete(`/measurements/${item.id}`);
      await loadDetail();
      toast.info('Measurement deleted');
    } catch (incomingError) {
      toast.error(mutationErrorMessage(incomingError));
    } finally {
      setDeletingMeasurementId(null);
    }
  }

  if (loading) {
    return (
      <section className="risk-detail-page">
        <section className="card risk-detail-loading">
          <Skeleton variant="text" className="risk-detail-skeleton-title" />
          <Skeleton className="risk-detail-skeleton-block" />
        </section>
        <SkeletonTable rows={4} />
      </section>
    );
  }

  if (error) {
    return <ErrorPanel error={error} onRetry={loadDetail} />;
  }

  if (!risk) {
    return (
      <section className="card risk-detail-empty">
        <p className="label">Risk Detail</p>
        <h1 className="h1">Risk not found.</h1>
      </section>
    );
  }

  const severityLabel = risk.severity_label || '';

  return (
    <section className="risk-detail-page">
      <header className="risk-detail-header">
        <div>
          <p className="label">Risk Detail</p>
          <h1 className="h1">{risk.title}</h1>
          <p className="muted risk-detail-subtitle">
            {risk.description || 'No description provided.'}
          </p>
        </div>
        <div className="risk-detail-actions">
          {severityLabel ? (
            <span className={`bdg ${severityBadgeClass[severityLabel]}`}>
              {risk.severity ?? '-'} - {severityLabels[severityLabel]}
            </span>
          ) : (
            <span className="bdg">Not measured</span>
          )}
          <Can action={ActionMeasurementCreate}>
            <Link className="btn acc" to={`/risks/${risk.id}/measure`}>
              New measurement
            </Link>
          </Can>
          <Can action={ActionRiskEdit}>
            <button className="btn gh" type="button" onClick={openRiskEditor}>
              Edit risk
            </button>
            <button
              className="btn gh danger"
              type="button"
              onClick={() => void deleteRisk()}
              disabled={riskDeleting}
            >
              {riskDeleting ? 'Deleting...' : 'Delete risk'}
            </button>
          </Can>
          <Can action={ActionManagementEdit}>
            <button
              className="btn"
              type="button"
              onClick={() => setActionFormOpen(true)}
            >
              New treatment action
            </button>
          </Can>
          <Can action={ActionAuditRead}>
            <button
              className="btn gh"
              type="button"
              onClick={() => setAuditOpen(true)}
            >
              History
            </button>
          </Can>
        </div>
      </header>

      <section className="risk-detail-summary">
        <article className="card risk-detail-summary-card">
          <p className="label">Cause</p>
          <p>{sentence(risk.cause)}</p>
        </article>
        <article className="card risk-detail-summary-card">
          <p className="label">Consequence</p>
          <p>{sentence(risk.consequence)}</p>
        </article>
        <article className="card risk-detail-summary-card">
          <p className="label">Risk context</p>
          <dl className="risk-detail-kv">
            <div>
              <dt>Category</dt>
              <dd>{badgeLabel(risk.category)}</dd>
            </div>
            <div>
              <dt>Status</dt>
              <dd>{badgeLabel(risk.status)}</dd>
            </div>
            <div>
              <dt>Owner</dt>
              <dd>{formatOwnerName(risk.owner_user_id, ownerNamesById)}</dd>
            </div>
          </dl>
        </article>
      </section>

      <EntityEvidences
        entityType="risk"
        entityId={risk.id}
        title="Risk evidences"
      />

      <section
        tabIndex={0}
        className="card risk-detail-table-card"
        aria-label="Measurements"
      >
        <div className="risk-detail-section-head">
          <div>
            <p className="label">Measurements</p>
            <h2 className="h2">
              {measurements.length} linked measurement
              {measurements.length === 1 ? '' : 's'}
            </h2>
          </div>
          <span className="mono dim">GET /risks/{'{id}'}/measurements</span>
        </div>
        {measurements.length === 0 ? (
          <div className="risk-detail-empty-inline">
            No measurements recorded for this risk.
          </div>
        ) : (
          <table className="tbl">
            <thead>
              <tr>
                <th>ID</th>
                <th>Inherent</th>
                <th>Residual</th>
                <th>Confidence</th>
                <th>Detectability</th>
                <th>Measured by</th>
                <th>Created</th>
                {canEditMeasurements ? <th>Actions</th> : null}
              </tr>
            </thead>
            <tbody>
              {measurements.map((measurement) => (
                <tr key={measurement.id}>
                  <td className="mono dim">{compactId(measurement.id)}</td>
                  <td>
                    <strong>{measurement.inherent_score ?? '-'}</strong>
                    <span className="muted">
                      {' '}
                      ({measurement.inherent_impact ?? '-'} x{' '}
                      {measurement.inherent_probability ?? '-'})
                    </span>
                  </td>
                  <td>
                    <strong>{measurement.residual_score ?? '-'}</strong>
                    <span className="muted">
                      {' '}
                      ({measurement.residual_impact ?? '-'} x{' '}
                      {measurement.residual_probability ?? '-'})
                    </span>
                  </td>
                  <td>{badgeLabel(measurement.confidence_level)}</td>
                  <td>{badgeLabel(measurement.detectability)}</td>
                  <td className="mono">{compactId(measurement.measured_by)}</td>
                  <td className="mono dim">
                    {formatDate(measurement.created_at)}
                  </td>
                  {canEditMeasurements ? (
                    <td>
                      <Link
                        className="btn gh"
                        aria-label={`Edit measurement ${compactId(measurement.id)}`}
                        to={`/risks/${risk.id}/measure?measurement_id=${measurement.id}`}
                      >
                        Edit
                      </Link>
                      <button
                        className="btn gh danger"
                        type="button"
                        aria-label={`Delete measurement ${compactId(measurement.id)}`}
                        disabled={deletingMeasurementId !== null}
                        onClick={() => void deleteMeasurement(measurement)}
                      >
                        {deletingMeasurementId === measurement.id
                          ? 'Deleting...'
                          : 'Delete'}
                      </button>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>

      <section
        tabIndex={0}
        className="card risk-detail-table-card"
        aria-label="Management actions"
      >
        <div className="risk-detail-section-head">
          <div>
            <p className="label">Management actions</p>
            <h2 className="h2">
              {actions.length} linked action{actions.length === 1 ? '' : 's'}
            </h2>
          </div>
          <span className="mono dim">GET /risks/{'{id}'}/actions</span>
        </div>
        {actions.length === 0 ? (
          <div className="risk-detail-empty-inline">
            No management actions linked to this risk.
          </div>
        ) : (
          <table className="tbl">
            <thead>
              <tr>
                <th>ID</th>
                <th>Action</th>
                <th>Treatment</th>
                <th>Priority</th>
                <th>Status</th>
                <th>Owner</th>
                <th>Due</th>
                {canManageActions ? <th></th> : null}
              </tr>
            </thead>
            <tbody>
              {actions.map((action) => (
                <tr key={action.id}>
                  <td className="mono dim">{compactId(action.id)}</td>
                  <td>
                    <div className="projects-title-cell">
                      <strong>{action.title}</strong>
                      {action.description ? (
                        <span className="muted">{action.description}</span>
                      ) : null}
                    </div>
                  </td>
                  <td>{badgeLabel(action.treatment_decision)}</td>
                  <td>{badgeLabel(action.priority)}</td>
                  <td>{badgeLabel(action.status)}</td>
                  <td>
                    {formatOwnerName(action.owner_user_id, ownerNamesById)}
                  </td>
                  <td>{action.due_date || 'Not set'}</td>
                  {canManageActions ? (
                    <td>
                      <button
                        aria-label={`Edit ${action.title}`}
                        className="btn sm gh"
                        type="button"
                        onClick={() => setEditingAction(action)}
                      >
                        Edit
                      </button>
                    </td>
                  ) : null}
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </section>
      <AuditTrailDrawer
        entityId={risk.id}
        entityType="risk"
        open={auditOpen}
        title={`History - ${risk.title}`}
        onClose={() => setAuditOpen(false)}
      />
      {actionFormOpen ? (
        <ManagementActionForm
          target={{ risk_id: risk.id }}
          onClose={() => setActionFormOpen(false)}
          onCreated={async () => {
            setActionFormOpen(false);
            await loadActions();
          }}
        />
      ) : null}
      {editingAction ? (
        <ManagementActionForm
          mode="edit"
          action={editingAction}
          onClose={() => setEditingAction(null)}
          onDeleted={async () => {
            setEditingAction(null);
            await loadActions();
          }}
          onUpdated={async () => {
            setEditingAction(null);
            await loadActions();
          }}
        />
      ) : null}
      {editingRisk && riskForm ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeRiskEditor}
        >
          <section
            aria-label="Edit risk"
            aria-modal="true"
            className="project-modal card"
            role="dialog"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitRiskEdit(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">Risk</p>
                  <h2 className="h2">Edit risk</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeRiskEditor}
                  disabled={riskSaving}
                >
                  Close
                </button>
              </div>

              <label className="drawer-field">
                <span>Title</span>
                <input
                  aria-label="Title"
                  className="inp"
                  required
                  value={riskForm.title}
                  onChange={(event) =>
                    updateRiskForm('title', event.target.value)
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Description</span>
                <textarea
                  aria-label="Description"
                  className="inp"
                  rows={3}
                  value={riskForm.description}
                  onChange={(event) =>
                    updateRiskForm('description', event.target.value)
                  }
                />
              </label>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Category</span>
                  <select
                    aria-label="Category"
                    className="inp"
                    value={riskForm.category}
                    onChange={(event) =>
                      updateRiskForm(
                        'category',
                        event.target.value as RiskCategory,
                      )
                    }
                  >
                    {RISK_CATEGORIES.map((category) => (
                      <option key={category} value={category}>
                        {riskCategoryLabels[category]}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="drawer-field">
                  <span>Status</span>
                  <select
                    aria-label="Status"
                    className="inp"
                    value={riskForm.status}
                    onChange={(event) =>
                      updateRiskForm('status', event.target.value as RiskStatus)
                    }
                  >
                    {riskStatuses.map((status) => (
                      <option key={status} value={status}>
                        {badgeLabel(status)}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Project</span>
                  <ProjectSelect
                    aria-label="Project"
                    value={riskForm.project_id || null}
                    onChange={(projectId) =>
                      updateRiskForm('project_id', projectId ?? '')
                    }
                  />
                </label>
                <label className="drawer-field">
                  <span>Owner</span>
                  <UserSelect
                    aria-label="Owner"
                    value={riskForm.owner_user_id || null}
                    onChange={(userId) =>
                      updateRiskForm('owner_user_id', userId ?? '')
                    }
                  />
                </label>
              </div>

              <div className="drawer-grid">
                <label className="drawer-field">
                  <span>Impact</span>
                  <input
                    aria-label="Impact"
                    className="inp"
                    min={1}
                    max={5}
                    type="number"
                    value={riskForm.impact}
                    onChange={(event) =>
                      updateRiskForm('impact', event.target.value)
                    }
                  />
                </label>
                <label className="drawer-field">
                  <span>Probability</span>
                  <input
                    aria-label="Probability"
                    className="inp"
                    min={1}
                    max={5}
                    type="number"
                    value={riskForm.probability}
                    onChange={(event) =>
                      updateRiskForm('probability', event.target.value)
                    }
                  />
                </label>
              </div>
              <p className="muted risk-detail-measure-note">
                Impact and probability are updated by the latest measurement
                (Measure).
              </p>

              <label className="drawer-field">
                <span>Treatment decision</span>
                <select
                  aria-label="Treatment decision"
                  className="inp"
                  value={riskForm.treatment_decision}
                  onChange={(event) =>
                    updateRiskForm(
                      'treatment_decision',
                      event.target.value as TreatmentDecision | '',
                    )
                  }
                >
                  <option value="">Not set</option>
                  {treatmentDecisions.map((decision) => (
                    <option key={decision} value={decision}>
                      {badgeLabel(decision)}
                    </option>
                  ))}
                </select>
              </label>

              <label className="drawer-field">
                <span>Cause</span>
                <textarea
                  aria-label="Cause"
                  className="inp"
                  rows={2}
                  value={riskForm.cause}
                  onChange={(event) =>
                    updateRiskForm('cause', event.target.value)
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Consequence</span>
                <textarea
                  aria-label="Consequence"
                  className="inp"
                  rows={2}
                  value={riskForm.consequence}
                  onChange={(event) =>
                    updateRiskForm('consequence', event.target.value)
                  }
                />
              </label>

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeRiskEditor}
                  disabled={riskSaving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={riskSaving}>
                  {riskSaving ? 'Saving...' : 'Save risk'}
                </button>
              </div>
            </form>
          </section>
        </div>
      ) : null}
    </section>
  );
}
