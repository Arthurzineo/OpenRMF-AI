import { useState, type FormEvent } from 'react';

import { ApiError, apiClient } from '../lib/apiClient';
import { EntityEvidences } from './EntityEvidences';
import { UserSelect } from './UserSelect';
import { useToast } from './feedback/ToastContext';

const priorities = ['low', 'medium', 'high', 'critical'] as const;
const statuses = [
  'new',
  'under_review',
  'plan_defined',
  'in_mitigation',
  'waiting_evidence',
  'accepted',
  'mitigated',
  'monitoring',
  'closed',
] as const;
const createStatuses = ['new', 'under_review', 'plan_defined'] as const;
const treatmentDecisions = [
  'mitigate',
  'accept',
  'transfer',
  'avoid',
  'monitor',
] as const;

type Priority = (typeof priorities)[number];
type Status = (typeof statuses)[number];
type TreatmentDecision = (typeof treatmentDecisions)[number];

export type ManagementActionTarget =
  | { risk_id: string; profile_item_id?: never }
  | { profile_item_id: string; risk_id?: never };

export interface ManagementActionResponse {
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

type ManagementActionFormProps =
  | {
      mode?: 'create';
      target: ManagementActionTarget;
      onClose: () => void;
      onCreated: (action: ManagementActionResponse) => void | Promise<void>;
    }
  | {
      mode: 'edit';
      action: ManagementActionResponse;
      onClose: () => void;
      onDeleted?: (action: ManagementActionResponse) => void | Promise<void>;
      onUpdated: (action: ManagementActionResponse) => void | Promise<void>;
    };

interface BaseManagementActionFormProps {
  onClose: () => void;
}

interface FormState {
  title: string;
  description: string;
  owner_user_id: string;
  priority: Priority | '';
  due_date: string;
  status: Status;
  treatment_decision: TreatmentDecision | '';
  expected_evidence: string;
  residual_risk_notes: string;
}

type FieldErrors = Partial<
  Record<keyof FormState | 'risk_id' | 'profile_item_id', string>
>;

const emptyForm: FormState = {
  title: '',
  description: '',
  owner_user_id: '',
  priority: '',
  due_date: '',
  status: 'new',
  treatment_decision: '',
  expected_evidence: '',
  residual_risk_notes: '',
};

const priorityLabels: Record<Priority, string> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  critical: 'Critical',
};

const statusLabels: Record<Status, string> = {
  new: 'New',
  under_review: 'Under Review',
  plan_defined: 'Plan Defined',
  in_mitigation: 'In Mitigation',
  waiting_evidence: 'Waiting Evidence',
  accepted: 'Accepted',
  mitigated: 'Mitigated',
  monitoring: 'Monitoring',
  closed: 'Closed',
};

const treatmentDecisionLabels: Record<TreatmentDecision, string> = {
  mitigate: 'Mitigate',
  accept: 'Accept',
  transfer: 'Transfer',
  avoid: 'Avoid',
  monitor: 'Monitor',
};

function optionalString(value: string) {
  return value.trim() || null;
}

function formToPayload(form: FormState, target: ManagementActionTarget) {
  return {
    ...target,
    title: form.title.trim(),
    description: optionalString(form.description),
    treatment_decision: form.treatment_decision || null,
    owner_user_id: optionalString(form.owner_user_id),
    due_date: optionalString(form.due_date),
    priority: form.priority || null,
    status: form.status,
    expected_evidence: optionalString(form.expected_evidence),
    residual_risk_notes: optionalString(form.residual_risk_notes),
  };
}

function actionToTarget(
  action: ManagementActionResponse,
): ManagementActionTarget {
  if (action.risk_id) {
    return { risk_id: action.risk_id };
  }

  if (action.profile_item_id) {
    return { profile_item_id: action.profile_item_id };
  }

  return { risk_id: '' };
}

function actionToForm(action: ManagementActionResponse): FormState {
  return {
    title: action.title,
    description: action.description ?? '',
    owner_user_id: action.owner_user_id ?? '',
    priority: isPriority(action.priority) ? action.priority : '',
    due_date: action.due_date ?? '',
    status: isStatus(action.status) ? action.status : 'new',
    treatment_decision: isTreatmentDecision(action.treatment_decision)
      ? action.treatment_decision
      : '',
    expected_evidence: action.expected_evidence ?? '',
    residual_risk_notes: action.residual_risk_notes ?? '',
  };
}

function validateForm(form: FormState): FieldErrors {
  const errors: FieldErrors = {};

  if (!form.title.trim()) {
    errors.title = 'Title is required.';
  }
  if (form.due_date && !/^\d{4}-\d{2}-\d{2}$/.test(form.due_date)) {
    errors.due_date = 'Due date must use YYYY-MM-DD.';
  }

  return errors;
}

