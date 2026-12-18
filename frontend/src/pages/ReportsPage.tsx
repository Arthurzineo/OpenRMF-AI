import { ProjectSelect } from '../components/ProjectSelect';
import { createPortal } from 'react-dom';
import MarkdownIt from 'markdown-it';
import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from 'react';

import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useToast } from '../components/feedback/ToastContext';
import { ApiError, apiClient, buildCredentialHeaders } from '../lib/apiClient';
import { ActionReportExport, ActionReportGenerate, useCan } from '../lib/rbac';

const REPORT_TYPES = [
  'organizational_maturity',
  'current_vs_target',
  'gap_analysis',
  'ai_project',
  'risk_register',
  'risk_treatment_plan',
  'pending_evidence',
] as const;

type ReportType = (typeof REPORT_TYPES)[number];

interface ReportSummary {
  id: string;
  type: ReportType;
  name: string;
  generated_at: string;
}

interface GenerateReportResponse {
  id: string;
  type: ReportType;
  title: string;
  created_at: string;
}

interface ListMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

interface GenerateFormState {
  type: ReportType;
  title: string;
  project_id: string;
}

const PAGE_SIZE = 20;

const emptyGenerateForm: GenerateFormState = {
  type: 'risk_register',
  title: '',
  project_id: '',
};

const reportTypeLabels: Record<ReportType, string> = {
  organizational_maturity: 'Organizational maturity',
  current_vs_target: 'Current vs target',
  gap_analysis: 'Gap analysis',
  ai_project: 'AI project',
  risk_register: 'Risk register',
  risk_treatment_plan: 'Risk treatment plan',
  pending_evidence: 'Pending evidence',
};

function isReportType(value: string): value is ReportType {
  return REPORT_TYPES.some((type) => type === value);
}

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'REPORTS_UNAVAILABLE',
    message: error instanceof Error ? error.message : 'Could not load reports.',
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

function reportFetchHeaders() {
  return buildCredentialHeaders();
}

function filenameFromDisposition(value: string | null, fallback: string) {
  const match = value?.match(/filename="?([^";]+)"?/i);
  return match?.[1] ?? fallback;
}

async function fetchReportExport(
  reportId: string,
  format: 'json' | 'markdown',
) {
  const response = await fetch(
    `${apiBaseUrl()}/reports/${reportId}/export/${format}`,
    {
      credentials: 'include',
      headers: reportFetchHeaders(),
    },
  );

  if (!response.ok) {
    throw new ApiError({
      code: `HTTP_${response.status}`,
      message:
        format === 'markdown'
          ? 'Could not load report preview.'
          : 'Could not download report.',
      status: response.status,
    });
  }

  return response;
}

