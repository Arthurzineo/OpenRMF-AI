import type { Dispatch, FormEvent, SetStateAction } from 'react';

import {
  compactId,
  formatDate,
  MAP_STATUSES,
  mapStatusLabels,
  mapTextFields,
  type MapAssessment,
  type MapFormState,
  type MapStatus,
} from './projectDetailTypes';

interface ProjectMapTabProps {
  canEditMap: boolean;
  canGenerateRisk: boolean;
  completedMapFields: number;
  map: MapAssessment | null;
  mapForm: MapFormState;
  mapProgress: number;
  onDeleteMap: () => void;
  savingMap: boolean;
  setGenerateOpen: (open: boolean) => void;
  setMapForm: Dispatch<SetStateAction<MapFormState>>;
  startMapAssessment: () => void;
  submitMap: (event: FormEvent<HTMLFormElement>) => void;
}

export function ProjectMapTab({
  canEditMap,
  canGenerateRisk,
  completedMapFields,
  map,
  mapForm,
  mapProgress,
  onDeleteMap,
  savingMap,
  setGenerateOpen,
  setMapForm,
  startMapAssessment,
  submitMap,
}: ProjectMapTabProps) {
  if (!map) {
    return (
      <section className="card project-detail-empty">
        <p className="label">Map Assessment</p>
        <h2 className="h2">No active Map Assessment for this project.</h2>
        <p className="muted">
          Create one before filling project context and generating risks.
        </p>
        {canEditMap ? (
          <button
            className="btn acc"
            disabled={savingMap}
            onClick={startMapAssessment}
            type="button"
          >
            {savingMap ? 'Starting...' : 'Start Map Assessment'}
          </button>
        ) : (
          <span className="mono dim">Read-only access</span>
        )}
      </section>
    );
  }

  return (
    <section className="project-map-layout">
      <form className="card project-map-form" onSubmit={submitMap}>
        <div className="project-map-form-head">
          <div>
            <p className="label">Map Assessment</p>
            <h2 className="h2">Project context and data flow</h2>
          </div>
          <div className="project-map-actions">
            {canGenerateRisk ? (
              <button
                className="btn"
                disabled={!map}
                onClick={() => setGenerateOpen(true)}
                type="button"
              >
                Generate risk from this Map
              </button>
            ) : null}
            {canEditMap ? (
              <>
                <button className="btn acc" disabled={savingMap} type="submit">
                  {savingMap ? 'Saving...' : 'Save Map'}
                </button>
                <button
                  className="btn gh"
                  disabled={savingMap}
                  onClick={onDeleteMap}
                  type="button"
                >
                  Delete Map Assessment
                </button>
              </>
            ) : null}
          </div>
        </div>

        <div className="project-map-status-row">
          <label className="drawer-field">
            <span>Status</span>
            <select
              aria-label="Status"
              className="inp"
              disabled={!canEditMap || savingMap}
              value={mapForm.status}
              onChange={(event) =>
                setMapForm((current) => ({
                  ...current,
                  status: event.target.value as MapStatus,
                }))
              }
            >
              {MAP_STATUSES.map((status) => (
                <option key={status} value={status}>
                  {mapStatusLabels[status]}
                </option>
              ))}
            </select>
          </label>

          <label className="project-map-check">
            <input
              checked={mapForm.personal_data}
              disabled={!canEditMap || savingMap}
              onChange={(event) =>
                setMapForm((current) => ({
                  ...current,
                  personal_data: event.target.checked,
                }))
              }
              type="checkbox"
            />
            <span>Personal data</span>
          </label>

          <label className="project-map-check">
            <input
              checked={mapForm.sensitive_data}
              disabled={!canEditMap || savingMap}
              onChange={(event) =>
                setMapForm((current) => ({
                  ...current,
                  sensitive_data: event.target.checked,
                }))
              }
              type="checkbox"
            />
            <span>Sensitive data</span>
          </label>
        </div>

        <div className="project-map-fields">
          {mapTextFields.map((field) => (
            <label className="drawer-field" key={field.name}>
              <span>{field.label}</span>
              <textarea
                className="inp project-map-textarea"
                disabled={!canEditMap || savingMap}
                rows={field.rows ?? 4}
                value={mapForm[field.name] ?? ''}
                onChange={(event) =>
                  setMapForm((current) => ({
                    ...current,
                    [field.name]: event.target.value,
                  }))
                }
              />
            </label>
          ))}
        </div>
      </form>

      <aside className="card project-map-side">
        <div>
          <p className="label">Map progress</p>
          <div className="prg">
            <div className="f" style={{ width: `${mapProgress}%` }} />
          </div>
          <p className="mono dim">
            {completedMapFields}/{mapTextFields.length + 2} fields complete
          </p>
        </div>
        <div className="project-detail-kv">
          <div className="project-detail-kv-row">
            <span className="muted">Map ID</span>
            <strong className="mono">{compactId(map.id)}</strong>
          </div>
          <div className="project-detail-kv-row">
            <span className="muted">Created</span>
            <strong>{formatDate(map.created_at)}</strong>
          </div>
          <div className="project-detail-kv-row">
            <span className="muted">Updated</span>
            <strong>{formatDate(map.updated_at)}</strong>
          </div>
        </div>
        {!canEditMap ? (
          <p className="mono dim">
            Auditor/read-only roles can inspect this Map only.
          </p>
        ) : null}
      </aside>
    </section>
  );
}
