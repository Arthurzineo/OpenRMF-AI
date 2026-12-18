import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../lib/apiClient';
import { PlatformAdminPage } from './PlatformAdminPage';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
  withMetaGet: vi.fn(),
  post: vi.fn(),
  logout: vi.fn(),
}));
vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({ logout: mocks.logout }),
}));
vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();
  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      get: mocks.get,
      post: mocks.post,
      withMeta: { ...actual.apiClient.withMeta, get: mocks.withMetaGet },
    },
  };
});

const org = {
  id: 'org-1',
  name: 'Institution One',
  slug: 'institution-one',
  status: 'active',
  members_band: '1-4',
  projects_band: '0',
  has_admin: true,
  as_of: '2026-10-06T00:00:00Z',
};
function arrange(role: 'owner' | 'auditor' = 'owner') {
  mocks.get.mockImplementation((path: string) =>
    path === '/platform/me'
      ? Promise.resolve({ role })
      : Promise.resolve({
          organizations: 1,
          active: 1,
          pending: 0,
          suspended: 0,
          as_of: org.as_of,
        }),
  );
  mocks.withMetaGet.mockImplementation((path: string) =>
    path.startsWith('/platform/audit')
      ? Promise.resolve({ data: [], meta: { total_pages: 1 } })
      : Promise.resolve({ data: [org], meta: { total_pages: 1 } }),
  );
}

describe('PlatformAdminPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });
  it('renders banded metadata and operator actions without tenant content', async () => {
    arrange();
    render(
      <MemoryRouter>
        <PlatformAdminPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Institution One')).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'Recent platform changes' }),
    ).toBeInTheDocument();
    expect(screen.getByText(/Members: 1-4/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Suspend' })).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Create and invite' }),
    ).toBeInTheDocument();
    expect(screen.queryByText(/tenant secret/i)).not.toBeInTheDocument();
  });
  it('hides mutations from auditor', async () => {
    arrange('auditor');
    render(
      <MemoryRouter>
        <PlatformAdminPage />
      </MemoryRouter>,
    );
    expect(await screen.findByText('Institution One')).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'Recent platform changes' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Suspend' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Create and invite' }),
    ).not.toBeInTheDocument();
  });
  it('blocks a tenant user without displaying platform metadata', async () => {
    mocks.get.mockRejectedValue(
      new ApiError({ code: 'FORBIDDEN', message: 'denied', status: 403 }),
    );
    render(
      <MemoryRouter>
        <PlatformAdminPage />
      </MemoryRouter>,
    );
    expect(
      await screen.findByText('Platform access denied'),
    ).toBeInTheDocument();
    expect(mocks.withMetaGet).not.toHaveBeenCalled();
  });
  it('reuses the idempotency key after a failed create attempt', async () => {
    arrange();
    mocks.post
      .mockRejectedValueOnce(new Error('network'))
      .mockResolvedValueOnce({ id: 'new-org' });
    render(
      <MemoryRouter>
        <PlatformAdminPage />
      </MemoryRouter>,
    );
    await screen.findByText('Institution One');
    fireEvent.change(screen.getByLabelText('Institution name'), {
      target: { value: 'New Institution' },
    });
    fireEvent.change(screen.getByLabelText('First administrator email'), {
      target: { value: 'admin@example.test' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Create and invite' }));
    await screen.findByRole('alert');
    fireEvent.click(screen.getByRole('button', { name: 'Create and invite' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalledTimes(2));
    expect(mocks.post.mock.calls[0][2].headers['Idempotency-Key']).toBe(
      mocks.post.mock.calls[1][2].headers['Idempotency-Key'],
    );
  });
  it('requires an explicit reason before suspending an institution', async () => {
    arrange();
    mocks.post.mockResolvedValue({});
    render(
      <MemoryRouter>
        <PlatformAdminPage />
      </MemoryRouter>,
    );
    await screen.findByText('Institution One');
    fireEvent.click(screen.getByRole('button', { name: 'Suspend' }));
    expect(mocks.post).not.toHaveBeenCalled();
    fireEvent.change(screen.getByLabelText('Reason for status change'), {
      target: { value: 'policy' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Confirm suspend' }));
    await waitFor(() => expect(mocks.post).toHaveBeenCalled());
    expect(mocks.post).toHaveBeenCalledWith(
      '/platform/organizations/org-1/suspend',
      { reason_code: 'policy' },
    );
  });
});
