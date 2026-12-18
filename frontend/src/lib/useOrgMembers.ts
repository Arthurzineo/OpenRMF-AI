import { useMemo } from 'react';

import { apiClient } from './apiClient';
import { createOrgResource } from './orgResourceCache';

export interface OrgMember {
  user_id: string;
  name: string;
}

interface OrgMembersState {
  members: OrgMember[];
  loading: boolean;
  error: Error | null;
}

const orgMembers = createOrgResource<OrgMember>({
  fetch: async () =>
    (await apiClient.get<OrgMember[]>('/organization/assignees')) ?? [],
  errorMessage: 'Could not load organization members.',
});

export function invalidateOrgMembers(orgId?: string | null) {
  orgMembers.invalidate(orgId);
}

export function useOrgMembers(): OrgMembersState {
  const { data, loading, error } = orgMembers.useResource();

  return useMemo(
    () => ({ members: data, loading, error }),
    [data, error, loading],
  );
}
