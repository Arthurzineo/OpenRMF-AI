import type { Dispatch, FormEvent, SetStateAction } from 'react';

import { UserSelect } from '../../components/UserSelect';
import {
  AI_TYPES,
  aiTypeLabels,
  CRITICALITIES,
  criticalityLabels,
  ENVIRONMENTS,
  environmentLabels,
  PROJECT_STATUSES,
  projectStatusLabels,
  type AIType,
  type Criticality,
  type Environment,
  type ProjectFormState,
  type ProjectStatus,
} from './projectDetailTypes';

export function ProjectEditModal({
  form,
  savingProject,
  onClose,
  onSubmit,
  setForm,
  canRetire,
}: {
  form: ProjectFormState;
  savingProject: boolean;
  onClose: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  setForm: Dispatch<SetStateAction<ProjectFormState>>;
  canRetire: boolean;
}) {
  return (
    <div className="drawer-overlay" onMouseDown={onClose} role="presentation">
      <aside
        aria-label="Edit project"
        aria-modal="true"
        className="drawer"
        onMouseDown={(event) => event.stopPropagation()}
        role="dialog"
      >
        <form className="drawer-form" onSubmit={onSubmit}>
          <div className="drawer-head">
            <div>
              <p className="label">Project</p>
              <h2 className="h2">Edit project</h2>
            </div>
            <button
              className="btn sm gh"
              disabled={savingProject}
              onClick={onClose}
              type="button"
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
                setForm((current) => ({ ...current, name: event.target.value }))
              }
            />
          </label>

          <label className="drawer-field">
            <span>Description</span>
            <textarea
              className="inp project-map-textarea"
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
            <span>Owner</span>
            <UserSelect
              disabled={!canRetire}
              value={form.owner_user_id || null}
              emptyLabel="Unassigned"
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
                  <option key={type} value={type}>
                    {aiTypeLabels[type]}
                  </option>
                ))}
              </select>
            </label>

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
                  <option key={environment} value={environment}>
                    {environmentLabels[environment]}
                  </option>
                ))}
              </select>
            </label>

            <label className="drawer-field">
              <span>Status</span>
              <select
                className="inp"
                disabled={form.status === 'retired'}
                value={form.status}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    status: event.target.value as ProjectStatus,
                  }))
                }
              >
                {PROJECT_STATUSES.filter(
                  (status) => status !== 'retired' || form.status === 'retired',
                ).map((status) => (
                  <option key={status} value={status}>
                    {projectStatusLabels[status]}
                  </option>
                ))}
              </select>
            </label>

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
                  <option key={criticality} value={criticality}>
                    {criticalityLabels[criticality]}
                  </option>
                ))}
              </select>
            </label>
          </div>

          <fieldset className="drawer-field">
            <legend>Retirement plan</legend>
            <p className="muted">
              Draft communication, rollback, and record retention here. Save the
              plan before approval. Only an administrator or AI governance
              manager can approve and execute retirement.
            </p>
            {(
              [
                [
                  'retirement_communication_plan',
                  'Communication to affected users',
                ],
                ['retirement_rollback_plan', 'Rollback or service continuity'],
                ['retirement_retention_plan', 'Record and data retention'],
              ] as const
            ).map(([name, label]) => (
              <label className="drawer-field" key={name}>
                <span>{label}</span>
                <textarea
                  className="inp project-map-textarea"
                  maxLength={4000}
                  disabled={form.status === 'retired'}
                  rows={3}
                  value={form[name]}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      [name]: event.target.value,
                    }))
                  }
                />
              </label>
            ))}
          </fieldset>

          <label className="drawer-field">
            <span>Purpose</span>
            <textarea
              className="inp project-map-textarea"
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

          <label className="drawer-field">
            <span>Input data</span>
            <textarea
              className="inp project-map-textarea"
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
              className="inp project-map-textarea"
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

          <label className="drawer-field">
            <span>Affected users</span>
            <textarea
              className="inp project-map-textarea"
              rows={3}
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
              disabled={savingProject}
              onClick={onClose}
              type="button"
            >
              Cancel
            </button>
            <button className="btn acc" disabled={savingProject} type="submit">
              {savingProject ? 'Saving...' : 'Save project'}
            </button>
          </div>
        </form>
      </aside>
    </div>
  );
}
