import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { RiskDetail } from './RiskDetail';

const apiClientMocks = vi.hoisted(() => ({
  delete: vi.fn(),
  get: vi.fn(),
  post: vi.fn(),
  put: vi.fn(),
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

const riskId = '11111111-1111-1111-1111-111111111111';

const risk = {
  id: riskId,
  project_id: '22222222-2222-2222-2222-222222222222',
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
  status: 'measured',
  treatment_decision: 'mitigate',
  created_at: '2026-05-01T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const measurement = {
  id: '44444444-4444-4444-4444-444444444444',
  risk_id: riskId,
  inherent_impact: 5,
  inherent_probability: 4,
  inherent_score: 20,
  residual_impact: 3,
  residual_probability: 4,
  residual_score: 12,
  confidence_level: 'high',
  detectability: 'medium',
  existing_controls: 'Instructor review',
  notes: 'Initial measurement',
  measured_by: '55555555-5555-5555-5555-555555555555',
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const action = {
  id: '66666666-6666-6666-6666-666666666666',
  risk_id: riskId,
  profile_item_id: null,
  title: 'Add prompt filtering',
  description: 'Block sensitive prompts before execution',
  treatment_decision: 'mitigate',
  owner_user_id: '77777777-7777-7777-7777-777777777777',
  due_date: '2026-06-01',
  priority: 'high',
  status: 'plan_defined',
  expected_evidence: 'Filter logs',
  residual_risk_notes: null,
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const orgMembers = [
  {
    user_id: '33333333-3333-3333-3333-333333333333',
    name: 'Clara Risk',
    email: 'clara@example.test',
    role: RoleAdmin,
  },
  {
    user_id: '77777777-7777-7777-7777-777777777777',
    name: 'Pat Action',
    email: 'pat@example.test',
    role: RoleAdmin,
  },
];

describe('RiskDetail', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads the risk, measurements and risk-scoped actions', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAdmin);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [action] });

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id" element={<RiskDetail />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}`] },
    );

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    expect(screen.getByText('20 - Critical')).toHaveClass('bdg', 'crit');
    expect(screen.getByText('Prompt injection')).toBeInTheDocument();
    expect(screen.getByText('Data exposure')).toBeInTheDocument();

    const measurements = screen.getByRole('region', { name: 'Measurements' });
    expect(within(measurements).getByText('12')).toBeInTheDocument();
    expect(within(measurements).getByText('(3 x 4)')).toBeInTheDocument();

    const actions = screen.getByRole('region', { name: 'Management actions' });
    expect(
      within(actions).getByText('Add prompt filtering'),
    ).toBeInTheDocument();
    expect(await within(actions).findByText('Pat Action')).toBeInTheDocument();
    expect(await screen.findByText('Clara Risk')).toBeInTheDocument();
    expect(
      screen.getByRole('link', { name: /new measurement/i }),
    ).toHaveAttribute('href', `/risks/${riskId}/measure`);
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      `/risks/${riskId}/actions?page=1&page_size=100`,
    );
  });

  it('creates a management action from the risk detail and refetches linked actions', async () => {
    mockAuthenticatedRole(RoleAdmin);
    let actions = [] as (typeof action)[];
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAdmin);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockImplementation((path: string) => {
      if (path === `/risks/${riskId}/actions?page=1&page_size=100`) {
        return Promise.resolve({ data: actions });
      }

      return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
    });
    apiClientMocks.post.mockImplementation((path: string, body: unknown) => {
      if (path === '/management/actions/') {
        actions = [{ ...action, title: 'Add prompt filtering', status: 'new' }];
        return Promise.resolve(actions[0]);
      }

      return Promise.reject(
        new Error(`unexpected POST ${path} ${JSON.stringify(body)}`),
      );
    });

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id" element={<RiskDetail />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}`] },
    );

    fireEvent.click(
      await screen.findByRole('button', { name: 'New treatment action' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'New treatment action' });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Add prompt filtering' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create action' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/management/actions/',
        expect.objectContaining({
          risk_id: riskId,
          title: 'Add prompt filtering',
          status: 'new',
        }),
      );
    });
    await waitFor(() => {
      expect(
        apiClientMocks.withMetaGet.mock.calls.length,
      ).toBeGreaterThanOrEqual(2);
    });
    expect(await screen.findByText('Add prompt filtering')).toBeInTheDocument();
  });

  it('edits a linked management action from the risk detail table', async () => {
    mockAuthenticatedRole(RoleAdmin);
    let actions = [action] as (typeof action)[];
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAdmin);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockImplementation((path: string) => {
      if (path === `/risks/${riskId}/actions?page=1&page_size=100`) {
        return Promise.resolve({ data: actions });
      }

      return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
    });
    apiClientMocks.put.mockImplementation((path: string, body: unknown) => {
      if (path === `/management/actions/${action.id}`) {
        actions = [{ ...action, ...(body as Partial<typeof action>) }];
        return Promise.resolve(actions[0]);
      }

      return Promise.reject(new Error(`unexpected PUT ${path}`));
    });

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id" element={<RiskDetail />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}`] },
    );

    const actionsRegion = await screen.findByRole('region', {
      name: 'Management actions',
    });
    fireEvent.click(
      within(actionsRegion).getByRole('button', {
        name: /edit add prompt filtering/i,
      }),
    );

    const dialog = screen.getByRole('dialog', {
      name: 'Edit treatment action',
    });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Updated prompt filtering' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/management/actions/${action.id}`,
        expect.objectContaining({
          risk_id: riskId,
          title: 'Updated prompt filtering',
        }),
      );
    });
    await waitFor(() => {
      expect(
        apiClientMocks.withMetaGet.mock.calls.length,
      ).toBeGreaterThanOrEqual(2);
    });
  });

  it('edits the risk and updates the detail header', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAdmin);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [action] });
    apiClientMocks.put.mockResolvedValueOnce({
      ...risk,
      title: 'Updated prompt leakage',
      status: 'in_treatment',
    });

    renderRiskDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Edit risk' }));
    const dialog = screen.getByRole('dialog', { name: 'Edit risk' });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Updated prompt leakage' },
    });
    fireEvent.change(within(dialog).getByLabelText('Status'), {
      target: { value: 'in_treatment' },
    });
    fireEvent.click(within(dialog).getByRole('button', { name: 'Save risk' }));

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/risks/${riskId}`,
        expect.objectContaining({
          title: 'Updated prompt leakage',
          status: 'in_treatment',
          project_id: risk.project_id,
          owner_user_id: risk.owner_user_id,
        }),
      );
    });
    expect(
      await screen.findByRole('heading', { name: 'Updated prompt leakage' }),
    ).toBeInTheDocument();
  });

  it('deletes the risk and navigates back to the risk register', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAdmin);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [action] });
    apiClientMocks.delete.mockResolvedValueOnce(null);
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);

    const rendered = renderRiskDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Delete risk' }));

    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining(
        'permanently deletes 1 measurement and 1 treatment action',
      ),
    );
    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('disappear from Kanban'),
    );
    await waitFor(() => {
      expect(apiClientMocks.delete).toHaveBeenCalledWith(`/risks/${riskId}`);
    });
    await waitFor(() => {
      expect(rendered.location?.pathname).toBe('/risks');
    });
  });

  it('does not show the treatment action button for auditors', async () => {
    mockAuthenticatedRole(RoleAuditor);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') {
        return authMe(RoleAuditor);
      }
      if (path === `/risks/${riskId}`) {
        return Promise.resolve(risk);
      }
      if (path === `/risks/${riskId}/measurements/`) {
        return Promise.resolve([measurement]);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }
      if (path === `/evidences/related/risk/${riskId}`) {
        return Promise.resolve([]);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [action] });

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id" element={<RiskDetail />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}`] },
    );

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'New treatment action' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /edit add prompt filtering/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Edit risk' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Delete risk' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /Delete measurement/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('link', { name: /Edit measurement/i }),
    ).not.toBeInTheDocument();
  });

  it('offers edit and confirmed deletion for measurements and reloads the risk score', async () => {
    mockAuthenticatedRole(RoleAdmin);
    let deleted = false;
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') return authMe(RoleAdmin);
      if (path === `/risks/${riskId}`)
        return Promise.resolve(
          deleted
            ? {
                ...risk,
                impact: null,
                probability: null,
                severity: null,
                severity_label: '',
              }
            : risk,
        );
      if (path === `/risks/${riskId}/measurements/`)
        return Promise.resolve(deleted ? [] : [measurement]);
      if (path === '/organization/assignees')
        return Promise.resolve(orgMembers);
      if (path === `/evidences/related/risk/${riskId}`)
        return Promise.resolve([]);
      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [] });
    apiClientMocks.delete.mockImplementation(async (path: string) => {
      if (path !== `/measurements/${measurement.id}`)
        throw new Error('unexpected DELETE');
      deleted = true;
    });
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);
    renderRiskDetail();

    const measurements = await screen.findByRole('region', {
      name: 'Measurements',
    });
    expect(
      within(measurements).getByRole('link', { name: /Edit measurement/i }),
    ).toHaveAttribute(
      'href',
      `/risks/${riskId}/measure?measurement_id=${measurement.id}`,
    );
    fireEvent.click(
      within(measurements).getByRole('button', { name: /Delete measurement/i }),
    );
    expect(confirmSpy).toHaveBeenCalledWith(expect.stringContaining('score'));
    await waitFor(() =>
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        `/measurements/${measurement.id}`,
      ),
    );
    expect(
      await screen.findByText('No measurements recorded for this risk.'),
    ).toBeInTheDocument();
    expect(screen.getByText('Not measured')).toBeInTheDocument();
    confirmSpy.mockRestore();
  });

  it('keeps a measurement when its deletion confirmation is cancelled', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') return authMe(RoleAdmin);
      if (path === `/risks/${riskId}`) return Promise.resolve(risk);
      if (path === `/risks/${riskId}/measurements/`)
        return Promise.resolve([measurement]);
      if (path === '/organization/assignees')
        return Promise.resolve(orgMembers);
      if (path === `/evidences/related/risk/${riskId}`)
        return Promise.resolve([]);
      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.withMetaGet.mockResolvedValue({ data: [] });
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(false);
    renderRiskDetail();
    const measurements = await screen.findByRole('region', {
      name: 'Measurements',
    });
    fireEvent.click(
      within(measurements).getByRole('button', { name: /Delete measurement/i }),
    );
    expect(apiClientMocks.delete).not.toHaveBeenCalled();
    expect(within(measurements).getByText('12')).toBeInTheDocument();
    confirmSpy.mockRestore();
  });
});

function renderRiskDetail() {
  return renderWithProviders(
    <Routes>
      <Route path="/risks/:id" element={<RiskDetail />} />
      <Route path="/risks" element={<div>Risk register</div>} />
    </Routes>,
    { initialEntries: [`/risks/${riskId}`] },
  );
}

function mockAuthenticatedRole(role: string) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return authMe(role);
    }
    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }
    if (path === `/evidences/related/risk/${riskId}`) {
      return Promise.resolve([]);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}

function authMe(role: string) {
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
