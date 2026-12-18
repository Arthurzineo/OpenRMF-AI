import { useCallback, useEffect, useState } from 'react';

import { ErrorPanel } from '../components/feedback/ErrorPanel';
import { SkeletonTable } from '../components/feedback/Skeleton';
import { useAuth } from '../context/AuthContext';
import { ApiError, apiClient, type ApiMeta } from '../lib/apiClient';
import { ActionAuditRead, useCan } from '../lib/rbac';

const PAGE_SIZE = 20;

interface AuditLog {
  id: string;
  organizationId: string;
  userId?: string | null;
  action: string;
  entityType: string;
  entityId?: string | null;
  oldValue?: unknown;
  newValue?: unknown;
  metadata?: unknown;
  createdAt: string;
}

interface ActivityMeta {
  page: number;
  page_size: number;
  total: number;
  total_pages: number;
}

function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'ACTIVITY_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load activity.',
    status: 0,
  });
}

function normalizeMeta(
  meta: ApiMeta | undefined,
  fallbackPage: number,
): ActivityMeta {
  const value =
    meta && typeof meta === 'object' ? (meta as Partial<ActivityMeta>) : {};

  return {
    page: typeof value.page === 'number' ? value.page : fallbackPage,
    page_size:
      typeof value.page_size === 'number' ? value.page_size : PAGE_SIZE,
    total: typeof value.total === 'number' ? value.total : 0,
    total_pages: typeof value.total_pages === 'number' ? value.total_pages : 0,
  };
}

function compactId(value: string | null | undefined) {
  return value ? value.slice(0, 8) : null;
}

function formatDate(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date);
}

export function OrgActivityPage() {
  const { loading: authLoading } = useAuth();
  const canReadAudit = useCan(ActionAuditRead);
  const [items, setItems] = useState<AuditLog[]>([]);
  const [meta, setMeta] = useState<ActivityMeta>({
    page: 1,
    page_size: PAGE_SIZE,
    total: 0,
    total_pages: 0,
  });
  const [entity, setEntity] = useState('');
  const [action, setAction] = useState('');
  const [page, setPage] = useState(1);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);

  const loadItems = useCallback(
    async (isCancelled: () => boolean = () => false) => {
      if (!canReadAudit) {
        setItems([]);
        setLoading(false);
        return;
      }

      setLoading(true);
      setError(null);
      const params = new URLSearchParams({
        page: String(page),
        page_size: String(PAGE_SIZE),
      });

      try {
        if (entity) params.set('entity_type', entity);
        if (action) params.set('action', action);
        const response = await apiClient.withMeta.get<AuditLog[]>(
          `/audit/logs?${params.toString()}`,
        );
        if (isCancelled()) {
          return;
        }
        setItems(response?.data ?? []);
        setMeta(normalizeMeta(response?.meta, page));
      } catch (incomingError) {
        if (!isCancelled()) {
          setError(toApiError(incomingError));
        }
      } finally {
        if (!isCancelled()) {
          setLoading(false);
        }
      }
    },
    [canReadAudit, page, entity, action],
  );

  useEffect(() => {
    if (authLoading) {
      return;
    }

    let cancelled = false;
    const timeoutId = window.setTimeout(() => {
      void loadItems(() => cancelled);
    }, 0);

    return () => {
      cancelled = true;
      window.clearTimeout(timeoutId);
    };
  }, [authLoading, loadItems]);

  if (authLoading) {
    return <SkeletonTable rows={6} />;
  }

  if (!canReadAudit) {
    return (
      <section
        aria-label="Activity access denied"
        className="card org-activity-denied"
        role="region"
      >
        <p className="label">Organization</p>
        <h1 className="h1">Activity</h1>
        <p className="muted">You do not have permission to view activity.</p>
      </section>
    );
  }

  const canGoPrevious = meta.page > 1;
  const canGoNext = meta.total_pages > 0 && meta.page < meta.total_pages;

  return (
    <section className="org-activity-page">
      <header className="org-activity-header">
        <div>
          <p className="label">Organization</p>
          <h1 className="h1">Activity</h1>
          <p className="muted org-activity-subtitle">
            Audit log for organization changes and actions.
          </p>
        </div>
        <span className="mono dim">{meta.total} EVENTS</span>
      </header>
      <div className="audit-filters">
        <label>
          Entity type{' '}
          <select
            value={entity}
            onChange={(e) => {
              setEntity(e.target.value);
              setPage(1);
            }}
          >
            <option value="">All entities</option>
            {[
              'report',
              'project',
              'risk',
              'evidence',
              'management_action',
              'measurement',
              'profile_item',
              'governance_item',
            ].map((value) => (
              <option key={value} value={value}>
                {value}
              </option>
            ))}
          </select>
        </label>
        <label>
          Event action{' '}
          <select
            value={action}
            onChange={(e) => {
              setAction(e.target.value);
              setPage(1);
            }}
          >
            <option value="">All actions</option>
            {[
              'created',
              'updated',
              'deleted',
              'status_changed',
              'export_requested',
              'uploaded',
              'review_status_changed',
              'closed',
              'impact_probability_changed',
              'current_level_changed',
              'target_level_changed',
            ].map((value) => (
              <option key={value} value={value}>
                {value}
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
        <section className="card org-activity-empty">
          <p className="label">Activity</p>
          <h2 className="h2">No activity yet.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <section
          tabIndex={0}
          className="card org-activity-card"
          aria-label="Organization activity"
        >
          <ul className="org-activity-list">
            {items.map((item) => (
              <li key={item.id}>
                <span className="org-activity-dot" aria-hidden="true" />
                <div>
                  <p>
                    <strong>{compactId(item.userId) ?? 'System'}</strong>{' '}
                    {item.action} {item.entityType}
                  </p>
                  <span className="mono dim">
                    {formatDate(item.createdAt)}
                    {compactId(item.entityId)
                      ? ` - ${compactId(item.entityId)}`
                      : ''}
                  </span>
                  <details>
                    <summary>Event details</summary>
                    <div>Event: {item.id}</div>
                    <div>Actor: {item.userId ?? 'System'}</div>
                    <div>Entity: {item.entityId ?? '—'}</div>
                    {item.action === 'export_requested' &&
                    item.metadata &&
                    typeof item.metadata === 'object' &&
                    'format' in item.metadata &&
                    (item.metadata.format === 'json' ||
                      item.metadata.format === 'markdown') ? (
                      <div>Format: {item.metadata.format}</div>
                    ) : null}
                  </details>
                </div>
              </li>
            ))}
          </ul>
        </section>
      ) : null}

      {!loading && !error ? (
        <footer
          className="org-activity-pagination"
          aria-label="Activity pagination"
        >
          <span className="mono dim">
            Page {meta.total_pages === 0 ? 0 : meta.page} of {meta.total_pages}
          </span>
          <div className="org-activity-pagination-actions">
            <button
              className="btn sm"
              disabled={!canGoPrevious}
              type="button"
              onClick={() => setPage(Math.max(1, meta.page - 1))}
            >
              Prev
            </button>
            <button
              className="btn sm"
              disabled={!canGoNext}
              type="button"
              onClick={() => setPage(meta.page + 1)}
            >
              Next
            </button>
          </div>
        </footer>
      ) : null}
    </section>
  );
}
