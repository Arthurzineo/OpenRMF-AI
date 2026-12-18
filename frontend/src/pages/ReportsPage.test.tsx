import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin } from '../lib/rbac';
import { ApiError } from '../lib/apiClient';
import { renderWithProviders } from '../test/renderWithProviders';
import { ReportsPage } from './ReportsPage';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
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
      withMeta: {
        ...actual.apiClient.withMeta,
        get: apiClientMocks.withMetaGet,
      },
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const report = {
  id: '11111111-1111-1111-1111-111111111111',
  type: 'risk_register',
  name: 'Risk register May',
  generated_at: '2026-05-20T10:00:00Z',
};

describe('ReportsPage', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
    vi.unstubAllGlobals();
  });

  it('loads generated reports', async () => {
    mockAuthenticatedRole(RoleAdmin, [report]);

    renderWithProviders(<ReportsPage />, { initialEntries: ['/reports'] });

    expect(await screen.findByText('Risk register May')).toBeInTheDocument();
    expect(
      screen.getByText('Risk register May').closest('tr'),
    ).toHaveTextContent('Risk register');
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      '/reports?page=1&page_size=20',
    );
  });

  it('generates a risk register and opens the markdown preview', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    apiClientMocks.post.mockResolvedValueOnce({
      id: report.id,
      type: report.type,
      title: 'Fresh risk register',
      created_at: report.generated_at,
    });

    renderWithProviders(<ReportsPage />, { initialEntries: ['/reports'] });

    fireEvent.click(
      await screen.findByRole('button', { name: /generate report/i }),
    );
    const drawer = screen.getByRole('complementary', {
      name: /generate report/i,
    });
    fireEvent.change(within(drawer).getByLabelText('Type'), {
      target: { value: 'risk_register' },
    });
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Fresh risk register' },
    });
    mockMarkdownFetch('# Fresh risk register\n\n- Risk one');
    fireEvent.click(within(drawer).getByRole('button', { name: 'Generate' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/reports/generate', {
        type: 'risk_register',
        title: 'Fresh risk register',
        filters: {},
      });
    });
    const previewItem = await within(
      screen.getByLabelText('Report preview'),
    ).findByText('Risk one');
    expect(previewItem.textContent).toBe('Risk one');
    expect(globalThis.fetch).toHaveBeenCalledWith(
      'http://localhost:8080/api/v1/reports/11111111-1111-1111-1111-111111111111/export/markdown',
      expect.objectContaining({
        headers: expect.any(Headers),
      }),
    );
  });

  it('validates ai_project project_id locally before posting', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    mockMarkdownFetch('# Unused');

    renderWithProviders(<ReportsPage />, { initialEntries: ['/reports'] });

    fireEvent.click(
      await screen.findByRole('button', { name: /generate report/i }),
    );
    const drawer = screen.getByRole('complementary', {
      name: /generate report/i,
    });
    fireEvent.change(within(drawer).getByLabelText('Type'), {
      target: { value: 'ai_project' },
    });
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'AI report' },
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Generate' }));

    await waitFor(() => {
      expect(
        screen.getByText('Project ID is required for AI project reports.'),
      ).toBeInTheDocument();
    });
    expect(apiClientMocks.post).not.toHaveBeenCalled();
  });

  it('shows an incomplete treatment report error without discarding the form', async () => {
    mockAuthenticatedRole(RoleAdmin, []);
    apiClientMocks.post.mockRejectedValueOnce(
      new ApiError({
        code: 'CONFLICT',
        message:
          'report completeness could not be guaranteed; reduce the source dataset or retry',
        status: 409,
      }),
    );

    renderWithProviders(<ReportsPage />, { initialEntries: ['/reports'] });
    fireEvent.click(
      await screen.findByRole('button', { name: /generate report/i }),
    );
    const drawer = screen.getByRole('complementary', {
      name: /generate report/i,
    });
    fireEvent.change(within(drawer).getByLabelText('Type'), {
      target: { value: 'risk_treatment_plan' },
    });
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Treatment export' },
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Generate' }));

    expect(
      await screen.findByText(/reduce the source dataset or retry/i),
    ).toBeInTheDocument();
    expect(within(drawer).getByLabelText('Title')).toHaveValue(
      'Treatment export',
    );
    expect(within(drawer).getByLabelText('Type')).toHaveValue(
      'risk_treatment_plan',
    );
    expect(apiClientMocks.post).toHaveBeenCalledWith('/reports/generate', {
      type: 'risk_treatment_plan',
      title: 'Treatment export',
      filters: {},
    });
  });
});

function mockAuthenticatedRole(role: string, reports: unknown[]) {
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
    if (path.startsWith('/reports')) {
      return Promise.resolve({
        data: reports,
        meta: { page: 1, page_size: 20, total: reports.length, total_pages: 1 },
      });
    }

    return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
  });
}

function mockMarkdownFetch(markdown: string) {
  vi.stubGlobal(
    'fetch',
    vi.fn(() =>
      Promise.resolve(
        new Response(markdown, {
          status: 200,
          headers: { 'Content-Type': 'text/markdown; charset=utf-8' },
        }),
      ),
    ),
  );
}