export function ReportsPage() {
  const canGenerate = useCan(ActionReportGenerate);
  const canExport = useCan(ActionReportExport);
  const toast = useToast();
  const markdown = useMemo(
    () => new MarkdownIt({ html: false, linkify: true }).disable('image'),
    [],
  );

  const [items, setItems] = useState<ReportSummary[]>([]);
  const [meta, setMeta] = useState<ListMeta | null>(null);
  const [page, setPage] = useState(1);
  const [typeFilter, setTypeFilter] = useState<ReportType | ''>('');
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);

  const [drawerOpen, setDrawerOpen] = useState(false);
  const [form, setForm] = useState<GenerateFormState>(emptyGenerateForm);
  const [saving, setSaving] = useState(false);

  const [selectedReport, setSelectedReport] = useState<
    ReportSummary | GenerateReportResponse | null
  >(null);
  const [previewMarkdown, setPreviewMarkdown] = useState('');
  const [previewLoading, setPreviewLoading] = useState(false);
  const [previewError, setPreviewError] = useState<ApiError | null>(null);

  const listPath = useMemo(() => {
    const params = new URLSearchParams();
    if (typeFilter) {
      params.set('type', typeFilter);
    }
    params.set('page', String(page));
    params.set('page_size', String(PAGE_SIZE));
    return `/reports?${params.toString()}`;
  }, [page, typeFilter]);

  const loadItems = useCallback(async () => {
    setLoading(true);
    setError(null);

    try {
      const response = await apiClient.withMeta.get<ReportSummary[]>(listPath);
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

  const previewRequest = useRef(0);
  async function openPreview(report: ReportSummary | GenerateReportResponse) {
    const request = ++previewRequest.current;
    setSelectedReport(report);
    setPreviewLoading(true);
    setPreviewError(null);
    setPreviewMarkdown('');

    try {
      const response = await fetchReportExport(report.id, 'markdown');
      const body = await response.text();
      if (request === previewRequest.current) setPreviewMarkdown(body);
    } catch (incomingError) {
      if (request !== previewRequest.current) return;
      setPreviewError(toApiError(incomingError));
      toast.error(incomingError as ApiError | Error);
    } finally {
      if (request === previewRequest.current) setPreviewLoading(false);
    }
  }

  function openDrawer() {
    setForm(emptyGenerateForm);
    setDrawerOpen(true);
  }

  function closeDrawer() {
    if (saving) {
      return;
    }
    setDrawerOpen(false);
    setForm(emptyGenerateForm);
  }

  async function submitGenerate(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();

    if (!isReportType(form.type)) {
      toast.error('Select a valid report type.');
      return;
    }
    if (!form.title.trim()) {
      toast.error('Report title is required.');
      return;
    }
    if (form.type === 'ai_project' && !form.project_id.trim()) {
      toast.error('Project ID is required for AI project reports.');
      return;
    }

    const filters =
      form.type === 'ai_project' ? { project_id: form.project_id.trim() } : {};

    setSaving(true);
    try {
      const created = await apiClient.post<GenerateReportResponse>(
        '/reports/generate',
        {
          type: form.type,
          title: form.title.trim(),
          filters,
        },
      );

      toast.info('Report generated');
      setDrawerOpen(false);
      setForm(emptyGenerateForm);
      await loadItems();
      if (created) {
        await openPreview(created);
      }
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function downloadReport(
    report: ReportSummary | GenerateReportResponse,
    format: 'json' | 'markdown',
  ) {
    try {
      const response = await fetchReportExport(report.id, format);
      const blob = await response.blob();
      const fallback = `report-${report.id}.${format === 'json' ? 'json' : 'md'}`;
      const filename = filenameFromDisposition(
        response.headers.get('Content-Disposition'),
        fallback,
      );
      const objectUrl = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = objectUrl;
      anchor.download = filename;
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      URL.revokeObjectURL(objectUrl);
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    }
  }

  function setFilter(value: ReportType | '') {
    setPage(1);
    setTypeFilter(value);
  }

  const totalPages = meta?.total_pages ?? 1;
  const previewHtml = previewMarkdown ? markdown.render(previewMarkdown) : '';

  return (
    <section className="reports-page">
      <header className="reports-page-header">
        <div>
          <h1 className="h1">Reports</h1>
          <p className="muted reports-page-subtitle">
            Generated reports, markdown preview, and authenticated exports.
          </p>
        </div>
        <div className="reports-page-actions">
          <span className="mono dim">
            {meta?.total ?? items.length} REPORTS
          </span>
          {canGenerate ? (
            <button className="btn acc" type="button" onClick={openDrawer}>
              Generate report
            </button>
          ) : null}
        </div>
      </header>

      <div className="card reports-filter-card">
        <label className="reports-filter-label">
          <span className="label">Type</span>
          <select
            className="inp"
            value={typeFilter}
            onChange={(event) =>
              setFilter(event.target.value as ReportType | '')
            }
          >
            <option value="">All types</option>
            {REPORT_TYPES.map((type) => (
              <option value={type} key={type}>
                {reportTypeLabels[type]}
              </option>
            ))}
          </select>
        </label>
      </div>

      <div className="reports-layout">
        <div className="reports-list-column">
          {loading ? <SkeletonTable rows={6} /> : null}
          {!loading && error ? (
            <ErrorPanel error={error} onRetry={loadItems} />
          ) : null}
          {!loading && !error && items.length === 0 ? (
            <section className="card reports-empty">
              <p className="label">Empty reports</p>
              <h2 className="h2">No reports match these filters.</h2>
            </section>
          ) : null}
          {!loading && !error && items.length > 0 ? (
            <section tabIndex={0} className="card reports-table-card">
              <table className="tbl">
                <thead>
                  <tr>
                    <th>ID</th>
                    <th>Type</th>
                    <th>Name</th>
                    <th>Generated</th>
                  </tr>
                </thead>
                <tbody>
                  {items.map((item) => (
                    <tr
                      className={
                        selectedReport?.id === item.id ? 'selected' : undefined
                      }
                      key={item.id}
                      onClick={() => void openPreview(item)}
                    >
                      <td className="mono">{compactId(item.id)}</td>
                      <td>
                        <span className="bdg gov">
                          {reportTypeLabels[item.type]}
                        </span>
                      </td>
                      <td>
                        <button
                          type="button"
                          className="report-open"
                          aria-pressed={selectedReport?.id === item.id}
                          onClick={(e) => {
                            e.stopPropagation();
                            void openPreview(item);
                          }}
                        >
                          {item.name}
                        </button>
                      </td>
                      <td>{formatDate(item.generated_at)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>
          ) : null}

          {!loading && !error && meta && totalPages > 1 ? (
            <div className="reports-pagination">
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
        </div>

        <aside
          className="card reports-preview-panel"
          aria-label="Report preview"
        >
          <div className="reports-preview-head">
            <div>
              <p className="label">Preview</p>
              <h2 className="h2">
                {selectedReport
                  ? selectedReportTitle(selectedReport)
                  : 'Select a report'}
              </h2>
            </div>
            {selectedReport && canExport ? (
              <div className="reports-preview-actions">
                <button
                  className="btn sm"
                  type="button"
                  disabled={previewLoading || !!previewError || !previewHtml}
                  onClick={() => window.print()}
                >
                  Print / Save PDF
                </button>
                <button
                  className="btn sm"
                  type="button"
                  onClick={() => void downloadReport(selectedReport, 'json')}
                >
                  Download JSON
                </button>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={() =>
                    void downloadReport(selectedReport, 'markdown')
                  }
                >
                  Download Markdown
                </button>
              </div>
            ) : null}
          </div>

          {previewLoading ? <SkeletonTable rows={3} /> : null}
          {!previewLoading && previewError ? (
            <ErrorPanel error={previewError} />
          ) : null}
          {!previewLoading && !previewError && !selectedReport ? (
            <p className="muted reports-preview-placeholder">
              Click a report row to load its markdown export.
            </p>
          ) : null}
          {!previewLoading && !previewError && selectedReport && previewHtml ? (
            <div
              tabIndex={0}
              role="region"
              aria-label="Report content"
              className="reports-markdown"
              dangerouslySetInnerHTML={{ __html: previewHtml }}
            />
          ) : null}
        </aside>
      </div>

      {canExport &&
      selectedReport &&
      previewHtml &&
      !previewLoading &&
      !previewError
        ? createPortal(
            <article className="report-print">
              <header>
                OpenRMF AI · {selectedReportTitle(selectedReport)}
              </header>
              <div dangerouslySetInnerHTML={{ __html: previewHtml }} />
            </article>,
            document.body,
          )
        : null}
      {drawerOpen ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeDrawer}
        >
          <aside
            aria-label="Generate report"
            className="drawer"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitGenerate(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">New report</p>
                  <h2 className="h2">Generate report</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeDrawer}
                  disabled={saving}
                >
                  Close
                </button>
              </div>

              <label className="drawer-field">
                <span>Type</span>
                <select
                  className="inp"
                  value={form.type}
                  onChange={(event) =>
                    setForm((current) => ({
                      ...current,
                      type: event.target.value as ReportType,
                      project_id:
                        event.target.value === 'ai_project'
                          ? current.project_id
                          : '',
                    }))
                  }
                >
                  {REPORT_TYPES.map((type) => (
                    <option value={type} key={type}>
                      {reportTypeLabels[type]}
                    </option>
                  ))}
                </select>
              </label>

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

              {form.type === 'risk_treatment_plan' && (
                <p className="muted">
                  Includes risks with treatment planned, in treatment, accepted,
                  mitigated, monitoring or closed. An action alone does not
                  change the risk status.
                </p>
              )}
              {form.type === 'ai_project' ? (
                <label className="drawer-field">
                  <span>Project</span>
                  <ProjectSelect
                    emptyLabel="Select a project"
                    value={form.project_id}
                    onChange={(id) =>
                      setForm((current) => ({
                        ...current,
                        project_id: id ?? '',
                      }))
                    }
                  />
                </label>
              ) : null}

              <div className="drawer-actions">
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeDrawer}
                  disabled={saving}
                >
                  Cancel
                </button>
                <button className="btn acc" type="submit" disabled={saving}>
                  {saving ? 'Generating...' : 'Generate'}
                </button>
              </div>
            </form>
          </aside>
        </div>
      ) : null}
    </section>
  );
}

function selectedReportTitle(report: ReportSummary | GenerateReportResponse) {
  return 'name' in report ? report.name : report.title;
}
