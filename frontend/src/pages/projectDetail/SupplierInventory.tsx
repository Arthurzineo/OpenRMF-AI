import { useCallback, useEffect, useState, type FormEvent } from 'react';

import { useToast } from '../../components/feedback/ToastContext';
import { ApiError, apiClient } from '../../lib/apiClient';

type Supplier = {
  id: string;
  name: string;
  component: string;
  purpose: string;
  data_access: string;
  criticality: string;
  contingency_plan: string;
  exit_plan: string;
  status: 'active' | 'ended';
};

type SupplierForm = Omit<Supplier, 'id' | 'status'>;

const emptyForm: SupplierForm = {
  name: '',
  component: '',
  purpose: '',
  data_access: 'none',
  criticality: 'low',
  contingency_plan: '',
  exit_plan: '',
};

export function SupplierInventory({
  projectId,
  canEdit,
  onChanged,
}: {
  projectId: string;
  canEdit: boolean;
  onChanged: () => Promise<void>;
}) {
  const toast = useToast();
  const [items, setItems] = useState<Supplier[]>([]);
  const [page, setPage] = useState(1);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<string | null>(null);
  const [form, setForm] = useState<SupplierForm>(emptyForm);
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.withMeta.get<Supplier[]>(
        `/projects/${projectId}/suppliers?page=${page}&page_size=20`,
      );
      setItems(response?.data ?? []);
      setTotal((response?.meta as { total?: number } | undefined)?.total ?? 0);
    } catch (incomingError) {
      setError(
        incomingError instanceof Error
          ? incomingError.message
          : 'Unable to load suppliers',
      );
    } finally {
      setLoading(false);
    }
  }, [page, projectId]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void load();
    }, 0);
    return () => window.clearTimeout(timeoutId);
  }, [load]);

  function beginEdit(item: Supplier) {
    setEditing(item.id);
    setForm({
      name: item.name,
      component: item.component,
      purpose: item.purpose,
      data_access: item.data_access,
      criticality: item.criticality,
      contingency_plan: item.contingency_plan,
      exit_plan: item.exit_plan,
    });
  }

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canEdit || saving) return;
    setSaving(true);
    try {
      if (editing === 'new') {
        await apiClient.post(`/projects/${projectId}/suppliers`, form);
      } else if (editing) {
        await apiClient.put(
          `/projects/${projectId}/suppliers/${editing}`,
          form,
        );
      }
      setEditing(null);
      setForm(emptyForm);
      await load();
      await onChanged();
      toast.info('Supplier saved');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function end(item: Supplier) {
    if (!canEdit || saving) return;
    const exitPlan = window.prompt(`Exit plan for ${item.name} (required):`);
    if (!exitPlan?.trim()) return;
    if (
      !window.confirm(
        `End supplier relationship with ${item.name}? This inventory record will be retained.`,
      )
    )
      return;
    setSaving(true);
    try {
      await apiClient.put(`/projects/${projectId}/suppliers/${item.id}`, {
        status: 'ended',
        exit_plan: exitPlan.trim(),
      });
      await load();
      await onChanged();
      toast.info('Supplier relationship ended');
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  return (
    <section className="card project-map-form" aria-label="Supplier inventory">
      <div className="project-map-form-head">
        <div>
          <p className="label">GOVERN 6 / MAP 4</p>
          <h2 className="h2">Supplier inventory</h2>
          <p className="muted">
            Track external components, data access, contingency and exit plans.
            Ended relationships remain in the audit trail.
          </p>
        </div>
        {canEdit && editing === null ? (
          <button
            className="btn acc"
            type="button"
            onClick={() => {
              setEditing('new');
              setForm(emptyForm);
            }}
          >
            Add supplier
          </button>
        ) : null}
      </div>
      {error ? (
        <div role="alert">
          {error}{' '}
          <button className="btn sm" type="button" onClick={() => void load()}>
            Retry
          </button>
        </div>
      ) : null}
      {loading ? (
        <p className="muted">Loading suppliers...</p>
      ) : items.length === 0 ? (
        <p className="muted">No suppliers recorded.</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Supplier / component</th>
                <th>Purpose</th>
                <th>Data access</th>
                <th>Criticality</th>
                <th>Contingency / exit</th>
                <th>Status</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td>
                    <strong>{item.name}</strong>
                    <br />
                    {item.component}
                  </td>
                  <td>{item.purpose}</td>
                  <td>{item.data_access}</td>
                  <td>{item.criticality}</td>
                  <td>
                    {item.contingency_plan || '—'}
                    {item.status === 'ended' ? (
                      <>
                        <br />
                        <strong>Exit:</strong> {item.exit_plan}
                      </>
                    ) : null}
                  </td>
                  <td>{item.status}</td>
                  <td>
                    {canEdit && item.status === 'active' ? (
                      <>
                        <button
                          className="btn sm"
                          type="button"
                          disabled={saving}
                          onClick={() => beginEdit(item)}
                        >
                          Edit supplier
                        </button>{' '}
                        <button
                          className="btn sm gh"
                          type="button"
                          disabled={saving}
                          onClick={() => void end(item)}
                        >
                          End supplier
                        </button>
                      </>
                    ) : (
                      '—'
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {total > 20 ? (
        <div className="project-map-actions">
          <button
            className="btn sm"
            type="button"
            disabled={page === 1}
            onClick={() => setPage(page - 1)}
          >
            Previous
          </button>
          <span>
            Page {page} of {Math.ceil(total / 20)}
          </span>
          <button
            className="btn sm"
            type="button"
            disabled={page * 20 >= total}
            onClick={() => setPage(page + 1)}
          >
            Next
          </button>
        </div>
      ) : null}
      {canEdit && editing ? (
        <form
          onSubmit={(event) => void save(event)}
          aria-label={editing === 'new' ? 'Add supplier' : 'Edit supplier'}
        >
          <h3 className="h3">
            {editing === 'new' ? 'Add supplier' : 'Edit supplier'}
          </h3>
          {(
            [
              ['name', 'Name'],
              ['component', 'Component'],
              ['purpose', 'Purpose'],
              ['contingency_plan', 'Contingency plan'],
              ['exit_plan', 'Exit plan'],
            ] as const
          ).map(([key, label]) => (
            <label className="drawer-field" key={key}>
              <span>{label}</span>
              <input
                className="inp"
                maxLength={
                  key === 'name' || key === 'component'
                    ? 200
                    : key === 'purpose'
                      ? 2000
                      : 4000
                }
                required={
                  key === 'name' ||
                  key === 'component' ||
                  key === 'purpose' ||
                  (key === 'contingency_plan' &&
                    (form.criticality === 'high' ||
                      form.criticality === 'critical'))
                }
                value={form[key]}
                onChange={(event) =>
                  setForm({ ...form, [key]: event.target.value })
                }
              />
            </label>
          ))}
          <label className="drawer-field">
            <span>Data access</span>
            <select
              className="inp"
              value={form.data_access}
              onChange={(event) =>
                setForm({ ...form, data_access: event.target.value })
              }
            >
              <option value="none">None</option>
              <option value="metadata">Metadata</option>
              <option value="personal">Personal data</option>
              <option value="sensitive">Sensitive data</option>
            </select>
          </label>
          <label className="drawer-field">
            <span>Criticality</span>
            <select
              className="inp"
              value={form.criticality}
              onChange={(event) =>
                setForm({ ...form, criticality: event.target.value })
              }
            >
              <option value="low">Low</option>
              <option value="medium">Medium</option>
              <option value="high">High</option>
              <option value="critical">Critical</option>
            </select>
          </label>
          <div className="project-map-actions">
            <button className="btn acc" type="submit" disabled={saving}>
              {saving ? 'Saving...' : 'Save supplier'}
            </button>
            <button
              className="btn gh"
              type="button"
              disabled={saving}
              onClick={() => setEditing(null)}
            >
              Cancel
            </button>
          </div>
        </form>
      ) : null}
    </section>
  );
}
