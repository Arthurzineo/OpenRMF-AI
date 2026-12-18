import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor, RoleRiskAnalyst } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { EvidenceCenter } from './EvidenceCenter';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
  delete: vi.fn(),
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
      delete: apiClientMocks.delete,
      withMeta: {
        ...actual.apiClient.withMeta,
        get: apiClientMocks.withMetaGet,
      },
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const fileEvidence = {
  id: 'ev-1111',
  organization_id: 'org-1',
  related_entity_type: 'risk',
  related_entity_id: 'risk-aaaaaaaa',
  evidence_type: 'document',
  file_name: 'policy.pdf',
  mime_type: 'application/pdf',
  file_size_bytes: 1024,
  url: null,
  description: 'Signed policy',
  review_status: 'pending',
  uploaded_by: 'user-1',
  reviewed_by: null,
  reviewed_at: null,
  created_at: '2026-02-01T00:00:00Z',
  updated_at: '2026-02-01T00:00:00Z',
};

describe('EvidenceCenter', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.delete.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads evidences and recomposes the query when filtering', async () => {
    mockAuthenticatedRole(RoleAdmin, [fileEvidence]);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    expect(await screen.findByText('policy.pdf')).toBeInTheDocument();
    expect(screen.getByText('policy.pdf').closest('tr')).toHaveTextContent(
      'pending',
    );

    const initialCall = apiClientMocks.withMetaGet.mock.calls.find((call) =>
      String(call[0]).startsWith('/evidences'),
    );
    expect(initialCall?.[0]).toContain('page=1');

    fireEvent.change(screen.getByLabelText('Review status'), {
      target: { value: 'approved' },
    });

    await waitFor(() => {
      const filtered = apiClientMocks.withMetaGet.mock.calls.find((call) =>
        String(call[0]).includes('review_status=approved'),
      );
      expect(filtered).toBeTruthy();
    });
  });

  it('lets reviewers delete evidence after confirmation but keeps analysts read-only for deletion', async () => {
    mockAuthenticatedRole(RoleAdmin, [fileEvidence]);
    apiClientMocks.delete.mockResolvedValueOnce(null);
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);
    const view = renderWithProviders(<EvidenceCenter />, {
      initialEntries: ['/evidence'],
    });

    fireEvent.click(
      await screen.findByRole('button', { name: 'Delete evidence' }),
    );
    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('policy.pdf'),
    );
    await waitFor(() =>
      expect(apiClientMocks.delete).toHaveBeenCalledWith('/evidences/ev-1111'),
    );

    view.unmount();
    mockAuthenticatedRole(RoleRiskAnalyst, [fileEvidence]);
    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });
    expect(await screen.findByText('policy.pdf')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Delete evidence' }),
    ).not.toBeInTheDocument();
  });

  it('shows the related entity name and falls back to its id when absent', async () => {
    mockAuthenticatedRole(RoleAdmin, [
      {
        ...fileEvidence,
        related_entity_type: 'governance_item',
        related_entity_id: 'governance-123456',
        related_entity_name: 'AI risk appetite policy',
      },
      {
        ...fileEvidence,
        id: 'ev-2222',
        file_name: 'fallback.pdf',
        related_entity_type: 'risk',
        related_entity_id: 'risk-aaaaaaaa',
        related_entity_name: null,
      },
    ]);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    const namedRow = (
      await screen.findByText(/AI risk appetite policy/)
    ).closest('tr');
    expect(namedRow).toHaveTextContent(
      'Governance item - AI risk appetite policy',
    );
    expect(namedRow).not.toHaveTextContent('governance-123456');

    const fallbackRow = screen.getByText('fallback.pdf').closest('tr');
    expect(fallbackRow).toHaveTextContent('Risk risk-aaa');
  });

  it('uploads a file via multipart POST', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    apiClientMocks.post.mockResolvedValueOnce(fileEvidence);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    fireEvent.click(
      await screen.findByRole('button', { name: /attach evidence/i }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /attach evidence/i,
    });
    // profile_item uses a raw UUID input (no list picker)
    fireEvent.change(within(drawer).getByLabelText('Related entity type'), {
      target: { value: 'profile_item' },
    });
    fireEvent.change(within(drawer).getByLabelText('Related entity'), {
      target: { value: 'pi-123' },
    });

    const file = new File(['pdf-bytes'], 'evidence.pdf', {
      type: 'application/pdf',
    });
    fireEvent.change(within(drawer).getByLabelText('Evidence file'), {
      target: { files: [file] },
    });

    fireEvent.click(within(drawer).getByRole('button', { name: 'Attach' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledTimes(1);
    });

    const [path, body] = apiClientMocks.post.mock.calls[0];
    expect(path).toBe('/evidences');
    expect(body).toBeInstanceOf(FormData);
    const form = body as FormData;
    expect(form.get('related_entity_type')).toBe('profile_item');
    expect(form.get('related_entity_id')).toBe('pi-123');
    expect(form.get('file')).toBeInstanceOf(File);
  });

  it('creates a URL-only evidence via JSON POST', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    apiClientMocks.post.mockResolvedValueOnce(fileEvidence);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    fireEvent.click(
      await screen.findByRole('button', { name: /attach evidence/i }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /attach evidence/i,
    });
    fireEvent.click(within(drawer).getByRole('tab', { name: 'URL' }));
    fireEvent.change(within(drawer).getByLabelText('Related entity type'), {
      target: { value: 'profile_item' },
    });
    fireEvent.change(within(drawer).getByLabelText('Related entity'), {
      target: { value: 'pi-9' },
    });
    fireEvent.change(within(drawer).getByLabelText('Name'), {
      target: { value: 'External report' },
    });
    fireEvent.change(within(drawer).getByLabelText('URL'), {
      target: { value: 'https://example.test/report' },
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Attach' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/evidences', {
        related_entity_type: 'profile_item',
        related_entity_id: 'pi-9',
        evidence_type: 'document',
        name: 'External report',
        description: null,
        url: 'https://example.test/report',
        valid_until: null,
      });
    });
  });

  it('approves a pending evidence with PUT (admin only)', async () => {
    mockAuthenticatedRole(RoleAdmin, [fileEvidence]);
    apiClientMocks.put.mockResolvedValueOnce({
      ...fileEvidence,
      review_status: 'approved',
    });

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    const row = (await screen.findByText('policy.pdf')).closest(
      'tr',
    ) as HTMLElement;
    fireEvent.click(within(row).getByRole('button', { name: 'Review' }));

    const drawer = screen.getByRole('complementary', {
      name: /review evidence/i,
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Approve' }));

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith('/evidences/ev-1111', {
        review_status: 'approved',
      });
    });
  });

  it('hides attach and review controls for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor, [fileEvidence]);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    expect(await screen.findByText('policy.pdf')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /attach evidence/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Review' }),
    ).not.toBeInTheDocument();
  });

  it('allows a risk analyst to attach evidence but not change its review state', async () => {
    mockAuthenticatedRole(RoleRiskAnalyst, [fileEvidence]);

    renderWithProviders(<EvidenceCenter />, { initialEntries: ['/evidence'] });

    expect(await screen.findByText('policy.pdf')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: /attach evidence/i }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Review' }),
    ).not.toBeInTheDocument();
  });
});

function mockAuthenticatedRole(role: string, evidences: unknown[]) {
  window.localStorage.setItem('openrmf.token', 'stored-token');

  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return Promise.resolve({
        user: { id: 'user-1', name: 'Jane Doe', email: 'jane@example.test' },
        organizations: [{ id: 'org-1', name: 'Acme RMF', role }],
      });
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });

  apiClientMocks.withMetaGet.mockImplementation((path: string) => {
    if (path.startsWith('/evidences')) {
      return Promise.resolve({
        data: evidences,
        meta: {
          page: 1,
          page_size: 20,
          total: evidences.length,
          total_pages: 1,
        },
      });
    }

    if (path.startsWith('/risks') || path.startsWith('/projects')) {
      return Promise.resolve({
        data: [],
        meta: { page: 1, page_size: 100, total: 0, total_pages: 0 },
      });
    }

    return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
  });
}
