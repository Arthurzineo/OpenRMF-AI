import { useMemo } from 'react';

import { apiClient } from './apiClient';
import { createOrgResource } from './orgResourceCache';

export interface OrgProject {
  id: string;
  name: string;
}

interface OrgProjectsState {
  projects: OrgProject[];
  loading: boolean;
  error: Error | null;
}

const orgProjects = createOrgResource<OrgProject>({
  fetch: async () => {
    const response = await apiClient.withMeta.get<OrgProject[]>(
      '/projects?page_size=100',
    );
    return response?.data ?? [];
  },
  errorMessage: 'Could not load organization projects.',
});

export function useOrgProjects(): OrgProjectsState {
  const { data, loading, error } = orgProjects.useResource();

  return useMemo(
    () => ({ projects: data, loading, error }),
    [data, error, loading],
  );
}
