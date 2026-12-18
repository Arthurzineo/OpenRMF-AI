import { type ApiError, type ApiResponse } from '../../lib/apiClient';

export type ProfileFunction = 'govern' | 'map' | 'measure' | 'manage';
export type LevelField = 'current_level' | 'target_level';
export type Priority = 'critical' | 'high' | 'medium' | 'low';
export type ProfileStatus =
  | 'not_started'
  | 'in_progress'
  | 'implemented'
  | 'monitoring'
  | 'closed'
  | 'not_applicable';
export type GapLabel = 'none' | 'low' | 'medium' | 'high';
export type EvidenceType =
  | 'document'
  | 'link'
  | 'screenshot'
  | 'log'
  | 'report'
  | 'policy'
  | 'test_record'
  | 'approval_record'
  | 'meeting_note'
  | 'other';
export type EvidenceReviewStatus =
  | 'pending'
  | 'approved'
  | 'rejected'
  | 'expired';
export type EvidenceAttachTab = 'file' | 'url';

export interface ProfileItem {
  id: string;
  function: ProfileFunction;
  category: string | null;
  code: string | null;
  title: string;
  description: string | null;
  current_level: number | null;
  target_level: number | null;
  priority: Priority | null;
  plan_notes: string | null;
  owner_user_id: string | null;
  due_date: string | null;
  status: ProfileStatus | null;
  evidence_required: boolean;
}

export interface EvidenceResponse {
  id: string;
  organization_id: string;
  related_entity_type: 'profile_item';
  related_entity_id: string;
  evidence_type: EvidenceType;
  file_name: string | null;
  mime_type: string | null;
  file_size_bytes: number | null;
  url: string | null;
  description: string | null;
  review_status: EvidenceReviewStatus;
  uploaded_by: string | null;
  reviewed_by: string | null;
  reviewed_at: string | null;
  created_at: string;
  updated_at: string;
}

export interface GapItem {
  id: string;
  function: ProfileFunction;
  title: string;
  current_level: number;
  target_level: number;
  gap: number;
  gap_label: GapLabel;
}

export type GroupedProfileItems = Record<ProfileFunction, ProfileItem[]>;
export type CreateProfileField =
  | 'function'
  | 'title'
  | 'code'
  | 'description'
  | 'current_level'
  | 'target_level'
  | 'priority';

export interface CreateProfileItemFormState {
  function: ProfileFunction;
  title: string;
  code: string;
  description: string;
  current_level: number;
  target_level: number;
  priority: Priority | '';
}

export type CreateProfileItemFieldErrors = Partial<
  Record<CreateProfileField, string>
>;

export const functions: Array<{
  key: ProfileFunction;
  label: string;
  badge: string;
  accent: string;
}> = [
  { key: 'govern', label: 'Govern', badge: 'gov', accent: 'var(--accent)' },
  { key: 'map', label: 'Map', badge: 'map', accent: 'var(--green)' },
  { key: 'measure', label: 'Measure', badge: 'meas', accent: 'var(--gold)' },
  { key: 'manage', label: 'Manage', badge: 'man', accent: 'var(--navy)' },
];

export const levelValues = [0, 1, 2, 3, 4, 5];
export const debounceMs = 500;
export const priorityValues: Priority[] = ['critical', 'high', 'medium', 'low'];
export const statusValues: ProfileStatus[] = [
  'not_started',
  'in_progress',
  'implemented',
  'monitoring',
  'closed',
  'not_applicable',
];
export const evidenceTypes: EvidenceType[] = [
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
];

export const priorityRank: Record<Priority, number> = {
  critical: 0,
  high: 1,
  medium: 2,
  low: 3,
};

