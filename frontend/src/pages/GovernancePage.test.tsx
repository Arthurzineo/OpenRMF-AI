import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { GovernancePage } from './GovernancePage';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      get: apiClientMocks.get,
      post: apiClientMocks.post,
      put: apiClientMocks.put,
      delete: apiClientMocks.delete,
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const activeItem = {
  id: '11111111-1111-1111-1111-111111111111',
  organization_id: 'org-1',
  type: 'ai_policy',
  title: 'Enterprise AI Policy',
  description: 'Policy baseline',
  status: 'active',
  maturity_level: 4,
  owner_user_id: '22222222-2222-2222-2222-222222222222',
  last_review_at: '2026-01-10T00:00:00Z',
  next_review_at: '2099-06-01T00:00:00Z',
  evidence_required: true,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-10T00:00:00Z',
};

const overdueItem = {
  ...activeItem,
  id: '33333333-3333-3333-3333-333333333333',
  type: 'review_frequency',
  title: 'Review cadence',
  description: null,
  status: 'under_review',
  maturity_level: 2,
  owner_user_id: null,
  next_review_at: '2000-01-01T00:00:00Z',
};

const orgMembers = [
  {
    user_id: '22222222-2222-2222-2222-222222222222',
    name: 'Gina Governance',
    email: 'gina@example.test',
    role: RoleAdmin,
  },
];

describe('GovernancePage', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.delete.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads governance items from the real list endpoint', async () => {
    mockAuthenticatedRole(RoleAdmin, [activeItem]);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance'],
    });

    expect(await screen.findByText('Enterprise AI Policy')).toBeInTheDocument();
    expect(screen.getByText('Policy baseline')).toBeInTheDocument();
    expect(
      screen.getByText('Enterprise AI Policy').closest('tr'),
    ).toHaveTextContent('Active');
    expect(apiClientMocks.get).toHaveBeenCalledWith('/governance/items');
  });

  it('initializes the type filter from a valid URL parameter', async () => {
    mockAuthenticatedRole(RoleAdmin, [
      { ...activeItem, type: 'risk_appetite', title: 'Risk appetite policy' },
    ]);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance?type=risk_appetite'],
    });

    expect(await screen.findByText('Risk appetite policy')).toBeInTheDocument();
    expect(apiClientMocks.get).toHaveBeenCalledWith(
      '/governance/items?type=risk_appetite',
    );
    expect(screen.getByLabelText('Type')).toHaveValue('risk_appetite');
  });

  it('opens the drawer and creates an item with POST', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    apiClientMocks.post.mockResolvedValueOnce(activeItem);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance'],
    });

    const createButton = await screen.findByRole('button', {
      name: /new artifact/i,
    });
    fireEvent.click(createButton);

    const drawer = screen.getByRole('complementary', {
      name: /create governance item/i,
    });
    expect(
      within(drawer).queryByRole('region', { name: 'Governance evidences' }),
    ).not.toBeInTheDocument();
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Risk Appetite' },
    });
    fireEvent.change(within(drawer).getByLabelText('Type'), {
      target: { value: 'risk_appetite' },
    });
    fireEvent.change(within(drawer).getByLabelText(/Maximum risk severity/), {
      target: { value: '8' },
    });
    fireEvent.change(within(drawer).getByLabelText('Status'), {
      target: { value: 'active' },
    });
    fireEvent.change(within(drawer).getByLabelText('Next review'), {
      target: { value: '2099-06-01' },
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Save' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/governance/items', {
        type: 'risk_appetite',
        title: 'Risk Appetite',
        severity_limit: 8,
        description: null,
        status: 'active',
        maturity_level: null,
        owner_user_id: null,
        last_review_at: null,
        next_review_at: '2099-06-01T00:00:00Z',
        evidence_required: false,
      });
    });
  });

  it('shows governance evidences in edit mode and the requirement notice', async () => {
    mockAuthenticatedRole(RoleAdmin, [activeItem]);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance'],
    });

    await screen.findByText('Enterprise AI Policy');
    fireEvent.click(screen.getByRole('button', { name: 'Edit' }));

    const drawer = screen.getByRole('complementary', {
      name: /edit governance item/i,
    });
    expect(
      await within(drawer).findByRole('region', {
        name: 'Governance evidences',
      }),
    ).toBeInTheDocument();
    expect(
      within(drawer).getByText('Evidence required for this item.'),
    ).toBeInTheDocument();
    expect(apiClientMocks.get).toHaveBeenCalledWith(
      '/evidences/related/governance_item/11111111-1111-1111-1111-111111111111',
    );
  });

  it('marks overdue next review dates as critical', async () => {
    mockAuthenticatedRole(RoleAdmin, [overdueItem]);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance'],
    });

    const row = (await screen.findByText('Review cadence')).closest('tr');
    expect(row).not.toBeNull();
    const badge = within(row as HTMLElement).getByText('Jan 1, 2000');
    expect(badge).toHaveClass('bdg', 'crit');
  });

  it('does not show mutation controls for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor, [activeItem]);

    renderWithProviders(<GovernancePage />, {
      initialEntries: ['/governance'],
    });

    expect(await screen.findByText('Enterprise AI Policy')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /new artifact/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /edit/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /delete/i }),
    ).not.toBeInTheDocument();
  });
});

function mockAuthenticatedRole(role: string, items: unknown[]) {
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

    if (path.startsWith('/governance/items')) {
      return Promise.resolve(items);
    }

    if (path.startsWith('/evidences/related/governance_item/')) {
      return Promise.resolve([]);
    }

    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}
