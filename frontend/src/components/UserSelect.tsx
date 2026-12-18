import { useMemo } from 'react';

import { useOrgMembers } from '../lib/useOrgMembers';

interface UserSelectProps {
  value: string | null;
  onChange: (userId: string | null) => void;
  disabled?: boolean;
  includeUnassigned?: boolean;
  id?: string;
  'aria-label'?: string;
  emptyLabel?: string;
}

export function UserSelect({
  value,
  onChange,
  disabled = false,
  includeUnassigned = true,
  id,
  'aria-label': ariaLabel,
  emptyLabel = 'Unassigned',
}: UserSelectProps) {
  const { members, loading } = useOrgMembers();
  const selectedValue = value ?? '';
  const hasSelectedMember =
    !value || members.some((member) => member.user_id === value);
  const sortedMembers = useMemo(
    () =>
      [...members].sort(
        (left, right) =>
          left.name.localeCompare(right.name) ||
          left.user_id.localeCompare(right.user_id),
      ),
    [members],
  );

  return (
    <select
      aria-label={ariaLabel}
      className="inp"
      disabled={disabled}
      id={id}
      value={selectedValue}
      onChange={(event) => onChange(event.target.value || null)}
    >
      {includeUnassigned ? <option value="">{emptyLabel}</option> : null}
      {loading ? (
        <option disabled value="__loading">
          Loading...
        </option>
      ) : null}
      {!hasSelectedMember ? <option value={value ?? ''}>{value}</option> : null}
      {sortedMembers.map((member) => (
        <option key={member.user_id} value={member.user_id}>
          {member.name} ({member.user_id.slice(0, 8)})
        </option>
      ))}
    </select>
  );
}
