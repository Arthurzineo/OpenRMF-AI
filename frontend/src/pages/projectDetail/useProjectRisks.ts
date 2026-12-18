import { useCallback, useState } from 'react';

import { useToast } from '../../components/feedback/ToastContext';
import { ApiError, apiClient } from '../../lib/apiClient';
import type { ManagementAction, Risk } from './projectDetailTypes';

export function useProjectRisks(projectId: string) {
  const toast = useToast();
  const [risks, setRisks] = useState<Risk[]>([]);
  const [actions, setActions] = useState<ManagementAction[]>([]);
  const [actionsLoading, setActionsLoading] = useState(false);

  const loadRisks = useCallback(async () => {
    if (!projectId) {
      setRisks([]);
      return [];
    }

    const response = await apiClient.withMeta.get<Risk[]>(
      `/projects/${projectId}/risks?page=1&page_size=100`,
    );
    const nextRisks = response?.data ?? [];
    setRisks(nextRisks);
    return nextRisks;
  }, [projectId]);

  const loadActions = useCallback(
    async (incomingRisks: Risk[]) => {
      setActionsLoading(true);
      try {
        const actionGroups = await Promise.all(
          incomingRisks.map(async (risk) => {
            const response = await apiClient.withMeta.get<ManagementAction[]>(
              `/risks/${risk.id}/actions?page=1&page_size=100`,
            );
            return response?.data ?? [];
          }),
        );
        setActions(actionGroups.flat());
      } catch (incomingError) {
        toast.error(incomingError as ApiError | Error);
        setActions([]);
      } finally {
        setActionsLoading(false);
      }
    },
    [toast],
  );

  return {
    actions,
    actionsLoading,
    loadActions,
    loadRisks,
    risks,
  };
}