function fieldErrorsFromApi(error: ApiError): FieldErrors {
  if (
    !error.details ||
    typeof error.details !== 'object' ||
    Array.isArray(error.details)
  ) {
    return {};
  }

  const details = error.details as Record<string, unknown>;
  return Object.fromEntries(
    Object.entries(details)
      .map(([field, messages]) => {
        if (Array.isArray(messages)) {
          return [field, messages.map(String).join(' ')];
        }
        if (typeof messages === 'string') {
          return [field, messages];
        }
        return [field, 'Invalid value.'];
      })
      .filter(([, message]) => Boolean(message)),
  ) as FieldErrors;
}

function actionErrorMessage(error: ApiError): string {
  if (error.status === 403) {
    return 'Closing this action requires admin role or being the action owner.';
  }
  if (error.status === 404) {
    return 'This management action was not found. Refreshing the list.';
  }
  if (error.status === 422 || error.code === 'invalid_status_transition') {
    return 'The selected status transition is not allowed by the workflow.';
  }

  return error.message;
}

function isPriority(value: string | null): value is Priority {
  return priorities.some((priority) => priority === value);
}

function isStatus(value: string | null): value is Status {
  return statuses.some((status) => status === value);
}

function isTreatmentDecision(value: string | null): value is TreatmentDecision {
  return treatmentDecisions.some((decision) => decision === value);
}

function dialogTitle(props: ManagementActionFormProps) {
  return props.mode === 'edit'
    ? 'Edit treatment action'
    : 'New treatment action';
}

function initialForm(props: ManagementActionFormProps) {
  return props.mode === 'edit' ? actionToForm(props.action) : emptyForm;
}

function formTarget(props: ManagementActionFormProps) {
  return props.mode === 'edit' ? actionToTarget(props.action) : props.target;
}

