import { useSearchParams } from 'react-router-dom';
import {
  useCallback,
  useEffect,
  useMemo,
  useState,
  type FormEvent,
} from 'react';

import { AuditTrailDrawer } from '../components/audit/AuditTrailDrawer';
import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient, buildCredentialHeaders } from '../lib/apiClient';
import { attachEvidenceFile, attachEvidenceUrl } from '../lib/evidenceApi';
import {
  ActionAuditRead,
  ActionEvidenceDelete,
  ActionEvidenceReview,
  ActionEvidenceUpload,
  useCan,
} from '../lib/rbac';

const EVIDENCE_TYPES = [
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

const REVIEW_STATUSES = ['pending', 'approved', 'rejected', 'expired'] as const;

// All eight related-entity types (used by the filter). `report` is intentionally
// excluded from the attach form because the backend rejects it as unsupported.
const ALL_RELATED_TYPES = [
  'profile_item',
  'governance_item',
  'project',
  'map_assessment',
  'risk',
  'risk_measurement',
  'management_action',
  'report',
] as const;

type EvidenceType = (typeof EVIDENCE_TYPES)[number];
type ReviewStatus = (typeof REVIEW_STATUSES)[number];
type RelatedEntityType = (typeof ALL_RELATED_TYPES)[number];

const CREATE_RELATED_TYPES = ALL_RELATED_TYPES.filter(
  (type): type is RelatedEntityType => type !== 'report',
);

interface RelatedOption {
  id: string;
  title?: string;
  name?: string;
}

// Related types that expose a list endpoint we can turn into a picker. Other types fall
// back to a raw UUID input (documented MVP simplification).
const RELATED_LIST_SOURCES: Partial<
  Record<
    RelatedEntityType,
    { path: string; label: (item: RelatedOption) => string }
  >
> = {
  risk: {
    path: '/risks?page_size=100',
    label: (item) => item.title ?? item.name ?? item.id,
  },
  project: {
    path: '/projects?page_size=100',
    label: (item) => item.name ?? item.title ?? item.id,
  },
};

const PAGE_SIZE = 20;

const REVIEW_TRANSITIONS: Record<ReviewStatus, ReviewStatus[]> = {
  pending: ['approved', 'rejected'],
  approved: ['expired'],
  rejected: ['pending'],
  expired: [],
};

interface EvidenceResponse {
  id: string;
  organization_id: string;
  related_entity_type: RelatedEntityType;
  related_entity_id: string;
  related_entity_name?: string | null;
  evidence_type: EvidenceType;
  file_name: string | null;
  mime_type: string | null;
  file_size_bytes: number | null;
  url: string | null;
  description: string | null;
  review_status: ReviewStatus;
  uploaded_by: string | null;
  reviewed_by: string | null;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
  valid_until: string | null;
}

interface ListMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

type AttachTab = 'file' | 'url';

const reviewBadgeClass: Record<ReviewStatus, string> = {
  pending: 'med',
  approved: 'low',
  rejected: 'crit',
  expired: 'high',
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

const relatedTypeLabels: Record<RelatedEntityType, string> = {
  profile_item: 'Profile item',
  governance_item: 'Governance item',
  project: 'Project',
  map_assessment: 'Map assessment',
  risk: 'Risk',
  risk_measurement: 'Risk measurement',
  management_action: 'Management action',
  report: 'Report',
};

const reviewActionLabels: Record<ReviewStatus, string> = {
  pending: 'Re-submit',
  approved: 'Approve',
  rejected: 'Reject',
  expired: 'Mark expired',
};

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'EVIDENCES_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load evidences.',
    status: 0,
  });
}

function formatDate(value: string | null) {
  if (!value) {
    return 'Not set';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeZone: 'UTC',
  }).format(date);
}

