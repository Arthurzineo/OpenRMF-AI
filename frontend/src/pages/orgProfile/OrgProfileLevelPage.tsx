import {
  useCallback,
  useEffect,
  useRef,
  useState,
  type FormEvent,
} from 'react';

import { AuditTrailDrawer } from '../../components/audit/AuditTrailDrawer';
import { ErrorPanel } from '../../components/feedback/ErrorPanel';
import { SkeletonTable } from '../../components/feedback/Skeleton';
import { useToast } from '../../components/feedback/ToastContext';
import { apiClient, type ApiError } from '../../lib/apiClient';
import { ActionAuditRead, ActionProfileEdit, useCan } from '../../lib/rbac';
import { ProfileTabs } from './ProfileTabs';
import { CreateProfileItemDrawer } from './components/CreateProfileItemDrawer';
import { FunctionRail } from './components/FunctionRail';
import { LevelDots } from './components/LevelDots';
import {
  createProfileItemPayload,
  debounceMs,
  emptyCreateProfileItemForm,
  emptyGroups,
  fieldErrorsFromApiError,
  formatCode,
  functions,
  levelMap,
  normalizeGroups,
  totalItems,
  updateGroupedLevel,
  type CreateProfileItemFormState,
  type CreateProfileItemFieldErrors,
  type GroupedProfileItems,
  type LevelField,
  type ProfileItem,
} from './orgProfileModel';

interface LevelPageProps {
  endpoint: '/profile/current' | '/profile/target';
  field: LevelField;
  tabTitle: string;
  heading: string;
  subtitle: string;
}

