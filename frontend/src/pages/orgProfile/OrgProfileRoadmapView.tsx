import {
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type FormEvent,
} from 'react';
import { useSearchParams } from 'react-router-dom';

import { ErrorPanel } from '../../components/feedback/ErrorPanel';
import { SkeletonTable } from '../../components/feedback/Skeleton';
import type { ManagementActionResponse } from '../../components/ManagementActionForm';
import { UserSelect } from '../../components/UserSelect';
import { useToast } from '../../components/feedback/ToastContext';
import { apiClient, type ApiError } from '../../lib/apiClient';
import { attachEvidenceFile, attachEvidenceUrl } from '../../lib/evidenceApi';
import { formatOwnerName } from '../../lib/owners';
import {
  ActionEvidenceDelete,
  ActionEvidenceUpload,
  ActionManagementEdit,
  ActionProfileEdit,
  useCan,
} from '../../lib/rbac';
import { useOrgMembers } from '../../lib/useOrgMembers';
import { ProfileTabs } from './ProfileTabs';
import { RoadmapEvidences } from './components/RoadmapEvidences';
import { RoadmapManagementActions } from './components/RoadmapManagementActions';
import {
  emptyRoadmapEvidenceForm,
  formatCode,
  formatDueDate,
  formatFunction,
  formatStatus,
  itemToRoadmapForm,
  priorityClass,
  priorityValues,
  roadmapFormToPayload,
  sortRoadmapItems,
  statusValues,
  type EvidenceAttachTab,
  type EvidenceResponse,
  type ProfileItem,
  type Priority,
  type ProfileStatus,
  type RoadmapEvidenceFormState,
  type RoadmapFormState,
} from './orgProfileModel';

