import { useEffect, useMemo, useState } from 'react';

import { ErrorPanel } from '../feedback/ErrorPanel';
import { Skeleton } from '../feedback/Skeleton';
import { ApiError, apiClient } from '../../lib/apiClient';

export interface AuditTrailDrawerProps {
  entityType: string;
  entityId: string;
  open: boolean;
  onClose: () => void;
  title?: string;
}

interface AuditLog {
  id: string;
  action: string;
  entityType?: string;
  entity_type?: string;
  entityId?: string | null;
  entity_id?: string | null;
  userId?: string | null;
  user_id?: string | null;
  userName?: string | null;
  user_name?: string | null;
  oldValue?: unknown;
  old_value?: unknown;
  newValue?: unknown;
  new_value?: unknown;
  metadata?: unknown;
  createdAt?: string;
  created_at?: string;
}

interface DiffRow {
  key: string;
  oldValue: string;
  newValue: string;
}

type AuditError = ApiError | Error | null;

function getOldValue(log: AuditLog) {
  return log.oldValue ?? log.old_value ?? null;
}

function getNewValue(log: AuditLog) {
  return log.newValue ?? log.new_value ?? null;
}

function getUserId(log: AuditLog) {
  return log.userId ?? log.user_id ?? null;
}

function getUserName(log: AuditLog) {
  return log.userName ?? log.user_name ?? null;
}

function getCreatedAt(log: AuditLog) {
  return log.createdAt ?? log.created_at ?? '';
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

function valuesEqual(left: unknown, right: unknown) {
  return JSON.stringify(left) === JSON.stringify(right);
}

function formatValue(value: unknown): string {
  if (value === null || value === undefined) {
    return 'null';
  }
  if (typeof value === 'string') {
    return value.trim() || '""';
  }
  if (typeof value === 'number' || typeof value === 'boolean') {
    return String(value);
  }
  return JSON.stringify(value);
}

function diffValues(oldValue: unknown, newValue: unknown): DiffRow[] {
  if (!isRecord(oldValue) || !isRecord(newValue)) {
    if (valuesEqual(oldValue, newValue)) {
      return [];
    }
    return [
      {
        key: 'value',
        oldValue: formatValue(oldValue),
        newValue: formatValue(newValue),
      },
    ];
  }

  return Array.from(
    new Set([...Object.keys(oldValue), ...Object.keys(newValue)]),
  )
    .filter((key) => !valuesEqual(oldValue[key], newValue[key]))
    .sort((left, right) => left.localeCompare(right))
    .map((key) => ({
      key,
      oldValue: formatValue(oldValue[key]),
      newValue: formatValue(newValue[key]),
    }));
}

function formatTimestamp(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value || 'No timestamp';
  }

  return new Intl.DateTimeFormat('en', {
    dateStyle: 'medium',
    timeStyle: 'short',
  }).format(date);
}

