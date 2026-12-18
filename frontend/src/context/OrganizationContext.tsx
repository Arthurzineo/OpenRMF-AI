/* eslint-disable react-refresh/only-export-components */
import {
  Fragment,
  createContext,
  type PropsWithChildren,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';

import { setOrgIdProvider } from '../lib/apiClient';
import { type AuthOrganization, useAuth } from './AuthContext';

const ORG_STORAGE_KEY = 'openrmf.activeOrgId';

interface OrganizationContextValue {
  activeOrg: AuthOrganization | null;
  organizations: AuthOrganization[];
  switchOrg: (orgId: string) => void;
}

const OrganizationContext = createContext<OrganizationContextValue | null>(
  null,
);

function readStoredOrgId(): string | null {
  if (typeof window === 'undefined') {
    return null;
  }

  return window.localStorage.getItem(ORG_STORAGE_KEY);
}

export function OrganizationProvider({ children }: PropsWithChildren) {
  const { organizations } = useAuth();
  const [activeOrgId, setActiveOrgId] = useState<string | null>(() =>
    readStoredOrgId(),
  );

  const activeOrg = useMemo(() => {
    if (organizations.length === 0) {
      return null;
    }

    return (
      organizations.find((organization) => organization.id === activeOrgId) ??
      organizations[0]
    );
  }, [activeOrgId, organizations]);

  useEffect(() => {
    if (!activeOrg) {
      window.localStorage.removeItem(ORG_STORAGE_KEY);
      return;
    }

    window.localStorage.setItem(ORG_STORAGE_KEY, activeOrg.id);
  }, [activeOrg]);

  useEffect(() => {
    setOrgIdProvider(() => activeOrg?.id ?? null);
  }, [activeOrg]);

  const switchOrg = useCallback(
    (orgId: string) => {
      const nextOrg = organizations.find(
        (organization) => organization.id === orgId,
      );

      if (!nextOrg) {
        throw new Error(`Cannot switch to unknown organization: ${orgId}`);
      }

      window.localStorage.setItem(ORG_STORAGE_KEY, nextOrg.id);
      setActiveOrgId(nextOrg.id);
    },
    [organizations],
  );

  const value = useMemo<OrganizationContextValue>(
    () => ({
      activeOrg,
      organizations,
      switchOrg,
    }),
    [activeOrg, organizations, switchOrg],
  );

  return (
    <OrganizationContext.Provider value={value}>
      <Fragment key={activeOrg?.id ?? 'no-active-org'}>{children}</Fragment>
    </OrganizationContext.Provider>
  );
}

export function useOrganization(): OrganizationContextValue {
  const context = useContext(OrganizationContext);

  if (!context) {
    throw new Error('useOrganization must be used within OrganizationProvider');
  }

  return context;
}
