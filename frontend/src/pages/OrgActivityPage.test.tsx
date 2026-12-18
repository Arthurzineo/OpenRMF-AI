import { fireEvent, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../test/renderWithProviders';
import { OrgActivityPage } from './OrgActivityPage';

const mocks = vi.hoisted(() => ({
  canReadAudit: vi.fn(),
  withMetaGet: vi.fn(),
}));

vi.mock('../lib/rbac', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/rbac')>();

  return {
    ...actual,
    useCan: mocks.canReadAudit,
  };
});

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      withMeta: {
        ...actual.apiClient.withMeta,
        get: mocks.withMetaGet,
      },
    },
  };
});

const activityItems = [
  {
    id: 'audit-1',
    organizationId: 'org-1',
    userId: '12345678-abcdef',
    action: 'created',
    entityType: 'risk',
    entityId: '87654321-abcdef',
    createdAt: '2026-06-01T12:00:00Z',
  },
  {
    id: 'audit-2',
    organizationId: 'org-1',
    userId: null,
    action: 'updated',
    entityType: 'profile_item',
    entityId: null,
    createdAt: '2026-05-31T12:00:00Z',
  },
];

describe('OrgActivityPage', () => {
  beforeEach(() => {
    mocks.canReadAudit.mockReset();
    mocks.withMetaGet.mockReset();
  });

  it('loads and paginates the organization audit log', async () => {
    mocks.canReadAudit.mockReturnValue(true);
    mocks.withMetaGet.mockResolvedValue({
      data: activityItems,
      meta: { page: 1, page_size: 20, total: 22, total_pages: 2 },
    });

    renderWithProviders(<OrgActivityPage />);

    expect(await screen.findByText('Activity')).toBeInTheDocument();
    await waitFor(() =>
      expect(mocks.withMetaGet).toHaveBeenCalledWith(
        '/audit/logs?page=1&page_size=20',
      ),
    );
    expect(screen.getByText('12345678')).toBeInTheDocument();
    expect(screen.getByText(/created risk/)).toBeInTheDocument();
    expect(screen.getByText('System')).toBeInTheDocument();
    expect(screen.getByText(/updated profile_item/)).toBeInTheDocument();
    expect(screen.getByText(/ - 87654321$/)).toBeInTheDocument();
    fireEvent.click(screen.getAllByText('Event details')[0]);
    expect(screen.getByText('Entity: 87654321-abcdef')).toBeVisible();
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Prev' })).toBeDisabled();
    expect(screen.getByRole('button', { name: 'Next' })).toBeEnabled();
  });

  it('filters report exports and shows only approved audit metadata', async () => {
    mocks.canReadAudit.mockReturnValue(true);
    mocks.withMetaGet.mockResolvedValue({
      data: [
        {
          ...activityItems[0],
          entityType: 'report',
          action: 'export_requested',
          metadata: { format: 'json', privateField: 'not for display' },
        },
      ],
      meta: { page: 1, page_size: 20, total: 1, total_pages: 1 },
    });
    renderWithProviders(<OrgActivityPage />);
    fireEvent.change(await screen.findByLabelText('Entity type'), {
      target: { value: 'report' },
    });
    fireEvent.change(screen.getByLabelText('Event action'), {
      target: { value: 'export_requested' },
    });
    await waitFor(() =>
      expect(mocks.withMetaGet).toHaveBeenCalledWith(
        '/audit/logs?page=1&page_size=20&entity_type=report&action=export_requested',
      ),
    );
    fireEvent.click(await screen.findByText('Event details'));
    expect(screen.getByText('Format: json')).toBeVisible();
    expect(screen.queryByText(/not for display/)).not.toBeInTheDocument();
  });
  it('does not render the audit log without audit.read', async () => {
    mocks.canReadAudit.mockReturnValue(false);

    renderWithProviders(<OrgActivityPage />);

    expect(
      await screen.findByText('You do not have permission to view activity.'),
    ).toBeInTheDocument();
    expect(mocks.withMetaGet).not.toHaveBeenCalled();
    expect(screen.queryByText('Page 1 of 2')).not.toBeInTheDocument();
  });
});
