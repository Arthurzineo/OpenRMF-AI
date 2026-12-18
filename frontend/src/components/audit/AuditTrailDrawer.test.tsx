import { render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../../lib/apiClient';
import { AuditTrailDrawer } from './AuditTrailDrawer';

const apiClientMocks = vi.hoisted(() => ({
  withMetaGet: vi.fn(),
}));

vi.mock('../../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      withMeta: {
        ...actual.apiClient.withMeta,
        get: apiClientMocks.withMetaGet,
      },
    },
  };
});

const baseProps = {
  entityType: 'risk',
  entityId: '11111111-1111-1111-1111-111111111111',
  open: true,
  onClose: vi.fn(),
  title: 'History - Prompt leakage',
};

describe('AuditTrailDrawer', () => {
  beforeEach(() => {
    apiClientMocks.withMetaGet.mockReset();
    baseProps.onClose.mockReset();
  });

  it('renders audit entries with a visual diff', async () => {
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [
        {
          id: 'log-1',
          action: 'impact_probability_changed',
          entityType: 'risk',
          entityId: baseProps.entityId,
          userId: 'user-1',
          userName: 'Jane Doe',
          oldValue: { impact: 3, probability: 2, title: 'Prompt leakage' },
          newValue: { impact: 4, probability: 2, title: 'Prompt leakage' },
          createdAt: '2026-05-20T12:00:00Z',
        },
      ],
      meta: { page: 1, page_size: 100, total: 1, total_pages: 1 },
    });

    render(<AuditTrailDrawer {...baseProps} />);

    const drawer = screen.getByRole('dialog', {
      name: 'History - Prompt leakage',
    });
    await within(drawer).findByText('impact');
    expect(
      within(drawer).getAllByText('impact probability changed'),
    ).toHaveLength(2);
    expect(within(drawer).getAllByText('Jane Doe')).toHaveLength(2);
    expect(within(drawer).getByText('impact')).toBeInTheDocument();
    expect(within(drawer).getByText('3')).toBeInTheDocument();
    expect(within(drawer).getByText('4')).toBeInTheDocument();
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      '/audit/logs?entity_type=risk&entity_id=11111111-1111-1111-1111-111111111111&page=1&page_size=100',
    );
  });

  it('renders the empty state when no logs are returned', async () => {
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [],
      meta: { page: 1, page_size: 100, total: 0, total_pages: 0 },
    });

    render(<AuditTrailDrawer {...baseProps} />);

    expect(await screen.findByText('No history')).toBeInTheDocument();
  });

  it('shows a friendly restricted-access warning for 403 responses', async () => {
    apiClientMocks.withMetaGet.mockRejectedValue(
      new ApiError({
        code: 'FORBIDDEN',
        message: 'forbidden',
        status: 403,
      }),
    );

    render(<AuditTrailDrawer {...baseProps} />);

    await waitFor(() => {
      expect(screen.getByText('Acesso restrito')).toBeInTheDocument();
    });
    expect(screen.getByText(/audit permission/i)).toBeInTheDocument();
  });
});
