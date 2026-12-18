import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { RiskRegister } from './RiskRegister';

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

const risk = {
  id: '11111111-1111-1111-1111-111111111111',
  organization_id: 'org-1',
  project_id: '22222222-2222-2222-2222-222222222222',
  map_assessment_id: null,
  title: 'Prompt leakage',
  description: 'Personal data can leak through prompts',
  source: 'map',
  category: 'privacy',
  cause: 'Prompt injection',
  consequence: 'Data exposure',
  impact: 5,
  probability: 4,
  severity: 20,
  severity_label: 'critical',
  owner_user_id: '33333333-3333-3333-3333-333333333333',
  status: 'under_review',
  treatment_decision: 'mitigate',
  created_at: '2026-05-01T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const firstPageMeta = {
  page: 1,
  page_size: 10,
  total: 1,
  total_pages: 1,
};

const orgMembers = [
  {
    user_id: '33333333-3333-3333-3333-333333333333',
    name: 'Rita Risk',
    email: 'rita@example.test',
    role: RoleAdmin,
  },
];

const projects = [
  {
    id: '22222222-2222-2222-2222-222222222222',
    name: 'Academic Support Chatbot',
  },
];

describe('RiskRegister', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads risks and colors severity from severity_label', async () => {
    mockAuthenticatedRole(RoleAdmin);
    mockRiskRegisterList([risk], firstPageMeta);

    renderWithProviders(<RiskRegister />, { initialEntries: ['/risks'] });

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    const row = screen.getByText('Prompt leakage').closest('tr');
    expect(row).not.toBeNull();
    expect(
      within(row as HTMLElement).getByText('Academic Support Chatbot'),
    ).toBeInTheDocument();
    expect(within(row as HTMLElement).getByText('20 - Critical')).toHaveClass(
      'bdg',
      'crit',
    );
    expect(
      screen.getByRole('link', {
        name: 'View risk appetite policy in governance',
      }),
    ).toHaveAttribute('href', '/governance?type=risk_appetite');
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      '/risks?page=1&page_size=10',
    );
  });

  it('applies composed filters by recomposing the GET query string', async () => {
    mockAuthenticatedRole(RoleAdmin);
    mockRiskRegisterList([risk], firstPageMeta);

    renderWithProviders(<RiskRegister />, { initialEntries: ['/risks'] });

    await screen.findByText('Prompt leakage');
    fireEvent.change(screen.getByLabelText('Severity'), {
      target: { value: 'critical' },
    });
    fireEvent.change(screen.getByLabelText('Status'), {
      target: { value: 'under_review' },
    });
    fireEvent.change(screen.getByLabelText('Category'), {
      target: { value: 'privacy' },
    });
    fireEvent.change(screen.getByLabelText('Project'), {
      target: { value: '22222222-2222-2222-2222-222222222222' },
    });
    fireEvent.change(screen.getByLabelText('Owner'), {
      target: { value: '33333333-3333-3333-3333-333333333333' },
    });

    await waitFor(() => {
      expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
        '/risks?page=1&page_size=10&severity=critical&status=under_review&category=privacy&project_id=22222222-2222-2222-2222-222222222222&owner_user_id=33333333-3333-3333-3333-333333333333',
      );
    });
  });

  it('creates a manual risk and navigates to its detail page', async () => {
    mockAuthenticatedRole(RoleAdmin);
    mockRiskRegisterList([], {
      page: 1,
      page_size: 10,
      total: 0,
      total_pages: 0,
    });
    apiClientMocks.post.mockResolvedValueOnce({ ...risk, source: 'manual' });

    const rendered = renderWithProviders(<RiskRegister />, {
      initialEntries: ['/risks'],
    });

    fireEvent.click(await screen.findByRole('button', { name: /new risk/i }));
    const modal = screen.getByRole('dialog', { name: /create risk/i });
    fireEvent.change(within(modal).getByLabelText('Title'), {
      target: { value: 'Prompt leakage' },
    });
    fireEvent.change(within(modal).getByLabelText('Category'), {
      target: { value: 'privacy' },
    });
    fireEvent.change(within(modal).getByLabelText('Status'), {
      target: { value: 'under_review' },
    });
    fireEvent.change(within(modal).getByLabelText('Impact'), {
      target: { value: '5' },
    });
    fireEvent.change(within(modal).getByLabelText('Probability'), {
      target: { value: '4' },
    });
    fireEvent.change(within(modal).getByLabelText('Project'), {
      target: { value: '22222222-2222-2222-2222-222222222222' },
    });
    fireEvent.change(within(modal).getByLabelText('Owner'), {
      target: { value: '33333333-3333-3333-3333-333333333333' },
    });
    fireEvent.change(within(modal).getByLabelText('Treatment decision'), {
      target: { value: 'mitigate' },
    });
    fireEvent.change(within(modal).getByLabelText('Description'), {
      target: { value: 'Personal data can leak through prompts' },
    });
    fireEvent.change(within(modal).getByLabelText('Cause'), {
      target: { value: 'Prompt injection' },
    });
    fireEvent.change(within(modal).getByLabelText('Consequence'), {
      target: { value: 'Data exposure' },
    });
    fireEvent.click(within(modal).getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/risks', {
        project_id: '22222222-2222-2222-2222-222222222222',
        title: 'Prompt leakage',
        description: 'Personal data can leak through prompts',
        source: 'manual',
        category: 'privacy',
        cause: 'Prompt injection',
        consequence: 'Data exposure',
        impact: 5,
        probability: 4,
        owner_user_id: '33333333-3333-3333-3333-333333333333',
        status: 'under_review',
        treatment_decision: 'mitigate',
      });
    });
    await waitFor(() => {
      expect(rendered.location?.pathname).toBe(
        '/risks/11111111-1111-1111-1111-111111111111',
      );
    });
  });

  it('does not show create risk action for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor);
    mockRiskRegisterList([risk], firstPageMeta);

    renderWithProviders(<RiskRegister />, { initialEntries: ['/risks'] });

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /new risk/i }),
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

    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}

function mockRiskRegisterList(
  data: (typeof risk)[],
  meta: typeof firstPageMeta,
) {
  apiClientMocks.withMetaGet.mockImplementation((path: string) => {
    if (path === '/projects?page_size=100') {
      return Promise.resolve({
        data: projects,
        meta: { total: projects.length },
      });
    }

    if (path.startsWith('/risks?')) {
      return Promise.resolve({ data, meta });
    }

    return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
  });
}
