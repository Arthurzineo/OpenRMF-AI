import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor, RoleRiskAnalyst } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { MembersPage } from './MembersPage';

const apiClientMocks = vi.hoisted(() => ({
  delete: vi.fn(),
  get: vi.fn(),
  patch: vi.fn(),
  post: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      delete: apiClientMocks.delete,
      get: apiClientMocks.get,
      patch: apiClientMocks.patch,
      post: apiClientMocks.post,
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const members = [
  {
    user_id: 'user-admin',
    name: 'Jane Admin',
    email: 'jane@example.test',
    role: RoleAdmin,
  },
  {
    user_id: 'user-risk',
    name: 'Rita Risk',
    email: 'rita@example.test',
    role: RoleRiskAnalyst,
  },
];

describe('MembersPage', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.patch.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('lists members and provisions a member as admin', async () => {
    mockAuthenticatedMembers(RoleAdmin);
    apiClientMocks.post.mockResolvedValueOnce({
      user_id: 'user-new',
      name: 'Nina New',
      email: 'nina@example.test',
      role: RoleAuditor,
    });

    renderMembersPage();

    expect(await screen.findByText('Jane Admin')).toBeInTheDocument();
    expect(screen.getByText('Rita Risk')).toBeInTheDocument();

    fireEvent.click(screen.getByRole('button', { name: 'Add member' }));
    const dialog = screen.getByRole('dialog', {
      name: 'Add organization member',
    });
    fireEvent.change(within(dialog).getByLabelText('Email'), {
      target: { value: 'nina@example.test' },
    });
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'Nina New' },
    });
    fireEvent.change(within(dialog).getByLabelText('Password'), {
      target: { value: 'password123' },
    });
    fireEvent.change(within(dialog).getByLabelText('Role'), {
      target: { value: RoleAuditor },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Add member' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/organization/members',
        {
          email: 'nina@example.test',
          name: 'Nina New',
          password: 'password123',
          role: RoleAuditor,
        },
      );
    });
    expect(apiClientMocks.get).toHaveBeenCalledWith('/organization/members');
  });

  it('updates and removes members as admin', async () => {
    mockAuthenticatedMembers(RoleAdmin);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    apiClientMocks.patch.mockResolvedValueOnce({
      ...members[1],
      role: RoleAuditor,
    });
    apiClientMocks.delete.mockResolvedValueOnce(null);

    renderMembersPage();

    expect(await screen.findByText('Rita Risk')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Role for rita@example.test'), {
      target: { value: RoleAuditor },
    });

    await waitFor(() => {
      expect(apiClientMocks.patch).toHaveBeenCalledWith(
        '/organization/members/user-risk',
        {
          role: RoleAuditor,
        },
      );
    });

    const ritaRow = screen.getByText('rita@example.test').closest('tr');
    expect(ritaRow).not.toBeNull();
    fireEvent.click(
      within(ritaRow as HTMLTableRowElement).getByRole('button', {
        name: 'Remove',
      }),
    );

    await waitFor(() => {
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        '/organization/members/user-risk',
      );
    });
  });

  it('blocks member management for non-admin users', async () => {
    mockAuthenticatedMembers(RoleAuditor);

    renderMembersPage();

    expect(
      await screen.findByRole('region', { name: 'Members access denied' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Add member' }),
    ).not.toBeInTheDocument();
    expect(apiClientMocks.get).not.toHaveBeenCalledWith(
      '/organization/members',
    );
  });
});

function renderMembersPage() {
  return renderWithProviders(
    <Routes>
      <Route element={<MembersPage />} path="/organization/members" />
    </Routes>,
    { initialEntries: ['/organization/members'] },
  );
}

function mockAuthenticatedMembers(role: string) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return Promise.resolve({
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
    if (path === '/organization/members') {
      return Promise.resolve(members);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}
