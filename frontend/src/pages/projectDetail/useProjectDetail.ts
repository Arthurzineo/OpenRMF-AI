import { useCallback, useEffect, useState } from 'react';

import { ApiError, apiClient } from '../../lib/apiClient';
import {
  emptyMapForm,
  isNotFound,
  mapToForm,
  toApiError,
  type MapAssessment,
  type MapFormState,
  type Project,
  type Risk,
} from './projectDetailTypes';

interface UseProjectDetailParams {
  loadActions: (risks: Risk[]) => Promise<void>;
  loadRisks: () => Promise<Risk[]>;
  projectId: string;
}

export function useProjectDetail({
  loadActions,
  loadRisks,
  projectId,
}: UseProjectDetailParams) {
  const [project, setProject] = useState<Project | null>(null);
  const [map, setMap] = useState<MapAssessment | null>(null);
  const [mapForm, setMapForm] = useState<MapFormState>(emptyMapForm);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | null>(null);

  const loadDetail = useCallback(async () => {
    if (!projectId) {
      setError(
        new ApiError({
          code: 'PROJECT_ID_REQUIRED',
          message: 'Invalid project.',
          status: 0,
        }),
      );
      setLoading(false);
      return;
    }

    setLoading(true);
    setError(null);

    try {
      const loadedProject = await apiClient.get<Project>(
        `/projects/${projectId}`,
      );
      setProject(loadedProject);

      try {
        const loadedMap = await apiClient.get<MapAssessment>(
          `/projects/${projectId}/map`,
        );
        setMap(loadedMap);
        setMapForm(loadedMap ? mapToForm(loadedMap) : emptyMapForm);
      } catch (incomingError) {
        if (!isNotFound(incomingError)) {
          throw incomingError;
        }
        setMap(null);
        setMapForm(emptyMapForm);
      }

      const loadedRisks = await loadRisks();
      await loadActions(loadedRisks);
    } catch (incomingError) {
      setError(toApiError(incomingError));
    } finally {
      setLoading(false);
    }
  }, [loadActions, loadRisks, projectId]);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void loadDetail();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [loadDetail]);

  return {
    error,
    loading,
    loadDetail,
    map,
    mapForm,
    project,
    setMap,
    setMapForm,
    setProject,
  };
}
