import { useCallback, useEffect, useState, type FormEvent } from 'react';

import { ApiError, apiClient, buildCredentialHeaders } from '../lib/apiClient';
import { attachEvidenceFile, attachEvidenceUrl } from '../lib/evidenceApi';
import { ActionEvidenceRead, ActionEvidenceUpload, useCan } from '../lib/rbac';
import { useToast } from './feedback/ToastContext';

const evidenceTypes = [
  'document',
  'link',
  'screenshot',
  'log',
  'report',
  'policy',
  'test_record',
  'approval_record',
  'meeting_note',
  'other',
] as const;

type EvidenceType = (typeof evidenceTypes)[number];
type ReviewStatus = 'pending' | 'approved' | 'rejected' | 'expired';
export type EvidenceEntityType =
  | 'risk'
  | 'project'
  | 'management_action'
  | 'profile_item'
  | 'governance_item';
type AttachTab = 'file' | 'url';

interface EvidenceResponse {
  id: string;
  related_entity_type: EvidenceEntityType;
  related_entity_id: string;
  evidence_type: EvidenceType;
  file_name: string | null;
  mime_type: string | null;
  file_size_bytes: number | null;
  url: string | null;
  description: string | null;
  review_status: ReviewStatus;
  created_at: string;
  valid_until: string | null;
}

interface EvidenceForm {
  evidence_type: EvidenceType;
  name: string;
  description: string;
  url: string;
  validUntil: string;
}

interface EntityEvidencesProps {
  entityType: EvidenceEntityType;
  entityId: string;
  title?: string;
}

const emptyForm: EvidenceForm = {
  evidence_type: 'document',
  name: '',
  description: '',
  url: '',
  validUntil: '',
};

const evidenceTypeLabels: Record<EvidenceType, string> = {
  document: 'Document',
  link: 'Link',
  screenshot: 'Screenshot',
  log: 'Log',
  report: 'Report',
  policy: 'Policy',
  test_record: 'Test record',
  approval_record: 'Approval record',
  meeting_note: 'Meeting note',
  other: 'Other',
};

const reviewBadgeClass: Record<ReviewStatus, string> = {
  pending: 'med',
  approved: 'low',
  rejected: 'crit',
  expired: 'high',
};

function apiBaseUrl() {
  const base =
    (import.meta.env.VITE_API_BASE_URL as string | undefined) ||
    'http://localhost:8080/api/v1';
  return base.replace(/\/+$/, '');
}

function evidenceName(item: EvidenceResponse) {
  return item.file_name ?? item.url ?? item.id.slice(0, 8);
}

function formatDate(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeZone: 'UTC',
  }).format(date);
}

