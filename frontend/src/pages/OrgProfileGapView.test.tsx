import { screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../test/renderWithProviders';
import { OrgProfileGapView } from './orgProfile/orgProfileData';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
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
      withMeta: {
        ...actual.apiClient.withMeta,
        get: apiClientMocks.withMetaGet,
      },
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

describe('OrgProfileGapView', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();

    window.localStorage.setItem('openrmf.token', 'stored-token');
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return Promise.resolve({
          user: { id: 'user-1', name: 'Jane Doe', email: 'jane@example.test' },
          organizations: [{ id: 'org-1', name: 'Acme RMF', role: 'admin' }],
        });
      }
      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
  });

  it('links only positive gaps to the matching roadmap item', async () => {
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [
        {
          id: 'profile-item-gap',
          function: 'govern',
          title: 'Gap item',
          current_level: 1,
          target_level: 4,
          gap: 3,
          gap_label: 'high',
        },
        {
          id: 'profile-item-complete',
          function: 'map',
          title: 'Complete item',
          current_level: 4,
          target_level: 4,
          gap: 0,
          gap_label: 'none',
        },
      ],
      meta: { counts: { none: 1, low: 0, medium: 0, high: 1 } },
    });

    renderWithProviders(<OrgProfileGapView />, {
      initialEntries: ['/profile/gap'],
    });

    const planLink = await screen.findByRole('link', {
      name: 'Plan roadmap item for Gap item',
    });
    expect(planLink).toHaveAttribute(
      'href',
      '/profile/roadmap?item=profile-item-gap',
    );
    expect(
      screen.queryByRole('link', {
        name: 'Plan roadmap item for Complete item',
      }),
    ).not.toBeInTheDocument();
  });
});
