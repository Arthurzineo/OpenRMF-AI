import type { Dispatch, FormEvent, SetStateAction } from 'react';

import { ProjectSelect } from './ProjectSelect';
import { UserSelect } from './UserSelect';
import { RISK_CATEGORIES, riskCategoryLabels } from '../lib/riskCategories';
import {
  RISK_STATUSES,
  RISK_TREATMENT_DECISIONS,
  riskStatusLabels,
  treatmentDecisionLabels,
  type RiskFormCategory,
  type RiskFormState,
  type RiskStatus,
  type TreatmentDecision,
} from '../lib/riskForm';

interface RiskFormProps {
  form: RiskFormState;
  saving: boolean;
  onClose: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  setForm: Dispatch<SetStateAction<RiskFormState>>;
  fixedProjectName?: string;
}

export function RiskForm({
  form,
  saving,
  onClose,
  onSubmit,
  setForm,
  fixedProjectName,
}: RiskFormProps) {
  return (
    <form className="drawer-form" onSubmit={onSubmit}>
      <div className="drawer-head">
        <div>
          <p className="label">New risk</p>
          <h2 className="h2">Manual risk entry</h2>
        </div>
        <button
          className="btn sm gh"
          type="button"
          onClick={onClose}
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
            setForm((current) => ({ ...current, title: event.target.value }))
          }
        />
      </label>

      <div className="drawer-grid">
        <label className="drawer-field">
          <span>Category</span>
          <select
            className="inp"
            value={form.category}
            onChange={(event) =>
              setForm((current) => ({
                ...current,
                category: event.target.value as RiskFormCategory,
              }))
            }
          >
            {RISK_CATEGORIES.map((category) => (
              <option value={category} key={category}>
                {riskCategoryLabels[category]}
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
                status: event.target.value as RiskStatus,
              }))
            }
          >
            {RISK_STATUSES.map((status) => (
              <option value={status} key={status}>
                {riskStatusLabels[status]}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="drawer-grid">
        <label className="drawer-field">
          <span>Impact</span>
          <input
            className="inp"
            max={5}
            min={1}
            type="number"
            value={form.impact}
            onChange={(event) =>
              setForm((current) => ({ ...current, impact: event.target.value }))
            }
          />
        </label>

        <label className="drawer-field">
          <span>Probability</span>
          <input
            className="inp"
            max={5}
            min={1}
            type="number"
            value={form.probability}
            onChange={(event) =>
              setForm((current) => ({
                ...current,
                probability: event.target.value,
              }))
            }
          />
        </label>
      </div>

      <div className="drawer-grid">
        <label className="drawer-field">
          <span>Project</span>
          {fixedProjectName ? (
            <input className="inp" disabled value={fixedProjectName} />
          ) : (
            <ProjectSelect
              value={form.project_id || null}
              onChange={(projectId) =>
                setForm((current) => ({
                  ...current,
                  project_id: projectId ?? '',
                }))
              }
            />
          )}
        </label>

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
      </div>

      <label className="drawer-field">
        <span>Treatment decision</span>
        <select
          className="inp"
          value={form.treatment_decision}
          onChange={(event) =>
            setForm((current) => ({
              ...current,
              treatment_decision: event.target.value as TreatmentDecision | '',
            }))
          }
        >
          <option value="">Not set</option>
          {RISK_TREATMENT_DECISIONS.map((decision) => (
            <option value={decision} key={decision}>
              {treatmentDecisionLabels[decision]}
            </option>
          ))}
        </select>
      </label>

      <label className="drawer-field">
        <span>Description</span>
        <textarea
          className="inp risk-register-textarea"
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

      <div className="drawer-grid">
        <label className="drawer-field">
          <span>Cause</span>
          <textarea
            className="inp risk-register-textarea"
            rows={3}
            value={form.cause}
            onChange={(event) =>
              setForm((current) => ({ ...current, cause: event.target.value }))
            }
          />
        </label>

        <label className="drawer-field">
          <span>Consequence</span>
          <textarea
            className="inp risk-register-textarea"
            rows={3}
            value={form.consequence}
            onChange={(event) =>
              setForm((current) => ({
                ...current,
                consequence: event.target.value,
              }))
            }
          />
        </label>
      </div>

      <div className="drawer-actions">
        <button
          className="btn gh"
          type="button"
          onClick={onClose}
          disabled={saving}
        >
          Cancel
        </button>
        <button className="btn acc" type="submit" disabled={saving}>
          {saving ? 'Saving...' : 'Create'}
        </button>
      </div>
    </form>
  );
}
