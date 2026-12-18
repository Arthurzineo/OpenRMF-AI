import {
  act,
  fireEvent,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { OrgProfileCurrent } from './OrgProfileCurrent';
import type { ProfileItem } from './orgProfile/orgProfileData';
import { targetProgressForItems } from './orgProfile/orgProfileMetrics';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  put: vi.fn(),
  post: vi.fn(),
  withMetaGet: vi.fn(),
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
      withMeta: {
        ...actual.apiClient.withMeta,
        get: apiClientMocks.withMetaGet,
      },
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const currentGroups = {
  govern: [
    {
      id: 'item-govern-1',
      organization_id: 'org-1',
      function: 'govern',
      category: 'Govern',
      code: 'GV-1.1',
      title: 'AI risk management strategy is established',
      description: null,
      current_level: 3,
      target_level: 5,
      priority: 'high',
      owner_user_id: null,
      due_date: '2026-06-15',
      status: 'in_progress',
      evidence_required: true,
      created_at: '2026-05-20T12:00:00Z',
      updated_at: '2026-05-20T12:00:00Z',
    },
  ],
  map: [],
  measure: [],
  manage: [],
};

describe('OrgProfileCurrent', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.useRealTimers();
    apiClientMocks.get.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('calculates progress toward target from current divided by target', () => {
    const items = [
      { current_level: 1, target_level: 4 },
      { current_level: 5, target_level: 2 },
      { current_level: 3, target_level: 0 },
    ] as unknown as ProfileItem[];

    expect(targetProgressForItems(items)).toBe(62.5);
  });

  it('loads current profile items and renders levels', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.put.mockResolvedValue(null);

    renderWithProviders(<OrgProfileCurrent />, {
      initialEntries: ['/profile/current'],
    });

    expect(
      await screen.findByText('AI risk management strategy is established'),
    ).toBeInTheDocument();
    expect(apiClientMocks.get).toHaveBeenCalledWith('/profile/current');
    expect(screen.getByText('GV-1.1')).toBeInTheDocument();
    expect(screen.getByText('Overall to target')).toBeInTheDocument();
    expect(screen.getAllByText('Progress to target')).toHaveLength(4);
    expect(screen.getAllByText('% to perfect (/5)')).toHaveLength(4);
    expect(screen.getByText('Current level')).toBeInTheDocument();
    expect(screen.getByLabelText(/Set current level 3/i)).toHaveClass('on');
  });

  it('creates a new profile subcategory and refetches the current profile', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.post.mockResolvedValueOnce({
      ...currentGroups.govern[0],
      id: 'item-custom-1',
      title: 'Custom AI intake checklist',
      code: 'GV-CUSTOM',
      current_level: 1,
      target_level: 4,
      priority: 'medium',
    });

    renderWithProviders(<OrgProfileCurrent />, {
      initialEntries: ['/profile/current'],
    });

    fireEvent.click(
      await screen.findByRole('button', { name: 'New subcategory' }),
    );
    const profileFetchesBeforeCreate = apiClientMocks.get.mock.calls.filter(
      ([path]) => path === '/profile/current',
    ).length;
    const drawer = screen.getByRole('complementary', {
      name: 'New subcategory',
    });
    fireEvent.change(within(drawer).getByLabelText('Function'), {
      target: { value: 'map' },
    });
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Custom AI intake checklist' },
    });
    fireEvent.change(within(drawer).getByLabelText('Code'), {
      target: { value: 'MAP-CUSTOM' },
    });
    fireEvent.change(within(drawer).getByLabelText('Description'), {
      target: { value: 'Document AI intake decisions.' },
    });
    fireEvent.change(within(drawer).getByLabelText('Current level'), {
      target: { value: '1' },
    });
    fireEvent.change(within(drawer).getByLabelText('Target level'), {
      target: { value: '4' },
    });
    fireEvent.change(within(drawer).getByLabelText('Priority'), {
      target: { value: 'medium' },
    });
    fireEvent.click(
      within(drawer).getByRole('button', { name: 'Create subcategory' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/profile/items', {
        function: 'map',
        title: 'Custom AI intake checklist',
        code: 'MAP-CUSTOM',
        description: 'Document AI intake decisions.',
        current_level: 1,
        target_level: 4,
        priority: 'medium',
      });
    });
    await waitFor(() => {
      expect(
        apiClientMocks.get.mock.calls.filter(
          ([path]) => path === '/profile/current',
        ).length,
      ).toBeGreaterThan(profileFetchesBeforeCreate);
    });
  });

  it('debounces current_level edits and sends PUT', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.put.mockResolvedValue({
      ...currentGroups.govern[0],
      current_level: 4,
    });

    renderWithProviders(<OrgProfileCurrent />, {
      initialEntries: ['/profile/current'],
    });

    const level4 = await screen.findByLabelText(/Set current level 4/i);
    vi.useFakeTimers();
    fireEvent.click(level4);

    await vi.advanceTimersByTimeAsync(499);
    expect(apiClientMocks.put).not.toHaveBeenCalled();

    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(apiClientMocks.put).toHaveBeenCalledWith(
      '/profile/items/item-govern-1',
      {
        current_level: 4,
      },
    );
  });

  it('renders current levels read-only for auditors without sending PUT', async () => {
    mockAuthenticatedRole(RoleAuditor);

    renderWithProviders(<OrgProfileCurrent />, {
      initialEntries: ['/profile/current'],
    });

    const level4 = await screen.findByLabelText(/Set current level 4/i);
    expect(level4).toBeDisabled();

    fireEvent.click(level4);
    await new Promise((resolve) => window.setTimeout(resolve, 20));
    expect(apiClientMocks.put).not.toHaveBeenCalled();
  });

  it('hides new subcategory for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor);

    renderWithProviders(<OrgProfileCurrent />, {
      initialEntries: ['/profile/current'],
    });

    expect(
      await screen.findByText('AI risk management strategy is established'),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'New subcategory' }),
    ).not.toBeInTheDocument();
  });
});

function mockAuthenticatedRole(role: string) {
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

    if (path === '/profile/current') {
      return Promise.resolve(currentGroups);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}
