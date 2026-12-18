import { useEffect, useMemo, useState } from 'react';

import { useOrganization } from '../context/OrganizationContext';

export interface OrgResourceState<T> {
  data: T[];
  loading: boolean;
  error: Error | null;
}

interface OrgResourceCacheEntry<T> {
  items: T[];
  error: Error | null;
  promise?: Promise<T[]>;
}

interface OrgResourceOptions<T> {
  fetch: () => Promise<T[]>;
  errorMessage: string;
}

function emptyState<T>(): OrgResourceState<T> {
  return {
    data: [],
    loading: false,
    error: null,
  };
}

export function createOrgResource<T>(options: OrgResourceOptions<T>) {
  const cache = new Map<string, OrgResourceCacheEntry<T>>();

  function cachedState(orgId: string | null): OrgResourceState<T> {
    if (!orgId) {
      return emptyState<T>();
    }

    const cached = cache.get(orgId);
    if (!cached) {
      return {
        data: [],
        loading: true,
        error: null,
      };
    }

    return {
      data: cached.items,
      loading: Boolean(cached.promise),
      error: cached.error,
    };
  }

  function normalizeError(error: unknown): Error {
    return error instanceof Error ? error : new Error(options.errorMessage);
  }

  function load(orgId: string): Promise<T[]> {
    const cached = cache.get(orgId);
    if (cached?.promise) {
      return cached.promise;
    }
    if (cached) {
      return Promise.resolve(cached.items);
    }

    const promise = options
      .fetch()
      .then((items) => {
        const normalized = items ?? [];
        cache.set(orgId, { items: normalized, error: null });
        return normalized;
      })
      .catch((error: unknown) => {
        const normalizedError = normalizeError(error);
        cache.set(orgId, { items: [], error: normalizedError });
        return [];
      });

    cache.set(orgId, {
      items: [],
      error: null,
      promise,
    });

    return promise;
  }

  function invalidate(orgId?: string | null) {
    if (orgId) {
      cache.delete(orgId);
      return;
    }

    cache.clear();
  }

  function useResource(): OrgResourceState<T> {
    const { activeOrg } = useOrganization();
    const orgId = activeOrg?.id ?? null;
    const [state, setState] = useState<OrgResourceState<T>>(() =>
      cachedState(orgId),
    );

    useEffect(() => {
      let cancelled = false;

      void (async () => {
        if (!orgId) {
          setState(emptyState<T>());
          return;
        }

        setState(cachedState(orgId));
        const items = await load(orgId);
        if (!cancelled) {
          const cached = cache.get(orgId);
          setState({
            data: items,
            loading: false,
            error: cached?.error ?? null,
          });
        }
      })();

      return () => {
        cancelled = true;
      };
    }, [orgId]);

    return useMemo(
      () => ({
        data: state.data,
        loading: state.loading,
        error: state.error,
      }),
      [state.data, state.error, state.loading],
    );
  }

  return { invalidate, useResource };
}