function compactId(value: string | null | undefined) {
  if (!value) {
    return 'System';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

function formatAction(value: string) {
  return value.replaceAll('_', ' ');
}

function isForbidden(error: AuditError) {
  return error instanceof ApiError && error.status === 403;
}

function buildAuditPath(entityType: string, entityId: string) {
  const params = new URLSearchParams({
    entity_type: entityType,
    entity_id: entityId,
    page: '1',
    page_size: '100',
  });

  return `/audit/logs?${params.toString()}`;
}

export function AuditTrailDrawer({
  entityType,
  entityId,
  open,
  onClose,
  title,
}: AuditTrailDrawerProps) {
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<AuditError>(null);
  const [actionFilter, setActionFilter] = useState('');
  const [userFilter, setUserFilter] = useState('');

  useEffect(() => {
    if (!open) {
      return;
    }

    let cancelled = false;
    const timeoutId = window.setTimeout(() => {
      void (async () => {
        setLoading(true);
        setError(null);
        try {
          const response = await apiClient.withMeta.get<AuditLog[]>(
            buildAuditPath(entityType, entityId),
          );
          if (!cancelled) {
            setLogs(response?.data ?? []);
          }
        } catch (incomingError) {
          if (!cancelled) {
            setLogs([]);
            setError(incomingError as AuditError);
          }
        } finally {
          if (!cancelled) {
            setLoading(false);
          }
        }
      })();
    }, 0);

    return () => {
      cancelled = true;
      window.clearTimeout(timeoutId);
    };
  }, [entityId, entityType, open]);

  const filteredLogs = useMemo(() => {
    return logs.filter((log) => {
      const matchesAction = !actionFilter || log.action === actionFilter;
      const matchesUser = !userFilter || getUserId(log) === userFilter;
      return matchesAction && matchesUser;
    });
  }, [actionFilter, logs, userFilter]);

  const actionOptions = useMemo(
    () => Array.from(new Set(logs.map((log) => log.action))).sort(),
    [logs],
  );

  const userOptions = useMemo(() => {
    const seen = new Set<string>();
    return logs
      .map((log) => ({ id: getUserId(log), name: getUserName(log) }))
      .filter((user): user is { id: string; name: string | null } => {
        if (!user.id || seen.has(user.id)) {
          return false;
        }
        seen.add(user.id);
        return true;
      });
  }, [logs]);

  if (!open) {
    return null;
  }

  const heading = title ?? `History of ${entityType}`;

  return (
    <div className="drawer-overlay" role="presentation" onMouseDown={onClose}>
      <aside
        aria-label={heading}
        aria-modal="true"
        className="drawer audit-drawer"
        onMouseDown={(event) => event.stopPropagation()}
        role="dialog"
      >
        <div className="drawer-form audit-drawer-body">
          <div className="drawer-head">
            <div>
              <p className="label">Audit trail</p>
              <h2 className="h2">{heading}</h2>
              <p className="mono dim audit-entity-ref">
                {entityType} / {compactId(entityId)}
              </p>
            </div>
            <button className="btn sm gh" type="button" onClick={onClose}>
              Close
            </button>
          </div>

          {loading ? (
            <div className="audit-loading" aria-label="Loading audit trail">
              <Skeleton variant="text" />
              <Skeleton />
              <Skeleton />
            </div>
          ) : null}

          {!loading && error && isForbidden(error) ? (
            <section className="card audit-forbidden" role="alert">
              <p className="label">Acesso restrito</p>
              <h3 className="h3">
                History is available only for roles with audit permission.
              </h3>
              <p className="muted">
                O servidor recusou a leitura de logs para esta entidade.
              </p>
            </section>
          ) : null}

          {!loading && error && !isForbidden(error) ? (
            <ErrorPanel error={error} />
          ) : null}

          {!loading && !error ? (
            <>
              <div className="audit-filters" aria-label="Audit filters">
                <label className="drawer-field">
                  <span>Action</span>
                  <select
                    className="inp"
                    value={actionFilter}
                    onChange={(event) => setActionFilter(event.target.value)}
                  >
                    <option value="">All actions</option>
                    {actionOptions.map((action) => (
                      <option key={action} value={action}>
                        {formatAction(action)}
                      </option>
                    ))}
                  </select>
                </label>

                <label className="drawer-field">
                  <span>User</span>
                  <select
                    className="inp"
                    value={userFilter}
                    onChange={(event) => setUserFilter(event.target.value)}
                  >
                    <option value="">All users</option>
                    {userOptions.map((user) => (
                      <option key={user.id} value={user.id}>
                        {user.name ?? compactId(user.id)}
                      </option>
                    ))}
                  </select>
                </label>
              </div>

              {filteredLogs.length === 0 ? (
                <section className="card audit-empty">
                  <p className="label">No history</p>
                  <h3 className="h3">No history para os filtros atuais.</h3>
                </section>
              ) : (
                <ol className="audit-list">
                  {filteredLogs.map((log) => (
                    <AuditEntry key={log.id} log={log} />
                  ))}
                </ol>
              )}
            </>
          ) : null}
        </div>
      </aside>
    </div>
  );
}

function AuditEntry({ log }: { log: AuditLog }) {
  const oldValue = getOldValue(log);
  const newValue = getNewValue(log);
  const userId = getUserId(log);
  const userName = getUserName(log);

  return (
    <li className="audit-entry">
      <div className="audit-entry-head">
        <span className="bdg gov">{formatAction(log.action)}</span>
        <span className="mono dim">{formatTimestamp(getCreatedAt(log))}</span>
      </div>
      <p className="audit-author">
        {userName ?? compactId(userId)}
        {userName && userId ? (
          <span className="mono dim"> {compactId(userId)}</span>
        ) : null}
      </p>
      <AuditDiff oldValue={oldValue} newValue={newValue} />
    </li>
  );
}

function AuditDiff({
  oldValue,
  newValue,
}: {
  oldValue: unknown;
  newValue: unknown;
}) {
  if (oldValue === null || oldValue === undefined) {
    return <div className="audit-change audit-lifecycle">created</div>;
  }

  if (newValue === null || newValue === undefined) {
    return <div className="audit-change audit-lifecycle">deleted</div>;
  }

  const rows = diffValues(oldValue, newValue);

  if (rows.length === 0) {
    return <div className="audit-change audit-lifecycle">no field changes</div>;
  }

  return (
    <div className="audit-diff">
      {rows.map((row) => (
        <div className="audit-diff-row" key={row.key}>
          <span className="audit-diff-key">{row.key}</span>
          <span className="audit-diff-values">
            <span>{row.oldValue}</span>
            <span aria-hidden="true">-&gt;</span>
            <span>{row.newValue}</span>
          </span>
        </div>
      ))}
    </div>
  );
}
