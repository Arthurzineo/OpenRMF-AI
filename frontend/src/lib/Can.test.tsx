import { screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { useAuth } from '../context/AuthContext';
import { useOrganization } from '../context/OrganizationContext';
import { renderWithProviders } from '../test/renderWithProviders';
import { ActionProjectCreate, Can, RoleAdmin, RoleAuditor } from './rbac';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('./apiClient', () => ({
  apiClient: {
    get: apiClientMocks.get,
    post: apiClientMocks.post,
  },
  setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
  setOrgIdProvider: apiClientMocks.setOrgIdProvider,
}));

function CanHarness() {
  const { loading } = useAuth();
  const { activeOrg } = useOrganization();

  if (loading || !activeOrg) {
    return <span>Loading permissions</span>;
  }

  return (
    <Can action={ActionProjectCreate} fallback={<span>Denied</span>}>
      <span>Allowed</span>
    </Can>
  );
}

describe('Can', () => {
  beforeEach(() => {
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('renders children for admin write permissions', async () => {
    mockAuthenticatedRole(RoleAdmin);

    renderWithProviders(<CanHarness />);

    expect(await screen.findByText('Allowed')).toBeInTheDocument();
    expect(screen.queryByText('Denied')).not.toBeInTheDocument();
  });

  it('renders fallback for auditor write permissions', async () => {
    mockAuthenticatedRole(RoleAuditor);

    renderWithProviders(<CanHarness />);

    expect(await screen.findByText('Denied')).toBeInTheDocument();
    expect(screen.queryByText('Allowed')).not.toBeInTheDocument();
  });
});

function mockAuthenticatedRole(role: string) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockResolvedValueOnce({
    user: {
      id: 'user-1',
      name: 'Jane Doe',
      email: 'jane@example.test',
    },
    organizations: [
      {
        id: 'org-1',
        name: 'Acme RMF',
        role,
      },
    ],
  });
}