export const evidenceTypeLabels: Record<EvidenceType, string> = {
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

export const reviewBadgeClass: Record<EvidenceReviewStatus, string> = {
  pending: 'med',
  approved: 'low',
  rejected: 'crit',
  expired: 'high',
};

export function emptyGroups(): GroupedProfileItems {
  return {
    govern: [],
    map: [],
    measure: [],
    manage: [],
  };
}

export function codeRank(item: ProfileItem): [number, number] {
  const match = (item.code ?? '').match(/(\d+)\.(\d+)/);
  if (!match) {
    return [Number.MAX_SAFE_INTEGER, Number.MAX_SAFE_INTEGER];
  }
  return [Number(match[1]), Number(match[2])];
}

export function compareByCode(left: ProfileItem, right: ProfileItem): number {
  const [lc, ls] = codeRank(left);
  const [rc, rs] = codeRank(right);
  return lc - rc || ls - rs || left.title.localeCompare(right.title);
}

export function normalizeGroups(
  incoming: Partial<GroupedProfileItems> | null,
): GroupedProfileItems {
  const groups = emptyGroups();

  functions.forEach(({ key }) => {
    groups[key] = [...(incoming?.[key] ?? [])].sort(compareByCode);
  });

  return groups;
}

export function totalItems(groups: GroupedProfileItems): number {
  return functions.reduce((total, { key }) => total + groups[key].length, 0);
}

export function averageLevel(items: ProfileItem[], field: LevelField): number {
  const levels = items
    .map((item) => item[field])
    .filter((level): level is number => level !== null);

  if (levels.length === 0) {
    return 0;
  }

  return levels.reduce((sum, level) => sum + level, 0) / levels.length;
}

export function toPercent(level: number): number {
  return Math.round((level / 5) * 100 * 10) / 10;
}

export function levelMap(
  groups: GroupedProfileItems,
  field: LevelField,
): Record<string, number | null> {
  return functions.reduce<Record<string, number | null>>((acc, { key }) => {
    groups[key].forEach((item) => {
      acc[item.id] = item[field];
    });
    return acc;
  }, {});
}

export function updateGroupedLevel(
  groups: GroupedProfileItems,
  id: string,
  field: LevelField,
  value: number | null,
): GroupedProfileItems {
  return functions.reduce<GroupedProfileItems>((acc, { key }) => {
    acc[key] = groups[key].map((item) =>
      item.id === id ? { ...item, [field]: value } : item,
    );
    return acc;
  }, emptyGroups());
}

export function levelButtonLabel(
  item: ProfileItem,
  field: LevelField,
  value: number,
): string {
  const kind = field === 'current_level' ? 'current' : 'target';
  return `Set ${kind} level ${value} for ${item.title}`;
}

export function formatFunction(functionName: ProfileFunction) {
  return (
    functions.find((item) => item.key === functionName)?.label ?? functionName
  );
}

export function formatCode(item: ProfileItem) {
  return item.code || item.category || item.id.slice(0, 8);
}

export function formatStatus(status: string | null) {
  return status ? status.replace(/_/g, ' ') : 'No status';
}

export function formatPercentValue(value: number | null): string {
  return value === null ? 'N/A' : `${value.toFixed(1)}%`;
}

export function formatDueDate(value: string | null) {
  if (!value) {
    return 'No date';
  }

  const parsed = new Date(`${value}T00:00:00`);

  if (Number.isNaN(parsed.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', {
    month: 'short',
    day: 'numeric',
    year: 'numeric',
  }).format(parsed);
}

export function priorityClass(priority: Priority | null) {
  if (priority === 'critical') {
    return 'crit';
  }
  if (priority === 'high') {
    return 'high';
  }
  if (priority === 'medium') {
    return 'med';
  }
  return 'low';
}

export function gapClass(label: GapLabel) {
  if (label === 'high') {
    return 'high';
  }
  if (label === 'medium') {
    return 'med';
  }
  return 'low';
}

export function sortRoadmapItems(left: ProfileItem, right: ProfileItem) {
  const leftPriority = left.priority ? priorityRank[left.priority] : 4;
  const rightPriority = right.priority ? priorityRank[right.priority] : 4;

  if (leftPriority !== rightPriority) {
    return leftPriority - rightPriority;
  }

  const leftDate = left.due_date ?? '9999-12-31';
  const rightDate = right.due_date ?? '9999-12-31';

  if (leftDate !== rightDate) {
    return leftDate.localeCompare(rightDate);
  }

  return left.title.localeCompare(right.title);
}

export interface RoadmapFormState {
  priority: Priority | '';
  due_date: string;
  status: ProfileStatus | '';
  owner_user_id: string;
  plan_notes: string;
}

export interface RoadmapEvidenceFormState {
  evidence_type: EvidenceType;
  name: string;
  description: string;
  url: string;
}

export function itemToRoadmapForm(item: ProfileItem): RoadmapFormState {
  return {
    priority: item.priority ?? '',
    due_date: item.due_date ?? '',
    status: item.status ?? '',
    owner_user_id: item.owner_user_id ?? '',
    plan_notes: item.plan_notes ?? '',
  };
}

export function roadmapFormToPayload(form: RoadmapFormState) {
  return {
    priority: form.priority || null,
    due_date: form.due_date || null,
    status: form.status || null,
    owner_user_id: form.owner_user_id.trim() || null,
    plan_notes: form.plan_notes,
  };
}

export function emptyRoadmapEvidenceForm(): RoadmapEvidenceFormState {
  return {
    evidence_type: 'document',
    name: '',
    description: '',
    url: '',
  };
}

export function emptyCreateProfileItemForm(): CreateProfileItemFormState {
  return {
    function: 'govern',
    title: '',
    code: '',
    description: '',
    current_level: 0,
    target_level: 5,
    priority: '',
  };
}

export function createProfileItemPayload(form: CreateProfileItemFormState) {
  return {
    function: form.function,
    title: form.title.trim(),
    code: form.code.trim() || null,
    description: form.description.trim() || null,
    current_level: form.current_level,
    target_level: form.target_level,
    priority: form.priority || null,
  };
}

export function fieldErrorsFromApiError(
  error: unknown,
): CreateProfileItemFieldErrors {
  if (!(error instanceof Error) || !('details' in error)) {
    return {};
  }

  const details = (error as ApiError).details;
  if (!details || typeof details !== 'object' || Array.isArray(details)) {
    return {};
  }

  const errors: CreateProfileItemFieldErrors = {};
  for (const field of [
    'function',
    'title',
    'code',
    'description',
    'current_level',
    'target_level',
    'priority',
  ] as const) {
    const value = (details as Record<string, unknown>)[field];
    if (Array.isArray(value)) {
      errors[field] = value.map(String).join(', ');
    } else if (typeof value === 'string') {
      errors[field] = value;
    }
  }
  return errors;
}

export function isEditableLevel(value: number | null): value is number {
  return value !== null;
}

export type { ApiResponse };
