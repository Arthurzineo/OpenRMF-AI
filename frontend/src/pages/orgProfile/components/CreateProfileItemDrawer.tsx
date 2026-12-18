import type { FormEvent } from 'react';

import {
  formatStatus,
  functions,
  levelValues,
  priorityValues,
  type CreateProfileItemFieldErrors,
  type CreateProfileItemFormState,
  type Priority,
  type ProfileFunction,
} from '../orgProfileModel';

interface CreateProfileItemDrawerProps {
  fieldErrors: CreateProfileItemFieldErrors;
  form: CreateProfileItemFormState;
  saving: boolean;
  onClose: () => void;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  onUpdate: <K extends keyof CreateProfileItemFormState>(
    fieldName: K,
    value: CreateProfileItemFormState[K],
  ) => void;
}

export function CreateProfileItemDrawer({
  fieldErrors,
  form,
  saving,
  onClose,
  onSubmit,
  onUpdate,
}: CreateProfileItemDrawerProps) {
  return (
    <div
      className="drawer-overlay"
      role="presentation"
      onMouseDown={() => {
        if (!saving) {
          onClose();
        }
      }}
    >
      <aside
        aria-label="New subcategory"
        className="drawer"
        onMouseDown={(event) => event.stopPropagation()}
      >
        <form className="drawer-form" onSubmit={onSubmit}>
          <div className="drawer-head">
            <div>
              <p className="label">Profile</p>
              <h2 className="h2">New subcategory</h2>
            </div>
            <button
              className="btn sm gh"
              type="button"
              disabled={saving}
              onClick={onClose}
            >
              Close
            </button>
          </div>

          <label className="drawer-field">
            <span>Function</span>
            <select
              className="inp"
              value={form.function}
              disabled={saving}
              onChange={(event) =>
                onUpdate('function', event.target.value as ProfileFunction)
              }
            >
              {functions.map(({ key, label }) => (
                <option key={key} value={key}>
                  {label}
                </option>
              ))}
            </select>
            {fieldErrors.function ? (
              <span className="form-field-error">{fieldErrors.function}</span>
            ) : null}
          </label>

          <label className="drawer-field">
            <span>Title</span>
            <input
              className="inp"
              disabled={saving}
              value={form.title}
              onChange={(event) => onUpdate('title', event.target.value)}
            />
            {fieldErrors.title ? (
              <span className="form-field-error">{fieldErrors.title}</span>
            ) : null}
          </label>

          <label className="drawer-field">
            <span>Code</span>
            <input
              className="inp"
              disabled={saving}
              value={form.code}
              onChange={(event) => onUpdate('code', event.target.value)}
            />
            {fieldErrors.code ? (
              <span className="form-field-error">{fieldErrors.code}</span>
            ) : null}
          </label>

          <label className="drawer-field">
            <span>Description</span>
            <textarea
              className="inp"
              disabled={saving}
              rows={3}
              value={form.description}
              onChange={(event) => onUpdate('description', event.target.value)}
            />
            {fieldErrors.description ? (
              <span className="form-field-error">
                {fieldErrors.description}
              </span>
            ) : null}
          </label>

          <div className="drawer-grid">
            <label className="drawer-field">
              <span>Current level</span>
              <select
                className="inp"
                disabled={saving}
                value={form.current_level}
                onChange={(event) =>
                  onUpdate('current_level', Number(event.target.value))
                }
              >
                {levelValues.map((value) => (
                  <option key={value} value={value}>
                    {value}
                  </option>
                ))}
              </select>
              {fieldErrors.current_level ? (
                <span className="form-field-error">
                  {fieldErrors.current_level}
                </span>
              ) : null}
            </label>

            <label className="drawer-field">
              <span>Target level</span>
              <select
                className="inp"
                disabled={saving}
                value={form.target_level}
                onChange={(event) =>
                  onUpdate('target_level', Number(event.target.value))
                }
              >
                {levelValues.map((value) => (
                  <option key={value} value={value}>
                    {value}
                  </option>
                ))}
              </select>
              {fieldErrors.target_level ? (
                <span className="form-field-error">
                  {fieldErrors.target_level}
                </span>
              ) : null}
            </label>
          </div>

          <label className="drawer-field">
            <span>Priority</span>
            <select
              className="inp"
              disabled={saving}
              value={form.priority}
              onChange={(event) =>
                onUpdate('priority', event.target.value as Priority | '')
              }
            >
              <option value="">No priority</option>
              {priorityValues.map((priority) => (
                <option key={priority} value={priority}>
                  {formatStatus(priority)}
                </option>
              ))}
            </select>
            {fieldErrors.priority ? (
              <span className="form-field-error">{fieldErrors.priority}</span>
            ) : null}
          </label>

          <div className="drawer-actions">
            <button
              className="btn gh"
              type="button"
              disabled={saving}
              onClick={onClose}
            >
              Cancel
            </button>
            <button className="btn acc" type="submit" disabled={saving}>
              {saving ? 'Creating...' : 'Create subcategory'}
            </button>
          </div>
        </form>
      </aside>
    </div>
  );
}
