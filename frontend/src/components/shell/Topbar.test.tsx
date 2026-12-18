import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../../test/renderWithProviders';
import { Topbar } from './Topbar';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('../../lib/apiClient', () => ({
  apiClient: {
    get: apiClientMocks.get,
    post: apiClientMocks.post,
  },
  setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
  setOrgIdProvider: apiClientMocks.setOrgIdProvider,
}));

describe('Topbar organization switcher', () => {
  beforeEach(() => {
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('switches the active organization and persists it', async () => {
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
          role: 'admin',
        },
        {
          id: 'org-2',
          name: 'Globex AI',
          role: 'auditor',
        },
      ],
    });
    const user = userEvent.setup();
    renderWithProviders(<Topbar />);

    await waitFor(() =>
      expect(screen.getByLabelText('Organization')).toHaveValue('org-1'),
    );
    expect(screen.getAllByText('Acme RMF').length).toBeGreaterThan(0);

    const switcher = screen.getByLabelText('Organization');
    await user.selectOptions(switcher, 'org-2');

    await waitFor(() =>
      expect(screen.getByLabelText('Organization')).toHaveValue('org-2'),
    );
    expect(screen.getAllByText('Globex AI').length).toBeGreaterThan(0);
    expect(window.localStorage.getItem('openrmf.activeOrgId')).toBe('org-2');
  });
});