export function OrgProfileLevelPage({
  endpoint,
  field,
  heading,
  subtitle,
  tabTitle,
}: LevelPageProps) {
  const canEdit = useCan(ActionProfileEdit);
  const canReadAudit = useCan(ActionAuditRead);
  const toast = useToast();
  const [groups, setGroups] = useState<GroupedProfileItems>(() =>
    emptyGroups(),
  );
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | Error | null>(null);
  const [savingIds, setSavingIds] = useState<Record<string, boolean>>({});
  const [auditItem, setAuditItem] = useState<ProfileItem | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [createForm, setCreateForm] = useState<CreateProfileItemFormState>(() =>
    emptyCreateProfileItemForm(),
  );
  const [createSaving, setCreateSaving] = useState(false);
  const [createFieldErrors, setCreateFieldErrors] =
    useState<CreateProfileItemFieldErrors>({});
  const committedLevels = useRef<Record<string, number | null>>({});
  const timers = useRef<Record<string, number>>({});

  const fetchGroups = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response =
        await apiClient.get<Partial<GroupedProfileItems>>(endpoint);
      const normalized = normalizeGroups(response);
      committedLevels.current = levelMap(normalized, field);
      setGroups(normalized);
    } catch (incomingError) {
      setError(incomingError as ApiError | Error);
    } finally {
      setLoading(false);
    }
  }, [endpoint, field]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void fetchGroups();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [fetchGroups]);

  useEffect(() => {
    const pendingTimers = timers.current;

    return () => {
      Object.values(pendingTimers).forEach(window.clearTimeout);
    };
  }, []);

  function updateLevel(item: ProfileItem, value: number) {
    setGroups((current) => updateGroupedLevel(current, item.id, field, value));

    if (timers.current[item.id]) {
      window.clearTimeout(timers.current[item.id]);
    }

    timers.current[item.id] = window.setTimeout(async () => {
      setSavingIds((current) => ({ ...current, [item.id]: true }));
      try {
        const updated = await apiClient.put<ProfileItem>(
          `/profile/items/${item.id}`,
          { [field]: value },
        );
        committedLevels.current[item.id] = updated?.[field] ?? value;
        if (updated) {
          setGroups((current) =>
            updateGroupedLevel(current, item.id, field, updated[field]),
          );
        }
      } catch (incomingError) {
        const previous = committedLevels.current[item.id] ?? null;
        setGroups((current) =>
          updateGroupedLevel(current, item.id, field, previous),
        );
        toast.error(incomingError as ApiError | Error);
      } finally {
        setSavingIds((current) => ({ ...current, [item.id]: false }));
      }
    }, debounceMs);
  }

  async function submitCreateProfileItem(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!canEdit) {
      return;
    }

    setCreateSaving(true);
    setCreateFieldErrors({});
    try {
      await apiClient.post<ProfileItem>(
        '/profile/items',
        createProfileItemPayload(createForm),
      );
      toast.info('Profile subcategory created');
      setCreateOpen(false);
      setCreateForm(emptyCreateProfileItemForm());
      await fetchGroups();
    } catch (incomingError) {
      setCreateFieldErrors(fieldErrorsFromApiError(incomingError));
      toast.error(incomingError as ApiError | Error);
    } finally {
      setCreateSaving(false);
    }
  }

  function updateCreateForm<K extends keyof CreateProfileItemFormState>(
    fieldName: K,
    value: CreateProfileItemFormState[K],
  ) {
    setCreateForm((current) => ({ ...current, [fieldName]: value }));
    setCreateFieldErrors((current) => ({ ...current, [fieldName]: undefined }));
  }

  const hasItems = totalItems(groups) > 0;
  const levelHeading =
    field === 'current_level' ? 'Current level' : 'Target level';
  const levelMaturityLabel =
    field === 'current_level'
      ? 'Current maturity level'
      : 'Target maturity level';

  return (
    <section className="org-profile-page">
      <ProfileTabs subtitle={subtitle} title={tabTitle} />
      {loading ? <SkeletonTable rows={6} /> : null}
      {!loading && error ? (
        <ErrorPanel error={error} onRetry={fetchGroups} />
      ) : null}
      {!loading && !error && !hasItems ? (
        <section className="card org-profile-empty">
          <p className="label">Empty profile</p>
          <h2 className="h2">No profile items have been created yet.</h2>
          {canEdit ? (
            <button
              className="btn sm"
              type="button"
              onClick={() => setCreateOpen(true)}
            >
              New subcategory
            </button>
          ) : null}
        </section>
      ) : null}
      {!loading && !error && hasItems ? (
        <div className="org-profile-grid">
          <FunctionRail groups={groups} />
          <div className="card org-profile-checklist">
            <div className="org-profile-card-head">
              <div>
                <h2 className="h3">{heading}</h2>
                <p className="muted org-profile-note">
                  {canEdit
                    ? 'Changes are saved automatically.'
                    : 'Read-only access for this role.'}
                </p>
              </div>
              <div className="org-profile-card-actions">
                <span className="mono dim">{totalItems(groups)} ITEMS</span>
                {canEdit ? (
                  <button
                    className="btn sm"
                    type="button"
                    onClick={() => setCreateOpen(true)}
                  >
                    New subcategory
                  </button>
                ) : null}
              </div>
            </div>
            <div className="org-profile-checklist-head">
              <span>ID</span>
              <span>Subcategory</span>
              <span>{levelHeading}</span>
            </div>
            {functions.map(({ key, label, badge }) => (
              <div className="org-profile-group" key={key}>
                <div className="org-profile-group-title">
                  <span className={`bdg ${badge}`}>{label}</span>
                  <span className="mono dim">{groups[key].length} items</span>
                </div>
                {groups[key].map((item) => (
                  <div className="chk org-profile-item" key={item.id}>
                    <span className="num">{formatCode(item)}</span>
                    <span className="title">{item.title}</span>
                    <LevelDots
                      canEdit={canEdit}
                      field={field}
                      item={item}
                      onChange={updateLevel}
                      saving={Boolean(savingIds[item.id])}
                    />
                    <span className="sr-only">
                      {levelMaturityLabel}: {item[field] ?? 'N/A'} of 5
                    </span>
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
                ))}
              </div>
            ))}
          </div>
        </div>
      ) : null}
      <AuditTrailDrawer
        entityId={auditItem?.id ?? ''}
        entityType="profile_item"
        open={Boolean(auditItem)}
        title={`History - ${auditItem?.title ?? 'Profile item'}`}
        onClose={() => setAuditItem(null)}
      />
      {createOpen ? (
        <CreateProfileItemDrawer
          fieldErrors={createFieldErrors}
          form={createForm}
          saving={createSaving}
          onClose={() => setCreateOpen(false)}
          onSubmit={(event) => void submitCreateProfileItem(event)}
          onUpdate={updateCreateForm}
        />
      ) : null}
    </section>
  );
}
