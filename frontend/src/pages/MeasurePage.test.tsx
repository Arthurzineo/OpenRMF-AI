import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { MeasurePage } from './MeasurePage';

const apiClientMocks = vi.hoisted(() => ({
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
  title: 'Prompt leakage',
  description: 'Personal data can leak through prompts',
  category: 'privacy',
  cause: 'Prompt injection',
  consequence: 'Data exposure',
  impact: 5,
  probability: 4,
  severity: 20,
  severity_label: 'critical',
  owner_user_id: '33333333-3333-3333-3333-333333333333',
  status: 'measured',
};

describe('MeasurePage', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('recalculates the live score label when sliders change', async () => {
    mockAuthenticatedRole(RoleAdmin);

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id/measure" element={<MeasurePage />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}/measure`] },
    );

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    expect(
      screen.getByText(/not a TEVV or model validation result/i),
    ).toBeInTheDocument();
    expect(screen.getAllByText('Medium').length).toBeGreaterThan(0);

    fireEvent.change(screen.getByLabelText(/Residual impact/i), {
      target: { value: '5' },
    });
    fireEvent.change(screen.getByLabelText(/Residual probability/i), {
      target: { value: '5' },
    });

    const liveScore = screen.getByRole('complementary', { name: 'Live score' });
    expect(within(liveScore).getAllByText('25').length).toBeGreaterThan(0);
    expect(within(liveScore).getAllByText('Critical').length).toBeGreaterThan(
      0,
    );
  });

  it('submits the measurement payload and navigates back to risk detail', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.post.mockResolvedValue({
      id: '44444444-4444-4444-4444-444444444444',
      risk_id: riskId,
    });

    const rendered = renderWithProviders(
      <Routes>
        <Route path="/risks/:id/measure" element={<MeasurePage />} />
        <Route path="/risks/:id" element={<div>Risk detail route</div>} />
      </Routes>,
      {
        initialEntries: [`/risks/${riskId}/measure`],
      },
    );

    expect(await screen.findByText('Prompt leakage')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText(/Inherent impact/i), {
      target: { value: '4' },
    });
    fireEvent.change(screen.getByLabelText(/Inherent probability/i), {
      target: { value: '5' },
    });
    fireEvent.change(screen.getByLabelText(/Residual impact/i), {
      target: { value: '3' },
    });
    fireEvent.change(screen.getByLabelText(/Residual probability/i), {
      target: { value: '4' },
    });
    fireEvent.change(screen.getByLabelText('Confidence level'), {
      target: { value: 'high' },
    });
    fireEvent.change(screen.getByLabelText('Detectability'), {
      target: { value: 'low' },
    });
    fireEvent.change(screen.getByLabelText('Existing controls'), {
      target: { value: 'Instructor review' },
    });
    fireEvent.change(screen.getByLabelText('Notes'), {
      target: { value: 'Initial measurement' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save measurement' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/risks/${riskId}/measurements/`,
        {
          inherent_impact: 4,
          inherent_probability: 5,
          residual_impact: 3,
          residual_probability: 4,
          confidence_level: 'high',
          detectability: 'low',
          existing_controls: 'Instructor review',
          notes: 'Initial measurement',
        },
      );
    });
    await waitFor(() => {
      expect(rendered.location?.pathname).toBe(`/risks/${riskId}`);
    });
  });

  it('blocks auditors from accessing the create measurement form', async () => {
    mockAuthenticatedRole(RoleAuditor);

    renderWithProviders(
      <Routes>
        <Route path="/risks/:id/measure" element={<MeasurePage />} />
      </Routes>,
      { initialEntries: [`/risks/${riskId}/measure`] },
    );

    expect(
      await screen.findByText(/not available for your role/i),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Save measurement' }),
    ).not.toBeInTheDocument();
  });

  it('loads an existing measurement and updates it rather than creating another', async () => {
    mockAuthenticatedRole(RoleAdmin);
    const measurementId = '44444444-4444-4444-4444-444444444444';
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') return authMe(RoleAdmin);
      if (path === `/risks/${riskId}`) return Promise.resolve(risk);
      if (path === `/measurements/${measurementId}`)
        return Promise.resolve({
          id: measurementId,
          risk_id: riskId,
          inherent_impact: 4,
          inherent_probability: 5,
          residual_impact: 2,
          residual_probability: 3,
          confidence_level: 'high',
          detectability: 'low',
          existing_controls: 'Human review',
          notes: 'Original',
        });
      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.put.mockResolvedValue({
      id: measurementId,
      risk_id: riskId,
    });
    const rendered = renderWithProviders(
      <Routes>
        <Route path="/risks/:id/measure" element={<MeasurePage />} />
        <Route path="/risks/:id" element={<div>Risk detail route</div>} />
      </Routes>,
      {
        initialEntries: [
          `/risks/${riskId}/measure?measurement_id=${measurementId}`,
        ],
      },
    );

    expect(
      await screen.findByRole('heading', { name: 'Edit risk measurement' }),
    ).toBeInTheDocument();
    expect(screen.getByLabelText(/Inherent impact/i)).toHaveValue('4');
    fireEvent.change(screen.getByLabelText('Notes'), {
      target: { value: 'Rechecked' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save measurement' }));
    await waitFor(() =>
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/measurements/${measurementId}`,
        expect.objectContaining({
          inherent_impact: 4,
          inherent_probability: 5,
          notes: 'Rechecked',
        }),
      ),
    );
    expect(apiClientMocks.post).not.toHaveBeenCalled();
    await waitFor(() =>
      expect(rendered.location?.pathname).toBe(`/risks/${riskId}`),
    );
  });

  it('does not invent score inputs while editing an observation-only measurement', async () => {
    mockAuthenticatedRole(RoleAdmin);
    const measurementId = '55555555-5555-5555-5555-555555555555';
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/auth/me') return authMe(RoleAdmin);
      if (path === `/risks/${riskId}`) return Promise.resolve(risk);
      if (path === `/measurements/${measurementId}`)
        return Promise.resolve({
          id: measurementId,
          risk_id: riskId,
          inherent_impact: null,
          inherent_probability: null,
          residual_impact: null,
          residual_probability: null,
          confidence_level: null,
          detectability: null,
          existing_controls: null,
          notes: 'Observation',
        });
      return Promise.reject(new Error(`unexpected GET ${path}`));
    });
    apiClientMocks.put.mockResolvedValue({
      id: measurementId,
      risk_id: riskId,
    });
    renderWithProviders(
      <Routes>
        <Route path="/risks/:id/measure" element={<MeasurePage />} />
        <Route path="/risks/:id" element={<div>Risk detail route</div>} />
      </Routes>,
      {
        initialEntries: [
          `/risks/${riskId}/measure?measurement_id=${measurementId}`,
        ],
      },
    );
    expect(await screen.findByText('Not scored')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Notes'), {
      target: { value: 'Rechecked observation' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save measurement' }));
    await waitFor(() =>
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/measurements/${measurementId}`,
        expect.not.objectContaining({
          inherent_impact: expect.anything(),
          residual_impact: expect.anything(),
        }),
      ),
    );
  });
});

function authMe(role: string) {
  return Promise.resolve({
    user: { id: 'user-1', name: 'Jane Doe', email: 'jane@example.test' },
    organizations: [{ id: 'org-1', name: 'Acme RMF', role }],
  });
}

function mockAuthenticatedRole(role: string) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return authMe(role);
    }

    if (path === `/risks/${riskId}`) {
      return Promise.resolve(risk);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}