export function ManagementActionForm(props: ManagementActionFormProps) {
  const { onClose } = props as BaseManagementActionFormProps;
  const toast = useToast();
  const [form, setForm] = useState<FormState>(() => initialForm(props));
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [saving, setSaving] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const isEdit = props.mode === 'edit';
  const title = dialogTitle(props);
  const statusOptions = isEdit ? statuses : createStatuses;

  function updateForm<K extends keyof FormState>(
    field: K,
    value: FormState[K],
  ) {
    setForm((current) => ({ ...current, [field]: value }));
    setFieldErrors((current) => ({ ...current, [field]: undefined }));
  }

  async function submitForm(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const clientErrors = validateForm(form);
    if (Object.keys(clientErrors).length > 0) {
      setFieldErrors(clientErrors);
      return;
    }

    setSaving(true);
    setFieldErrors({});

    try {
      let saved: ManagementActionResponse | null | undefined;
      if (props.mode === 'edit') {
        saved = await apiClient.put<ManagementActionResponse>(
          `/management/actions/${props.action.id}`,
          formToPayload(form, formTarget(props)),
        );
      } else {
        saved = await apiClient.post<ManagementActionResponse>(
          '/management/actions/',
          formToPayload(form, formTarget(props)),
        );
      }

      if (!saved) {
        throw new Error('empty management action response');
      }

      toast.info(
        isEdit ? 'Management action updated' : 'Management action created',
      );
      if (props.mode === 'edit') {
        await props.onUpdated(saved);
      } else {
        await props.onCreated(saved);
      }
    } catch (incomingError) {
      if (incomingError instanceof ApiError && incomingError.status === 422) {
        setFieldErrors(fieldErrorsFromApi(incomingError));
        toast.error(actionErrorMessage(incomingError));
        return;
      }

      if (incomingError instanceof ApiError) {
        toast.error(actionErrorMessage(incomingError));
        if (incomingError.status === 404 && props.mode === 'edit') {
          await props.onDeleted?.(props.action);
          onClose();
        }
      } else {
        toast.error(incomingError as Error);
      }
    } finally {
      setSaving(false);
    }
  }

  async function deleteAction() {
    if (props.mode !== 'edit' || deleting || saving) {
      return;
    }

    const action = props.action;
    const confirmed = window.confirm(
      `Delete management action "${action.title}"? This permanently deletes the action, removes it from Kanban, and deletes related evidences. This cannot be undone.`,
    );
    if (!confirmed) {
      return;
    }

    setDeleting(true);
    try {
      await apiClient.delete(`/management/actions/${action.id}`);
      toast.info('Management action deleted');
      await props.onDeleted?.(action);
    } catch (incomingError) {
      if (incomingError instanceof ApiError) {
        toast.error(actionErrorMessage(incomingError));
        if (incomingError.status === 404) {
          await props.onDeleted?.(action);
          onClose();
        }
      } else {
        toast.error(incomingError as Error);
      }
    } finally {
      setDeleting(false);
    }
  }

  return (
    <div
      className="drawer-overlay"
      role="presentation"
      onMouseDown={() => !saving && !deleting && onClose()}
    >
      <section
        aria-label={title}
        aria-modal="true"
        className="project-modal management-action-modal card"
        role="dialog"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <form
          className="drawer-form"
          onSubmit={(event) => void submitForm(event)}
        >
          <div className="drawer-head">
            <div>
              <p className="label">Manage</p>
              <h2 className="h2">{title}</h2>
            </div>
            <button
              className="btn sm gh"
              type="button"
              onClick={onClose}
              disabled={saving || deleting}
            >
              Close
            </button>
          </div>

          <label className="drawer-field">
            <span>Title</span>
            <input
              aria-label="Title"
              className="inp"
              value={form.title}
              aria-invalid={Boolean(fieldErrors.title)}
              onChange={(event) => updateForm('title', event.target.value)}
            />
            <FieldError message={fieldErrors.title} />
          </label>

          <label className="drawer-field">
            <span>Description</span>
            <textarea
              aria-label="Description"
              className="inp management-action-textarea"
              rows={3}
              value={form.description}
              onChange={(event) =>
                updateForm('description', event.target.value)
              }
            />
            <FieldError message={fieldErrors.description} />
          </label>

          <div className="drawer-grid">
            <label className="drawer-field">
              <span>Owner</span>
              <UserSelect
                aria-label="Owner"
                value={form.owner_user_id || null}
                onChange={(userId) => updateForm('owner_user_id', userId ?? '')}
              />
              <FieldError message={fieldErrors.owner_user_id} />
            </label>

            <label className="drawer-field">
              <span>Due date</span>
              <input
                aria-label="Due date"
                className="inp"
                type="date"
                value={form.due_date}
                aria-invalid={Boolean(fieldErrors.due_date)}
                onChange={(event) => updateForm('due_date', event.target.value)}
              />
              <FieldError message={fieldErrors.due_date} />
            </label>
          </div>

          <div className="drawer-grid">
            <label className="drawer-field">
              <span>Priority</span>
              <select
                aria-label="Priority"
                className="inp"
                value={form.priority}
                onChange={(event) =>
                  updateForm('priority', event.target.value as Priority | '')
                }
              >
                <option value="">Not set</option>
                {priorities.map((priority) => (
                  <option value={priority} key={priority}>
                    {priorityLabels[priority]}
                  </option>
                ))}
              </select>
              <FieldError message={fieldErrors.priority} />
            </label>

            <label className="drawer-field">
              <span>Status</span>
              <select
                aria-label="Status"
                className="inp"
                value={form.status}
                onChange={(event) =>
                  updateForm('status', event.target.value as Status)
                }
              >
                {statusOptions.map((status) => (
                  <option value={status} key={status}>
                    {statusLabels[status]}
                  </option>
                ))}
              </select>
              <FieldError message={fieldErrors.status} />
            </label>
          </div>

          <label className="drawer-field">
            <span>Treatment decision</span>
            <select
              aria-label="Treatment decision"
              className="inp"
              value={form.treatment_decision}
              onChange={(event) =>
                updateForm(
                  'treatment_decision',
                  event.target.value as TreatmentDecision | '',
                )
              }
            >
              <option value="">Not set</option>
              {treatmentDecisions.map((decision) => (
                <option value={decision} key={decision}>
                  {treatmentDecisionLabels[decision]}
                </option>
              ))}
            </select>
            <FieldError message={fieldErrors.treatment_decision} />
          </label>

          <label className="drawer-field">
            <span>Expected evidence</span>
            <textarea
              aria-label="Expected evidence"
              className="inp management-action-textarea"
              rows={3}
              value={form.expected_evidence}
              onChange={(event) =>
                updateForm('expected_evidence', event.target.value)
              }
            />
            <FieldError message={fieldErrors.expected_evidence} />
          </label>

          <label className="drawer-field">
            <span>Residual risk notes</span>
            <textarea
              aria-label="Residual risk notes"
              className="inp management-action-textarea"
              rows={3}
              value={form.residual_risk_notes}
              onChange={(event) =>
                updateForm('residual_risk_notes', event.target.value)
              }
            />
            <FieldError message={fieldErrors.residual_risk_notes} />
          </label>

          <div className="drawer-actions">
            {isEdit ? (
              <button
                aria-label="Delete action"
                className="btn gh danger"
                type="button"
                onClick={() => void deleteAction()}
                disabled={saving || deleting}
              >
                {deleting ? 'Deleting...' : 'Delete'}
              </button>
            ) : null}
            <button
              className="btn gh"
              type="button"
              onClick={onClose}
              disabled={saving || deleting}
            >
              Cancel
            </button>
            <button
              className="btn acc"
              type="submit"
              disabled={saving || deleting}
            >
              {saving ? 'Saving...' : isEdit ? 'Save changes' : 'Create action'}
            </button>
          </div>
        </form>
        {props.mode === 'edit' ? (
          <EntityEvidences
            entityType="management_action"
            entityId={props.action.id}
            title="Action evidences"
          />
        ) : null}
      </section>
    </div>
  );
}

function FieldError({ message }: { message?: string }) {
  return message ? (
    <span className="form-field-error" role="alert">
      {message}
    </span>
  ) : null;
}
