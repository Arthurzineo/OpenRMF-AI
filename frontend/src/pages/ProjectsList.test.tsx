import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { ProjectsList } from './ProjectsList';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  delete: vi.fn(),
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
      delete: apiClientMocks.delete,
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

const project = {
  id: '11111111-1111-1111-1111-111111111111',
  organization_id: 'org-1',
  name: 'Academic Support Chatbot',
  description: 'Student support assistant',
  owner_user_id: '22222222-2222-2222-2222-222222222222',
  department: 'Education',
  ai_type: 'rag',
  model_name: 'Claude',
  provider: 'Anthropic',
  purpose: 'Support students',
  input_data: null,
  output_data: null,
  affected_users: null,
  environment: 'production',
  status: 'in_production',
  criticality: 'high',
  created_at: '2026-05-01T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const firstPageMeta = {
  page: 1,
  page_size: 10,
  total: 11,
  total_pages: 2,
};

const orgMembers = [
  {
    user_id: '22222222-2222-2222-2222-222222222222',
    name: 'Ana Owner',
    email: 'ana@example.test',
    role: RoleAdmin,
  },
];

describe('ProjectsList', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads projects with pagination meta', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });

    renderWithProviders(<ProjectsList />, { initialEntries: ['/projects'] });

    expect(
      await screen.findByText('Academic Support Chatbot'),
    ).toBeInTheDocument();
    expect(screen.getByText('Student support assistant')).toBeInTheDocument();
    expect(screen.getByText('Page 1 of 2 · 11 projects')).toBeInTheDocument();
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      '/projects?page=1&page_size=10',
    );
  });

  it('applies filters by recomposing the GET query string', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });

    renderWithProviders(<ProjectsList />, { initialEntries: ['/projects'] });

    await screen.findByText('Academic Support Chatbot');
    fireEvent.change(screen.getByLabelText('Type'), {
      target: { value: 'rag' },
    });

    await waitFor(() => {
      expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
        '/projects?page=1&page_size=10&ai_type=rag',
      );
    });
  });

  it('filters inventory by environment and supplier', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });
    renderWithProviders(<ProjectsList />, { initialEntries: ['/projects'] });
    await screen.findByText('Academic Support Chatbot');
    fireEvent.change(
      screen.getByLabelText('Environment', {
        selector: '#projects-environment-filter',
      }),
      {
        target: { value: 'production' },
      },
    );
    fireEvent.change(screen.getByLabelText('Supplier'), {
      target: { value: 'Acme Cloud' },
    });
    await waitFor(() =>
      expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
        '/projects?page=1&page_size=10&environment=production&provider=Acme+Cloud',
      ),
    );
  });

  it('advances pagination using the backend meta', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });

    renderWithProviders(<ProjectsList />, { initialEntries: ['/projects'] });

    await screen.findByText('Academic Support Chatbot');
    fireEvent.click(screen.getByRole('button', { name: 'Next' }));

    await waitFor(() => {
      expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
        '/projects?page=2&page_size=10',
      );
    });
  });

  it('does not show the create project button for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });

    renderWithProviders(<ProjectsList />, { initialEntries: ['/projects'] });

    expect(
      await screen.findByText('Academic Support Chatbot'),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /new project/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /excluir/i }),
    ).not.toBeInTheDocument();
  });

  it('deletes a project from the row without navigating and refetches the list', async () => {
    mockAuthenticatedRole(RoleAdmin);
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [project],
      meta: firstPageMeta,
    });
    apiClientMocks.delete.mockResolvedValueOnce(null);

    const rendered = renderWithProviders(<ProjectsList />, {
      initialEntries: ['/projects'],
    });

    await screen.findByText('Academic Support Chatbot');
    const callsBeforeDelete = apiClientMocks.withMetaGet.mock.calls.length;
    fireEvent.click(screen.getByRole('button', { name: 'Delete' }));

    await waitFor(() => {
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        '/projects/11111111-1111-1111-1111-111111111111',
      );
    });
    await waitFor(() => {
      expect(apiClientMocks.withMetaGet.mock.calls.length).toBeGreaterThan(
        callsBeforeDelete,
      );
    });
    expect(rendered.location?.pathname).toBe('/projects');
  });

  it('creates a project and navigates to its detail page', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.withMetaGet.mockResolvedValue({
      data: [],
      meta: {
        page: 1,
        page_size: 10,
        total: 0,
        total_pages: 0,
      },
    });
    apiClientMocks.post.mockResolvedValueOnce(project);

    const rendered = renderWithProviders(<ProjectsList />, {
      initialEntries: ['/projects'],
    });

    fireEvent.click(
      await screen.findByRole('button', { name: /new project/i }),
    );
    const modal = screen.getByRole('dialog', { name: /create project/i });
    expect(
      within(within(modal).getByLabelText('Status')).queryByRole('option', {
        name: 'Retired',
      }),
    ).not.toBeInTheDocument();
    fireEvent.change(within(modal).getByLabelText('Name'), {
      target: { value: 'Academic Support Chatbot' },
    });
    fireEvent.change(within(modal).getByLabelText('AI type'), {
      target: { value: 'rag' },
    });
    fireEvent.change(within(modal).getByLabelText('Status'), {
      target: { value: 'in_production' },
    });
    fireEvent.change(within(modal).getByLabelText('Criticality'), {
      target: { value: 'high' },
    });
    fireEvent.change(within(modal).getByLabelText('Owner'), {
      target: { value: '22222222-2222-2222-2222-222222222222' },
    });
    fireEvent.click(within(modal).getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/projects', {
        name: 'Academic Support Chatbot',
        description: null,
        owner_user_id: '22222222-2222-2222-2222-222222222222',
        department: null,
        ai_type: 'rag',
        model_name: null,
        provider: null,
        purpose: null,
        input_data: null,
        output_data: null,
        affected_users: null,
        environment: null,
        status: 'in_production',
        criticality: 'high',
      });
    });
    await waitFor(() => {
      expect(rendered.location?.pathname).toBe(
        '/projects/11111111-1111-1111-1111-111111111111',
      );
    });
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

    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}