export function EntityEvidences({
  entityType,
  entityId,
  title = 'Evidences',
}: EntityEvidencesProps) {
  const canRead = useCan(ActionEvidenceRead);
  const canUpload = useCan(ActionEvidenceUpload);
  const toast = useToast();

  const [items, setItems] = useState<EvidenceResponse[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<ApiError | Error | null>(null);
  const [attachTab, setAttachTab] = useState<AttachTab>('file');
  const [form, setForm] = useState<EvidenceForm>(emptyForm);
  const [file, setFile] = useState<File | null>(null);
  const [saving, setSaving] = useState(false);

  const loadEvidences = useCallback(async () => {
    if (!canRead || !entityId) {
      setItems([]);
      return;
    }

    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.get<EvidenceResponse[]>(
        `/evidences/related/${entityType}/${entityId}`,
      );
      setItems(response ?? []);
    } catch (incomingError) {
      setItems([]);
      setError(incomingError as ApiError | Error);
    } finally {
      setLoading(false);
    }
  }, [canRead, entityId, entityType]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadEvidences();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadEvidences]);

  function resetForm(nextTab: AttachTab = 'file') {
    setAttachTab(nextTab);
    setForm({
      ...emptyForm,
      evidence_type: nextTab === 'url' ? 'link' : 'document',
    });
    setFile(null);
  }

  async function submitEvidence(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canUpload || saving) {
      return;
    }

    setSaving(true);
    try {
      if (attachTab === 'file') {
        if (!file) {
          toast.error('Choose a file to upload.');
          return;
        }
        await attachEvidenceFile<EvidenceResponse>({
          description: form.description,
          evidenceType: form.evidence_type,
          file,
          name: form.name,
          relatedEntityId: entityId,
          relatedEntityType: entityType,
          validUntil: form.validUntil,
        });
      } else {
        await attachEvidenceUrl<EvidenceResponse>({
          description: form.description,
          evidenceType: form.evidence_type,
          name: form.name,
          relatedEntityId: entityId,
          relatedEntityType: entityType,
          url: form.url,
          validUntil: form.validUntil,
        });
      }

      toast.info('Evidence attached');
      resetForm(attachTab);
      await loadEvidences();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function downloadEvidence(item: EvidenceResponse) {
    if (item.url) {
      window.open(item.url, '_blank', 'noopener');
      return;
    }

    try {
      const response = await fetch(
        `${apiBaseUrl()}/evidences/${item.id}/download`,
        {
          credentials: 'include',
          headers: buildCredentialHeaders(),
        },
      );
      if (!response.ok) {
        throw new ApiError({
          code: `HTTP_${response.status}`,
          message: 'download failed',
          status: response.status,
        });
      }

      const blob = await response.blob();
      const objectUrl = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = objectUrl;
      anchor.download = item.file_name ?? `evidence-${item.id}`;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(objectUrl);
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    }
  }

  if (!canRead) {
    return null;
  }

  return (
    <section className="card entity-evidences" aria-label={title}>
      <div className="entity-evidences-head">
        <div>
          <p className="label">Evidences</p>
          <h2 className="h2">{title}</h2>
        </div>
        <button
          className="btn sm gh"
          type="button"
          disabled={loading}
          onClick={() => void loadEvidences()}
        >
          Refresh
        </button>
      </div>

      {loading ? (
        <p className="muted entity-evidences-empty">Loading evidences...</p>
      ) : null}
      {!loading && error ? (
        <div className="entity-evidences-error">
          <p className="muted">Could not load evidences.</p>
          <button
            className="btn sm"
            type="button"
            onClick={() => void loadEvidences()}
          >
            Try again
          </button>
        </div>
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <p className="muted entity-evidences-empty">No evidences linked yet.</p>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <ul className="entity-evidences-list">
          {items.map((item) => (
            <li className="entity-evidences-item" key={item.id}>
              <div className="evidence-title-cell">
                <strong>{evidenceName(item)}</strong>
                {item.description ? (
                  <span className="muted">{item.description}</span>
                ) : null}
              </div>
              <div className="entity-evidences-meta">
                <span>{evidenceTypeLabels[item.evidence_type]}</span>
                <span className={`bdg ${reviewBadgeClass[item.review_status]}`}>
                  {item.review_status}
                </span>
                <span className="mono dim">{formatDate(item.created_at)}</span>
                {item.valid_until ? (
                  <span className="mono dim">
                    Valid until {item.valid_until}
                  </span>
                ) : null}
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={() => void downloadEvidence(item)}
                >
                  {item.url ? 'Open URL' : 'Download'}
                </button>
              </div>
            </li>
          ))}
        </ul>
      ) : null}

      {canUpload ? (
        <form
          className="entity-evidences-form"
          onSubmit={(event) => void submitEvidence(event)}
        >
          <div
            className="evidence-tab-row"
            role="tablist"
            aria-label={`${title} attach mode`}
          >
            <button
              className={`btn sm ${attachTab === 'file' ? 'acc' : 'gh'}`}
              type="button"
              role="tab"
              aria-selected={attachTab === 'file'}
              onClick={() => resetForm('file')}
            >
              File
            </button>
            <button
              className={`btn sm ${attachTab === 'url' ? 'acc' : 'gh'}`}
              type="button"
              role="tab"
              aria-selected={attachTab === 'url'}
              onClick={() => resetForm('url')}
            >
              URL
            </button>
          </div>

          <div className="entity-evidences-grid">
            <label className="drawer-field">
              <span>Evidence type</span>
              <select
                aria-label={`${title} evidence type`}
                className="inp"
                value={form.evidence_type}
                onChange={(event) =>
                  setForm((current) => ({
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
              <span>Valid until (optional)</span>
              <input
                className="inp"
                type="date"
                value={form.validUntil}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    validUntil: event.target.value,
                  }))
                }
              />
            </label>

            <label className="drawer-field">
              <span>
                {attachTab === 'url' ? 'Name' : 'Display name (optional)'}
              </span>
              <input
                aria-label={`${title} evidence name`}
                className="inp"
                required={attachTab === 'url'}
                value={form.name}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    name: event.target.value,
                  }))
                }
              />
            </label>
          </div>

          <label className="drawer-field">
            <span>Description</span>
            <textarea
              aria-label={`${title} evidence description`}
              className="inp evidence-textarea"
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

          {attachTab === 'file' ? (
            <label className="drawer-field">
              <span>File</span>
              <input
                aria-label={`${title} evidence file`}
                className="inp"
                key="file-input"
                type="file"
                onChange={(event) => setFile(event.target.files?.[0] ?? null)}
              />
            </label>
          ) : (
            <label className="drawer-field">
              <span>URL</span>
              <input
                aria-label={`${title} evidence URL`}
                className="inp"
                key="url-input"
                placeholder="https://..."
                required
                type="url"
                value={form.url}
                onChange={(event) =>
                  setForm((current) => ({
                    ...current,
                    url: event.target.value,
                  }))
                }
              />
            </label>
          )}

          <div className="drawer-actions entity-evidences-actions">
            <button className="btn acc" type="submit" disabled={saving}>
              {saving ? 'Attaching...' : 'Attach evidence'}
            </button>
          </div>
        </form>
      ) : null}
    </section>
  );
}
