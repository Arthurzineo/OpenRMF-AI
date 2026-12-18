import { useMemo } from 'react';

import { useOrgProjects } from '../lib/useOrgProjects';

interface ProjectSelectProps {
  value: string | null;
  onChange: (projectId: string | null) => void;
  disabled?: boolean;
  includeEmpty?: boolean;
  id?: string;
  'aria-label'?: string;
  emptyLabel?: string;
}

export function ProjectSelect({
  value,
  onChange,
  disabled = false,
  includeEmpty = true,
  id,
  'aria-label': ariaLabel,
  emptyLabel = 'No project',
}: ProjectSelectProps) {
  const { projects, loading } = useOrgProjects();
  const selectedValue = value ?? '';
  const hasSelectedProject =
    !value || projects.some((project) => project.id === value);
  const sortedProjects = useMemo(
    () =>
      [...projects].sort((left, right) => left.name.localeCompare(right.name)),
    [projects],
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
      {includeEmpty ? <option value="">{emptyLabel}</option> : null}
      {loading ? (
        <option disabled value="__loading">
          Loading...
        </option>
      ) : null}
      {!hasSelectedProject ? (
        <option value={value ?? ''}>{value}</option>
      ) : null}
      {sortedProjects.map((project) => (
        <option key={project.id} value={project.id}>
          {project.name}
        </option>
      ))}
    </select>
  );
}
