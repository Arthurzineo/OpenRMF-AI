import type { Dispatch, FormEvent, SetStateAction } from 'react';

import {
  RISK_CATEGORIES,
  riskCategoryLabels,
  type RiskCategory,
} from '../../lib/riskCategories';
import type { GenerateRiskForm } from './projectDetailTypes';

export function GenerateRiskDrawer({
  form,
  generatingRisk,
  onClose,
  onSubmit,
  setForm,
}: {
  form: GenerateRiskForm;
  generatingRisk: boolean;
  onClose: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  setForm: Dispatch<SetStateAction<GenerateRiskForm>>;
}) {
  return (
    <div className="drawer-overlay" onMouseDown={onClose} role="presentation">
      <aside
        aria-label="Generate risk from this Map"
        aria-modal="true"
        className="drawer"
        onMouseDown={(event) => event.stopPropagation()}
        role="dialog"
      >
        <form className="drawer-form" onSubmit={onSubmit}>
          <div className="drawer-head">
            <div>
              <p className="label">Map Assessment</p>
              <h2 className="h2">Generate risk</h2>
            </div>
            <button
              className="btn sm gh"
              disabled={generatingRisk}
              onClick={onClose}
              type="button"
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
            <span>Description</span>
            <textarea
              className="inp project-map-textarea"
              required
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

          <label className="drawer-field">
            <span>Category</span>
            <select
              className="inp"
              required
              value={form.category}
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  category: event.target.value as RiskCategory,
                }))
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
            <span>Cause</span>
            <textarea
              className="inp project-map-textarea"
              required
              rows={3}
              value={form.cause}
              onChange={(event) =>
                setForm((current) => ({
                  ...current,
                  cause: event.target.value,
                }))
              }
            />
          </label>

          <label className="drawer-field">
            <span>Consequence</span>
            <textarea
              className="inp project-map-textarea"
              required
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

          <div className="drawer-actions">
            <button
              className="btn gh"
              disabled={generatingRisk}
              onClick={onClose}
              type="button"
            >
              Cancel
            </button>
            <button className="btn acc" disabled={generatingRisk} type="submit">
              {generatingRisk ? 'Generating...' : 'Create risk'}
            </button>
          </div>
        </form>
      </aside>
    </div>
  );
}
