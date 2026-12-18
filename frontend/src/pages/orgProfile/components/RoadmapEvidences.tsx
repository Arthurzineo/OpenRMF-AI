import type { Dispatch, FormEvent, SetStateAction } from 'react';

import {
  evidenceTypeLabels,
  evidenceTypes,
  reviewBadgeClass,
  type EvidenceAttachTab,
  type EvidenceResponse,
  type EvidenceType,
  type RoadmapEvidenceFormState,
} from '../orgProfileModel';

interface RoadmapEvidencesProps {
  attachTab: EvidenceAttachTab;
  canUploadEvidence: boolean;
  evidences: EvidenceResponse[];
  evidenceForm: RoadmapEvidenceFormState;
  evidenceSaving: boolean;
  error: Error | null;
  itemId: string;
  loading: boolean;
  fetchEvidences: (itemId: string) => Promise<void>;
  onSubmit: (event: FormEvent<HTMLFormElement>) => void;
  setAttachTab: (tab: EvidenceAttachTab) => void;
  setEvidenceFile: (file: File | null) => void;
  setEvidenceForm: Dispatch<SetStateAction<RoadmapEvidenceFormState>>;
}

export function RoadmapEvidences({
  attachTab,
  canUploadEvidence,
  evidences,
  evidenceForm,
  evidenceSaving,
  error,
  itemId,
  loading,
  fetchEvidences,
  onSubmit,
  setAttachTab,
  setEvidenceFile,
  setEvidenceForm,
}: RoadmapEvidencesProps) {
  return (
    <section className="org-profile-roadmap-evidence-section">
      <div className="org-profile-roadmap-evidence-head">
        <div>
          <p className="label">Evidences</p>
          <h3 className="h3">Linked to this profile item</h3>
        </div>
        <button
          className="btn sm gh"
          type="button"
          disabled={loading}
          onClick={() => void fetchEvidences(itemId)}
        >
          Refresh
        </button>
      </div>

      {loading ? (
        <p className="muted org-profile-roadmap-evidence-empty">
          Loading evidences...
        </p>
      ) : null}
      {!loading && error ? (
        <div className="org-profile-roadmap-evidence-error">
          <p className="muted">Could not load evidences.</p>
          <button
            className="btn sm"
            type="button"
            onClick={() => void fetchEvidences(itemId)}
          >
            Try again
          </button>
        </div>
      ) : null}
      {!loading && !error && evidences.length === 0 ? (
        <p className="muted org-profile-roadmap-evidence-empty">
          No evidences linked yet.
        </p>
      ) : null}
      {!loading && !error && evidences.length > 0 ? (
        <ul className="org-profile-roadmap-evidence-list">
          {evidences.map((evidence) => (
            <li className="org-profile-roadmap-evidence-item" key={evidence.id}>
              <div className="evidence-title-cell">
                <strong>
                  {evidence.file_name ??
                    evidence.url ??
                    evidence.id.slice(0, 8)}
                </strong>
                {evidence.description ? (
                  <span className="muted">{evidence.description}</span>
                ) : null}
              </div>
              <div className="org-profile-roadmap-evidence-meta">
                <span>{evidenceTypeLabels[evidence.evidence_type]}</span>
                <span
                  className={`bdg ${reviewBadgeClass[evidence.review_status]}`}
                >
                  {evidence.review_status}
                </span>
              </div>
            </li>
          ))}
        </ul>
      ) : null}

      {canUploadEvidence ? (
        <form className="org-profile-roadmap-evidence-form" onSubmit={onSubmit}>
          <div className="evidence-tab-row" role="tablist">
            <button
              className={`btn sm ${attachTab === 'file' ? 'acc' : 'gh'}`}
              type="button"
              role="tab"
              aria-selected={attachTab === 'file'}
              onClick={() => setAttachTab('file')}
            >
              File
            </button>
            <button
              className={`btn sm ${attachTab === 'url' ? 'acc' : 'gh'}`}
              type="button"
              role="tab"
              aria-selected={attachTab === 'url'}
              onClick={() => setAttachTab('url')}
            >
              URL
            </button>
          </div>

          <label className="drawer-field">
            <span>Evidence type</span>
            <select
              className="inp"
              value={evidenceForm.evidence_type ?? 'document'}
              onChange={(event) =>
                setEvidenceForm((current) => ({
                  ...current,
                  evidence_type: event.target.value as EvidenceType,
                }))
              }
            >
              {evidenceTypes.map((type) => (
                <option value={type} key={type}>
                  {evidenceTypeLabels[type]}
                </option>
              ))}
            </select>
          </label>

          <label className="drawer-field">
            <span>
              {attachTab === 'url' ? 'Name' : 'Display name (optional)'}
            </span>
            <input
              className="inp"
              key={attachTab}
              required={attachTab === 'url'}
              value={evidenceForm.name ?? ''}
              onChange={(event) =>
                setEvidenceForm((current) => ({
                  ...current,
                  name: event.target.value,
                }))
              }
            />
          </label>

          <label className="drawer-field">
            <span>Description</span>
            <textarea
              className="inp evidence-textarea"
              rows={3}
              value={evidenceForm.description ?? ''}
              onChange={(event) =>
                setEvidenceForm((current) => ({
                  ...current,
                  description: event.target.value,
                }))
              }
            />
          </label>

          {attachTab === 'file' ? (
            <label className="drawer-field">
              <span>File</span>
              <input
                aria-label="Evidence file"
                className="inp"
                key="file-input"
                type="file"
                onChange={(event) =>
                  setEvidenceFile(event.target.files?.[0] ?? null)
                }
              />
            </label>
          ) : (
            <label className="drawer-field">
              <span>URL</span>
              <input
                className="inp"
                key="url-input"
                placeholder="https://..."
                required
                type="url"
                value={evidenceForm.url ?? ''}
                onChange={(event) =>
                  setEvidenceForm((current) => ({
                    ...current,
                    url: event.target.value,
                  }))
                }
              />
            </label>
          )}

          <div className="drawer-actions org-profile-roadmap-evidence-actions">
            <button className="btn acc" type="submit" disabled={evidenceSaving}>
              {evidenceSaving ? 'Attaching...' : 'Attach evidence'}
            </button>
          </div>
        </form>
      ) : null}
    </section>
  );
}