export function OrgProfileRoadmapView() {
  const canEdit = useCan(ActionProfileEdit);
  const canManageActions = useCan(ActionManagementEdit);
  const canUploadEvidence = useCan(ActionEvidenceUpload);
  const canDeleteEvidence = useCan(ActionEvidenceDelete);
  const toast = useToast();
  const { members } = useOrgMembers();
  const [searchParams, setSearchParams] = useSearchParams();
  const focusItemId = searchParams.get('item');
  const consumedFocusRef = useRef(false);
  const [items, setItems] = useState<ProfileItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | Error | null>(null);
  const [editingItem, setEditingItem] = useState<ProfileItem | null>(null);
  const [form, setForm] = useState<RoadmapFormState | null>(null);
  const [saving, setSaving] = useState(false);
  const [clearPlanSaving, setClearPlanSaving] = useState(false);
  const [clearPlanDeleteEvidences, setClearPlanDeleteEvidences] =
    useState(false);
  const [evidences, setEvidences] = useState<EvidenceResponse[]>([]);
  const [evidencesLoading, setEvidencesLoading] = useState(false);
  const [evidencesError, setEvidencesError] = useState<ApiError | Error | null>(
    null,
  );
  const [evidenceAttachTab, setEvidenceAttachTab] =
    useState<EvidenceAttachTab>('file');
  const [evidenceForm, setEvidenceForm] = useState<RoadmapEvidenceFormState>(
    () => emptyRoadmapEvidenceForm(),
  );
  const [evidenceFile, setEvidenceFile] = useState<File | null>(null);
  const [evidenceSaving, setEvidenceSaving] = useState(false);
  const [managementActions, setManagementActions] = useState<
    ManagementActionResponse[]
  >([]);
  const [managementActionsLoading, setManagementActionsLoading] =
    useState(false);
  const [managementActionsError, setManagementActionsError] = useState<
    ApiError | Error | null
  >(null);
  const [actionFormOpen, setActionFormOpen] = useState(false);
  const [editingAction, setEditingAction] =
    useState<ManagementActionResponse | null>(null);

  const fetchItems = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.withMeta.get<ProfileItem[]>(
        '/profile/items?page_size=100',
      );
      setItems([...(response?.data ?? [])].sort(sortRoadmapItems));
    } catch (incomingError) {
      setError(incomingError as ApiError | Error);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void fetchItems();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [fetchItems]);

  const fetchEvidences = useCallback(async (itemId: string) => {
    setEvidencesLoading(true);
    setEvidencesError(null);
    try {
      const response = await apiClient.get<EvidenceResponse[]>(
        `/evidences/related/profile_item/${itemId}`,
      );
      setEvidences(response ?? []);
    } catch (incomingError) {
      setEvidences([]);
      setEvidencesError(incomingError as ApiError | Error);
    } finally {
      setEvidencesLoading(false);
    }
  }, []);

  const fetchManagementActions = useCallback(async (itemId: string) => {
    setManagementActionsLoading(true);
    setManagementActionsError(null);
    try {
      const response = await apiClient.withMeta.get<ManagementActionResponse[]>(
        `/profile/items/${itemId}/actions?page=1&page_size=100`,
      );
      setManagementActions(response?.data ?? []);
    } catch (incomingError) {
      setManagementActions([]);
      setManagementActionsError(incomingError as ApiError | Error);
    } finally {
      setManagementActionsLoading(false);
    }
  }, []);

  useEffect(() => {
    if (!editingItem) {
      return;
    }

    const itemId = editingItem.id;
    const timeoutId = window.setTimeout(() => {
      void fetchEvidences(itemId);
      void fetchManagementActions(itemId);
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [editingItem, fetchEvidences, fetchManagementActions]);

  const openRoadmapItem = useCallback((item: ProfileItem) => {
    setEditingItem(item);
    setForm(itemToRoadmapForm(item));
    setClearPlanDeleteEvidences(false);
    setEvidences([]);
    setEvidencesError(null);
    setEvidenceAttachTab('file');
    setEvidenceForm(emptyRoadmapEvidenceForm());
    setEvidenceFile(null);
    setManagementActions([]);
    setManagementActionsError(null);
    setActionFormOpen(false);
    setEditingAction(null);
  }, []);

  useEffect(() => {
    if (consumedFocusRef.current || !focusItemId || loading) {
      return;
    }

    consumedFocusRef.current = true;
    const matchingItem = items.find((item) => item.id === focusItemId);
    const timeoutId = window.setTimeout(() => {
      if (matchingItem) {
        openRoadmapItem(matchingItem);
      }
    }, 0);
    setSearchParams({}, { replace: true });

    return () => window.clearTimeout(timeoutId);
  }, [focusItemId, items, loading, openRoadmapItem, setSearchParams]);

  function closeRoadmapItem() {
    if (saving || evidenceSaving || clearPlanSaving) {
      return;
    }

    setEditingItem(null);
    setForm(null);
    setClearPlanDeleteEvidences(false);
    setEvidences([]);
    setEvidencesError(null);
    setEvidenceForm(emptyRoadmapEvidenceForm());
    setEvidenceFile(null);
    setManagementActions([]);
    setManagementActionsError(null);
    setActionFormOpen(false);
    setEditingAction(null);
  }

  async function submitRoadmapItem(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canEdit || !editingItem || !form) {
      return;
    }

    setSaving(true);
    try {
      await apiClient.put<ProfileItem>(
        `/profile/items/${editingItem.id}`,
        roadmapFormToPayload(form),
      );
      toast.info('Roadmap item updated');
      setEditingItem(null);
      setForm(null);
      await fetchItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setSaving(false);
    }
  }

  async function clearRoadmapPlan() {
    if (!canEdit || !editingItem) {
      return;
    }

    const confirmed = window.confirm(
      'Clear this item plan? This resets priority, due date, owner, status, and notes.',
    );
    if (!confirmed) {
      return;
    }

    setClearPlanSaving(true);
    try {
      const deleteEvidences = clearPlanDeleteEvidences && canDeleteEvidence;
      const clearedItem = await apiClient.post<ProfileItem>(
        `/profile/items/${editingItem.id}/clear-plan`,
        {
          delete_evidences: deleteEvidences,
        },
      );
      toast.info('Plan cleared');
      if (clearedItem) {
        setEditingItem(clearedItem);
        setForm(itemToRoadmapForm(clearedItem));
      } else {
        setEditingItem(null);
        setForm(null);
      }
      setClearPlanDeleteEvidences(false);
      if (deleteEvidences) {
        setEvidences([]);
      }
      await fetchItems();
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setClearPlanSaving(false);
    }
  }

  async function submitRoadmapEvidence(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canUploadEvidence || !editingItem) {
      return;
    }

    setEvidenceSaving(true);
    try {
      if (evidenceAttachTab === 'file') {
        if (!evidenceFile) {
          toast.error('Choose a file to upload.');
          setEvidenceSaving(false);
          return;
        }
        await attachEvidenceFile<EvidenceResponse>({
          description: evidenceForm.description,
          evidenceType: evidenceForm.evidence_type,
          file: evidenceFile,
          name: evidenceForm.name,
          relatedEntityId: editingItem.id,
          relatedEntityType: 'profile_item',
        });
      } else {
        await attachEvidenceUrl<EvidenceResponse>({
          description: evidenceForm.description,
          evidenceType: evidenceForm.evidence_type,
          name: evidenceForm.name,
          relatedEntityId: editingItem.id,
          relatedEntityType: 'profile_item',
          url: evidenceForm.url,
        });
      }

      toast.info('Evidence attached');
      setEvidenceAttachTab('file');
      setEvidenceForm(emptyRoadmapEvidenceForm());
      setEvidenceFile(null);
      await fetchEvidences(editingItem.id);
    } catch (incomingError) {
      toast.error(incomingError as ApiError | Error);
    } finally {
      setEvidenceSaving(false);
    }
  }

  const grouped = useMemo(() => {
    return items.reduce<Record<string, ProfileItem[]>>((acc, item) => {
      const key = item.priority ?? 'unprioritized';
      acc[key] = [...(acc[key] ?? []), item];
      return acc;
    }, {});
  }, [items]);
  const ownerNamesById = useMemo(
    () => new Map(members.map((member) => [member.user_id, member.name])),
    [members],
  );
  const drawerBusy = saving || evidenceSaving || clearPlanSaving;

  const lanes = ['critical', 'high', 'medium', 'low', 'unprioritized'];

  return (
    <section className="org-profile-page">
      <ProfileTabs
        subtitle="Prioritized profile items sorted by priority and due date."
        title="Roadmap"
      />
      {loading ? <SkeletonTable rows={6} /> : null}
      {!loading && error ? (
        <ErrorPanel error={error} onRetry={fetchItems} />
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <section className="card org-profile-empty">
          <p className="label">Empty roadmap</p>
          <h2 className="h2">No prioritized profile items are available.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <div className="org-profile-roadmap">
          {lanes.map((lane) => {
            const laneItems = grouped[lane] ?? [];

            if (laneItems.length === 0) {
              return null;
            }

            return (
              <section className="card org-profile-roadmap-lane" key={lane}>
                <div className="org-profile-roadmap-lane-head">
                  <span
                    className={`bdg ${priorityClass(lane === 'unprioritized' ? null : (lane as Priority))}`}
                  >
                    {lane}
                  </span>
                  <span className="mono dim">{laneItems.length} items</span>
                </div>
                {laneItems.map((item) => (
                  <button
                    className="org-profile-roadmap-item"
                    key={item.id}
                    onClick={() => openRoadmapItem(item)}
                    type="button"
                  >
                    <div>
                      <div className="org-profile-roadmap-title">
                        <span className="sr-only">
                          {canEdit ? 'Edit roadmap item' : 'View roadmap item'}
                        </span>{' '}
                        <span>{item.title}</span>
                      </div>
                      <div className="muted org-profile-roadmap-meta">
                        {formatFunction(item.function)} ·{' '}
                        {formatStatus(item.status)} ·{' '}
                        {formatOwnerName(item.owner_user_id, ownerNamesById)}
                      </div>
                    </div>
                    <span className="mono dim">
                      {formatDueDate(item.due_date)}
                    </span>
                  </button>
                ))}
              </section>
            );
          })}
        </div>
      ) : null}
      {editingItem && form ? (
        <div
          className="drawer-overlay"
          role="presentation"
          onMouseDown={closeRoadmapItem}
        >
          <aside
            aria-label={canEdit ? 'Edit roadmap item' : 'View roadmap item'}
            className="drawer"
            onMouseDown={(event) => event.stopPropagation()}
          >
            <form
              className="drawer-form"
              onSubmit={(event) => void submitRoadmapItem(event)}
            >
              <div className="drawer-head">
                <div>
                  <p className="label">
                    {canEdit ? 'Edit roadmap' : 'Roadmap item'}
                  </p>
                  <h2 className="h2">{editingItem.title}</h2>
                </div>
                <button
                  className="btn sm gh"
                  type="button"
                  onClick={closeRoadmapItem}
                  disabled={drawerBusy}
                >
                  Close
                </button>
              </div>

              <div className="org-profile-roadmap-drawer-meta">
                <span className="bdg">
                  {formatFunction(editingItem.function)}
                </span>
                <span className="mono dim">{formatCode(editingItem)}</span>
              </div>

              <label className="drawer-field">
                <span>Priority</span>
                <select
                  className="inp"
                  disabled={!canEdit || drawerBusy}
                  value={form.priority}
                  onChange={(event) =>
                    setForm((current) =>
                      current
                        ? {
                            ...current,
                            priority: event.target.value as Priority | '',
                          }
                        : current,
                    )
                  }
                >
                  <option value="">No priority</option>
                  {priorityValues.map((priority) => (
                    <option value={priority} key={priority}>
                      {formatStatus(priority)}
                    </option>
                  ))}
                </select>
              </label>

              <label className="drawer-field">
                <span>Due date</span>
                <input
                  className="inp"
                  disabled={!canEdit || drawerBusy}
                  type="date"
                  value={form.due_date}
                  onChange={(event) =>
                    setForm((current) =>
                      current
                        ? { ...current, due_date: event.target.value }
                        : current,
                    )
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Status</span>
                <select
                  className="inp"
                  disabled={!canEdit || drawerBusy}
                  value={form.status}
                  onChange={(event) =>
                    setForm((current) =>
                      current
                        ? {
                            ...current,
                            status: event.target.value as ProfileStatus | '',
                          }
                        : current,
                    )
                  }
                >
                  <option value="">No status</option>
                  {statusValues.map((status) => (
                    <option value={status} key={status}>
                      {formatStatus(status)}
                    </option>
                  ))}
                </select>
              </label>

              <label className="drawer-field">
                <span>Owner</span>
                <UserSelect
                  disabled={!canEdit || drawerBusy}
                  value={form.owner_user_id || null}
                  onChange={(userId) =>
                    setForm((current) =>
                      current
                        ? { ...current, owner_user_id: userId ?? '' }
                        : current,
                    )
                  }
                />
              </label>

              <label className="drawer-field">
                <span>Planning / treatment notes</span>
                <textarea
                  className="inp org-profile-roadmap-plan-notes"
                  disabled={!canEdit || drawerBusy}
                  rows={4}
                  value={form.plan_notes}
                  onChange={(event) =>
                    setForm((current) =>
                      current
                        ? { ...current, plan_notes: event.target.value }
                        : current,
                    )
                  }
                />
              </label>

              <div className="drawer-actions">
                {canEdit ? (
                  <div className="org-profile-roadmap-clear-plan">
                    {canDeleteEvidence ? (
                      <label className="org-profile-roadmap-clear-evidence">
                        <input
                          type="checkbox"
                          checked={clearPlanDeleteEvidences}
                          disabled={drawerBusy}
                          onChange={(event) =>
                            setClearPlanDeleteEvidences(event.target.checked)
                          }
                        />
                        <span>Also delete linked evidences</span>
                      </label>
                    ) : null}
                    <button
                      className="btn gh danger"
                      type="button"
                      onClick={() => void clearRoadmapPlan()}
                      disabled={drawerBusy}
                    >
                      {clearPlanSaving ? 'Clearing...' : 'Clear plan'}
                    </button>
                  </div>
                ) : null}
                <button
                  className="btn gh"
                  type="button"
                  onClick={closeRoadmapItem}
                  disabled={drawerBusy}
                >
                  {canEdit ? 'Cancel' : 'Close'}
                </button>
                {canEdit ? (
                  <button
                    className="btn acc"
                    type="submit"
                    disabled={drawerBusy}
                  >
                    {saving ? 'Saving...' : 'Save'}
                  </button>
                ) : null}
              </div>
            </form>

            <RoadmapManagementActions
              actionFormOpen={actionFormOpen}
              actions={managementActions}
              canManageActions={canManageActions}
              editingAction={editingAction}
              error={managementActionsError}
              fetchActions={fetchManagementActions}
              itemId={editingItem.id}
              loading={managementActionsLoading}
              ownerNamesById={ownerNamesById}
              setActionFormOpen={setActionFormOpen}
              setEditingAction={setEditingAction}
            />

            <RoadmapEvidences
              attachTab={evidenceAttachTab}
              canUploadEvidence={canUploadEvidence}
              evidences={evidences}
              evidenceForm={evidenceForm}
              evidenceSaving={evidenceSaving}
              error={evidencesError}
              fetchEvidences={fetchEvidences}
              itemId={editingItem.id}
              loading={evidencesLoading}
              onSubmit={(event) => void submitRoadmapEvidence(event)}
              setAttachTab={setEvidenceAttachTab}
              setEvidenceFile={setEvidenceFile}
              setEvidenceForm={setEvidenceForm}
            />
          </aside>
        </div>
      ) : null}
    </section>
  );
}