function compactId(value: string | null) {
  if (!value) {
    return '-';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function apiBaseUrl() {
  const base =
    (import.meta.env.VITE_API_BASE_URL as string | undefined) ||
    'http://localhost:8080/api/v1';
  return base.replace(/\/+$/, '');
}

interface AttachFormState {
  related_entity_type: RelatedEntityType;
  related_entity_id: string;
  evidence_type: EvidenceType;
  name: string;
  description: string;
  url: string;
  validUntil: string;
}

const emptyAttachForm: AttachFormState = {
  related_entity_type: 'risk',
  related_entity_id: '',
  evidence_type: 'document',
  name: '',
  description: '',
  url: '',
  validUntil: '',
};

export function EvidenceCenter() {
  const canUpload = useCan(ActionEvidenceUpload);
  const canDelete = useCan(ActionEvidenceDelete);
  const canReadAudit = useCan(ActionAuditRead);
  const canReview = useCan(ActionEvidenceReview);
  const toast = useToast();

  const [items, setItems] = useState<EvidenceResponse[]>([]);
  const [meta, setMeta] = useState<ListMeta | null>(null);
  const [page, setPage] = useState(1);
  const [evidenceTypeFilter, setEvidenceTypeFilter] = useState<
    EvidenceType | ''
  >('');
  const [reviewStatusFilter, setReviewStatusFilter] = useState<
    ReviewStatus | ''
  >('');
  const [relatedTypeFilter, setRelatedTypeFilter] = useState<
    RelatedEntityType | ''
  >('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);

  const [attachOpen, setAttachOpen] = useState(false);
  const [attachTab, setAttachTab] = useState<AttachTab>('file');
  const [attachForm, setAttachForm] =
    useState<AttachFormState>(emptyAttachForm);
  const [attachFile, setAttachFile] = useState<File | null>(null);
  const [relatedOptions, setRelatedOptions] = useState<RelatedOption[]>([]);
  const [saving, setSaving] = useState(false);

  const [reviewItem, setReviewItem] = useState<EvidenceResponse | null>(null);
  const [reviewSaving, setReviewSaving] = useState(false);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [auditItem, setAuditItem] = useState<EvidenceResponse | null>(null);

  const [searchParams] = useSearchParams();
  const dashboardAlert = searchParams.get('alert') === 'expiring_evidence';
  const listPath = useMemo(() => {
    const params = new URLSearchParams();
    if (dashboardAlert) params.set('alert', 'expiring_evidence');
    if (evidenceTypeFilter) {
      params.set('evidence_type', evidenceTypeFilter);
    }
    if (reviewStatusFilter) {
      params.set('review_status', reviewStatusFilter);
    }
    if (relatedTypeFilter) {
      params.set('related_entity_type', relatedTypeFilter);
    }
    params.set('page', String(page));
    params.set('page_size', String(PAGE_SIZE));

    return `/evidences?${params.toString()}`;
  }, [
    dashboardAlert,
    evidenceTypeFilter,
    reviewStatusFilter,
    relatedTypeFilter,
    page,
  ]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response =
        await apiClient.withMeta.get<EvidenceResponse[]>(listPath);
      setItems(response?.data ?? []);
      setMeta((response?.meta as ListMeta | undefined) ?? null);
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

  // Load picker options when the related type has a known list source. The reset
  // happens inside the async callback (not synchronously in the effect body) so the
  // options always reload whenever this effect runs (open or type change).
  useEffect(() => {
    if (!attachOpen) {
      return;
    }
    const source = RELATED_LIST_SOURCES[attachForm.related_entity_type];
    if (!source) {
      return;
    }

    let cancelled = false;
    void (async () => {
      setRelatedOptions([]);
      try {
        const response = await apiClient.withMeta.get<RelatedOption[]>(
          source.path,
        );
        if (!cancelled) {
          setRelatedOptions(response?.data ?? []);
        }
      } catch {
        if (!cancelled) {
          setRelatedOptions([]);
        }
      }
    })();

    return () => {
      cancelled = true;
    };
  }, [attachOpen, attachForm.related_entity_type]);

  function openAttach() {
    setAttachForm(emptyAttachForm);
    setAttachFile(null);
    setRelatedOptions([]);
    setAttachTab('file');
    setAttachOpen(true);
  }

  function closeAttach() {
    if (saving) {
      return;
    }
    setAttachOpen(false);
    setAttachFile(null);
    setAttachForm(emptyAttachForm);
  }

  async function submitAttach(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!attachForm.related_entity_id.trim()) {
      toast.error('Select a related entity first.');
      return;
    }

    setSaving(true);
    try {
      if (attachTab === 'file') {
        if (!attachFile) {
          toast.error('Choose a file to upload.');
          setSaving(false);
          return;
        }
        await attachEvidenceFile<EvidenceResponse>({
          description: attachForm.description,
          evidenceType: attachForm.evidence_type,
          file: attachFile,
          name: attachForm.name,
          relatedEntityId: attachForm.related_entity_id.trim(),
          relatedEntityType: attachForm.related_entity_type,
          validUntil: attachForm.validUntil,
        });
      } else {
        await attachEvidenceUrl<EvidenceResponse>({
          description: attachForm.description,
          evidenceType: attachForm.evidence_type,
          name: attachForm.name,
          relatedEntityId: attachForm.related_entity_id.trim(),
          relatedEntityType: attachForm.related_entity_type,
          url: attachForm.url,
          validUntil: attachForm.validUntil,
        });
      }

      toast.info('Evidence attached');
      setAttachOpen(false);
      setAttachFile(null);
      setAttachForm(emptyAttachForm);
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function applyReview(target: ReviewStatus) {
    if (!reviewItem) {
      return;
    }

    setReviewSaving(true);
    try {
      await apiClient.put<EvidenceResponse>(`/evidences/${reviewItem.id}`, {
        review_status: target,
      });
      toast.info(`Evidence ${target}`);
      setReviewItem(null);
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setReviewSaving(false);
    }
  }

  async function deleteEvidence(item: EvidenceResponse) {
    if (!canDelete || deletingId) {
      return;
    }
    const name = item.file_name ?? item.url ?? item.id;
    if (
      !window.confirm(
        `Delete evidence "${name}"? The evidence record is removed immediately; any stored file is queued for cleanup. This cannot be undone.`,
      )
    ) {
      return;
    }

    setDeletingId(item.id);
    try {
      await apiClient.delete(`/evidences/${item.id}`);
      toast.info('Evidence deleted');
      await loadItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setDeletingId(null);
    }
  }

  async function downloadEvidence(item: EvidenceResponse) {
    // URL-only evidence carries a `url` (and may also have a display name in
    // file_name); only file-backed evidence is downloaded from the API.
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

  function setFilter<T>(setter: (value: T) => void, value: T) {
    setPage(1);
    setter(value);
  }

  const totalPages = meta?.total_pages ?? 1;
  const relatedSource = RELATED_LIST_SOURCES[attachForm.related_entity_type];

  return (
    <section className="evidence-page">
      <header className="evidence-page-header">
        <div>
          <h1 className="h1">Evidence Center</h1>
          {dashboardAlert && (
            <p>
              Approved evidence expiring in 30 days ·{' '}
              <a href="/evidence">Clear alert filter</a>
            </p>
          )}
          <p className="muted evidence-page-subtitle">
            Attachments and review status across the active organization.
          </p>
        </div>
        <div className="evidence-page-actions">
          <span className="mono dim">
            {meta?.total ?? items.length} EVIDENCES
          </span>
          {canUpload ? (
            <button className="btn acc" type="button" onClick={openAttach}>
              Attach evidence
            </button>
          ) : null}
        </div>
      </header>

      <div className="card evidence-filter-card">
        <label className="evidence-filter-label">
          <span className="label">Type</span>
          <select
            className="inp"
            value={evidenceTypeFilter}
            onChange={(event) =>
              setFilter(
                setEvidenceTypeFilter,
                event.target.value as EvidenceType | '',
              )
            }
          >
            <option value="">All types</option>
            {EVIDENCE_TYPES.map((type) => (
              <option value={type} key={type}>
                {evidenceTypeLabels[type]}
              </option>
            ))}
          </select>
        </label>
        <label className="evidence-filter-label">
          <span className="label">Review status</span>
          <select
            className="inp"
            value={reviewStatusFilter}
            onChange={(event) =>
              setFilter(
                setReviewStatusFilter,
                event.target.value as ReviewStatus | '',
              )
            }
          >
            <option value="">All statuses</option>
            {REVIEW_STATUSES.map((status) => (
              <option value={status} key={status}>
                {status}
              </option>
            ))}
          </select>
        </label>
        <label className="evidence-filter-label">
          <span className="label">Related to</span>
          <select
            className="inp"
            value={relatedTypeFilter}
            onChange={(event) =>
              setFilter(
                setRelatedTypeFilter,
                event.target.value as RelatedEntityType | '',
              )
            }
          >
            <option value="">All entities</option>
            {ALL_RELATED_TYPES.map((type) => (
              <option value={type} key={type}>
                {relatedTypeLabels[type]}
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
        <section className="card evidence-empty">
          <p className="label">Empty evidence</p>
          <h2 className="h2">No evidence matches these filters.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <section className="card evidence-table-card">
          <table className="tbl">
            <thead>
              <tr>
                <th>Evidence</th>
                <th>Type</th>
                <th>Related to</th>
                <th>Review</th>
                <th>Uploaded</th>
                <th>Valid until</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td>
                    <div className="evidence-title-cell">
                      <strong>
                        {item.file_name ?? item.url ?? compactId(item.id)}
                      </strong>
                      {item.description ? (
                        <span className="muted">{item.description}</span>
                      ) : null}
                    </div>
                  </td>
                  <td>{evidenceTypeLabels[item.evidence_type]}</td>
                  <td>
                    {item.related_entity_name?.trim() ? (
                      <span>
                        {relatedTypeLabels[item.related_entity_type]} -{' '}
                        {item.related_entity_name}
                      </span>
                    ) : (
                      <>
                        <span>
                          {relatedTypeLabels[item.related_entity_type]}
                        </span>{' '}
                        <span className="mono dim">
                          {compactId(item.related_entity_id)}
                        </span>
                      </>
                    )}
                  </td>
                  <td>
                    <span
                      className={`bdg ${reviewBadgeClass[item.review_status]}`}
                    >
                      {item.review_status}
                    </span>
                  </td>
                  <td>{formatDate(item.created_at)}</td>
                  <td>{item.valid_until ?? '-'}</td>
                  <td>
                    <div className="evidence-row-actions">
                      <button
                        className="btn sm"
                        type="button"
                        onClick={() => void downloadEvidence(item)}
                      >
                        {item.url ? 'Open URL' : 'Download'}
                      </button>
                      {canReview ? (
                        <button
                          className="btn sm gh"
                          type="button"
                          onClick={() => setReviewItem(item)}
                        >
                          Review
                        </button>
                      ) : null}
                      {canDelete ? (
                        <button
                          className="btn sm gh"
                          disabled={deletingId !== null}
                          type="button"
                          onClick={() => void deleteEvidence(item)}
                        >
                          {deletingId === item.id
                            ? 'Deleting...'
                            : 'Delete evidence'}
                        </button>
                      ) : null}
                      {canReadAudit ? (
                        <button
                          className="btn sm gh"
                          type="button"
                          onClick={() => setAuditItem(item)}
                        >
                          History
                        </button>
                      ) : null}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ) : null}

      {!loading && !error && meta && totalPages > 1 ? (
        <div className="evidence-pagination">
          <button
            className="btn sm"
            type="button"
            disabled={page <= 1}
            onClick={() => setPage((current) => Math.max(1, current - 1))}
          >
            Previous
          </button>
          <span className="mono dim">
            Page {meta.page} of {totalPages}
          </span>
          <button
            className="btn sm"
            type="button"
            disabled={page >= totalPages}
            onClick={() => setPage((current) => current + 1)}
          >
            Next
          </button>
        </div>
      ) : null}

      {attachOpen ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeAttach}
        >
          <aside
            aria-label="Attach evidence"
            className="drawer"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitAttach(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">New evidence</p>
                  <h2 className="h2">Attach evidence</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeAttach}
                  disabled={saving}
                >
                  Close
                </button>
              </div>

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
                <span>Related entity type</span>
                <select
                  className="inp"
                  value={attachForm.related_entity_type}
                  onChange={(event) =>
                    setAttachForm((current) => ({
                      ...current,
                      related_entity_type: event.target
                        .value as RelatedEntityType,
                      related_entity_id: '',
                    }))
                  }
                >
                  {CREATE_RELATED_TYPES.map((type) => (
                    <option value={type} key={type}>
                      {relatedTypeLabels[type]}
                    </option>
                  ))}
                </select>
              </label>

              <label className="drawer-field">
                <span>Valid until (optional)</span>
                <input
                  className="inp"
                  type="date"
                  value={attachForm.validUntil}
                  onChange={(event) =>
                    setAttachForm((current) => ({
                      ...current,
                      validUntil: event.target.value,
                    }))
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Related entity</span>
                {relatedSource ? (
                  <select
                    aria-label="Related entity"
                    className="inp"
                    value={attachForm.related_entity_id}
                    onChange={(event) =>
                      setAttachForm((current) => ({
                        ...current,
                        related_entity_id: event.target.value,
                      }))
                    }
                  >
                    <option value="">Select…</option>
                    {relatedOptions.map((option) => (
                      <option value={option.id} key={option.id}>
                        {relatedSource.label(option)}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    aria-label="Related entity"
                    className="inp"
                    placeholder="Entity UUID"
                    value={attachForm.related_entity_id}
                    onChange={(event) =>
                      setAttachForm((current) => ({
                        ...current,
                        related_entity_id: event.target.value,
                      }))
                    }
                  />
                )}
              </label>

              <label className="drawer-field">
                <span>Evidence type</span>
                <select
                  className="inp"
                  value={attachForm.evidence_type}
                  onChange={(event) =>
                    setAttachForm((current) => ({
                      ...current,
                      evidence_type: event.target.value as EvidenceType,
                    }))
                  }
                >
                  {EVIDENCE_TYPES.map((type) => (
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
                  required={attachTab === 'url'}
                  value={attachForm.name}
                  onChange={(event) =>
                    setAttachForm((current) => ({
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
                  value={attachForm.description}
                  onChange={(event) =>
                    setAttachForm((current) => ({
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
                      setAttachFile(event.target.files?.[0] ?? null)
                    }
                  />
                </label>
              ) : (
                <label className="drawer-field">
                  <span>URL</span>
                  <input
                    className="inp"
                    key="url-input"
                    placeholder="https://…"
                    required
                    type="url"
                    value={attachForm.url}
                    onChange={(event) =>
                      setAttachForm((current) => ({
                        ...current,
                        url: event.target.value,
                      }))
                    }
                  />
                </label>
              )}

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeAttach}
                  disabled={saving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={saving}>
                  {saving ? 'Saving…' : 'Attach'}
                </button>
              </div>
            </form>
          </aside>
        </div>
      ) : null}

      {reviewItem ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={() => !reviewSaving && setReviewItem(null)}
        >
          <aside
            aria-label="Review evidence"
            className="drawer"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <div className="drawer-form">
              <div className="drawer-head">
                <div>
                  <p className="label">Review</p>
                  <h2 className="h2">
                    {reviewItem.file_name ?? reviewItem.url ?? 'Evidence'}
                  </h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={() => setReviewItem(null)}
                  disabled={reviewSaving}
                >
                  Close
                </button>
              </div>

              <p className="muted">
                Current status:{' '}
                <span
                  className={`bdg ${reviewBadgeClass[reviewItem.review_status]}`}
                >
                  {reviewItem.review_status}
                </span>
              </p>

              <div className="evidence-review-actions">
                {REVIEW_TRANSITIONS[reviewItem.review_status].map((target) => (
                  <button
                    className="btn"
                    type="button"
                    key={target}
                    disabled={!canReview || reviewSaving}
                    onClick={() => void applyReview(target)}
                  >
                    {reviewActionLabels[target]}
                  </button>
                ))}
                {REVIEW_TRANSITIONS[reviewItem.review_status].length === 0 ? (
                  <p className="dim">No further transitions available.</p>
                ) : null}
              </div>
            </div>
          </aside>
        </div>
      ) : null}

      <AuditTrailDrawer
        entityId={auditItem?.id ?? ''}
        entityType="evidence"
        open={Boolean(auditItem)}
        title={`History - ${auditItem?.file_name ?? auditItem?.url ?? 'Evidence'}`}
        onClose={() => setAuditItem(null)}
      />
    </section>
  );
}
