import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../lib/apiClient';
import { RoleAdmin, RoleAuditor, RoleProjectOwner } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { ProjectDetail } from './ProjectDetail';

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

const projectId = '11111111-1111-1111-1111-111111111111';
const mapId = '22222222-2222-2222-2222-222222222222';
const riskId = '33333333-3333-3333-3333-333333333333';

const project = {
  id: projectId,
  organization_id: 'org-1',
  name: 'Academic Support Chatbot',
  description: 'Student support assistant',
  owner_user_id: '44444444-4444-4444-4444-444444444444',
  department: 'Education',
  ai_type: 'rag',
  model_name: 'Claude',
  provider: 'Anthropic',
  purpose: 'Support students',
  input_data: 'Questions and course context',
  output_data: 'Answers and citations',
  affected_users: 'Students',
  environment: 'production',
  status: 'in_production',
  criticality: 'high',
  created_at: '2026-05-01T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const mapAssessment = {
  id: mapId,
  organization_id: 'org-1',
  project_id: projectId,
  purpose: 'Assess academic chatbot risk',
  context_of_use: 'Used in student support flows',
  direct_users: 'Students',
  indirectly_affected_users: 'Instructors',
  internal_stakeholders: 'Education team',
  external_stakeholders: 'Students and vendor',
  input_data_description: 'Student prompts',
  output_data_description: 'Generated answers',
  personal_data: true,
  sensitive_data: false,
  external_dependencies: 'Anthropic API',
  vendors: 'Anthropic',
  integrations: 'Canvas',
  known_limitations: 'May hallucinate',
  misuse_scenarios: 'Prompt injection',
  potential_impacts: 'Incorrect academic guidance',
  human_oversight: 'Instructor review queue',
  documentation_status: 'Model card available',
  status: 'in_progress',
  created_at: '2026-05-10T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const generatedRisk = {
  id: riskId,
  organization_id: 'org-1',
  project_id: projectId,
  map_assessment_id: mapId,
  title: 'Personal data leakage through prompts',
  description: 'The system may expose personal data.',
  source: 'map',
  category: 'privacy',
  cause: 'Free text input',
  consequence: 'Exposure of personal data',
  impact: null,
  probability: null,
  severity: null,
  severity_label: '',
  owner_user_id: null,
  status: 'new',
  treatment_decision: null,
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const orgMembers = [
  {
    user_id: '44444444-4444-4444-4444-444444444444',
    name: 'Paula Owner',
    email: 'paula@example.test',
    role: RoleAdmin,
  },
];

describe('ProjectDetail', () => {
  beforeEach(() => {
    window.localStorage.clear();
    vi.restoreAllMocks();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.withMetaGet.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads the project detail from the API', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });

    renderProjectDetail();

    expect(
      await screen.findByRole('heading', { name: 'Academic Support Chatbot' }),
    ).toBeInTheDocument();
    expect(screen.getAllByText('RAG').length).toBeGreaterThan(0);
    expect(screen.getByText('High criticality')).toBeInTheDocument();
    expect(apiClientMocks.get).toHaveBeenCalledWith(`/projects/${projectId}`);
  });

  it('G09 does not present an in-production status as TEVV or go/no-go approval', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });

    renderProjectDetail();

    expect(
      await screen.findByRole('heading', { name: 'Academic Support Chatbot' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('note')).toHaveTextContent(
      'Project status does not verify TEVV or a go/no-go decision.',
    );
  });

  it('G09 qualifies administrative approval without asserting model validation', async () => {
    mockProjectDetail({
      map: mapAssessment,
      risks: [],
      projectStatus: 'approved',
    });
    renderProjectDetail();

    expect(
      await screen.findByRole('heading', { name: 'Academic Support Chatbot' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('note')).toHaveTextContent(
      'Project status does not verify TEVV or a go/no-go decision.',
    );
  });

  it('G02 creates a high-criticality supplier with a contingency plan', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });
    apiClientMocks.post.mockResolvedValueOnce({
      id: 'supplier-1',
      status: 'active',
    });
    renderProjectDetail();

    fireEvent.click(
      await screen.findByRole('button', { name: 'Add supplier' }),
    );
    const form = screen.getByRole('form', { name: 'Add supplier' });
    fireEvent.change(within(form).getByLabelText('Name'), {
      target: { value: 'Model API' },
    });
    fireEvent.change(within(form).getByLabelText('Component'), {
      target: { value: 'Foundation model' },
    });
    fireEvent.change(within(form).getByLabelText('Purpose'), {
      target: { value: 'Draft answers' },
    });
    fireEvent.change(within(form).getByLabelText('Data access'), {
      target: { value: 'personal' },
    });
    fireEvent.change(within(form).getByLabelText('Criticality'), {
      target: { value: 'high' },
    });
    fireEvent.change(within(form).getByLabelText('Contingency plan'), {
      target: { value: 'Manual triage' },
    });
    fireEvent.click(
      within(form).getByRole('button', { name: 'Save supplier' }),
    );

    await waitFor(() =>
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/projects/${projectId}/suppliers`,
        expect.objectContaining({
          name: 'Model API',
          data_access: 'personal',
          criticality: 'high',
          contingency_plan: 'Manual triage',
        }),
      ),
    );
  });

  it('G02 keeps supplier mutation controls hidden from a non-owner project owner', async () => {
    mockProjectDetail({
      map: mapAssessment,
      risks: [],
      role: RoleProjectOwner,
    });
    renderProjectDetail();

    expect(
      await screen.findByRole('heading', { name: 'Supplier inventory' }),
    ).toBeVisible();
    expect(
      screen.queryByRole('button', { name: 'Add supplier' }),
    ).not.toBeInTheDocument();
  });

  it('edits the project from the header and updates the detail', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });
    apiClientMocks.put.mockResolvedValueOnce({
      ...project,
      name: 'Updated Academic Support Chatbot',
      status: 'approved',
      environment: 'production',
      criticality: 'critical',
    });

    renderProjectDetail();

    fireEvent.click(
      await screen.findByRole('button', { name: 'Edit project' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Edit project' });
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'Updated Academic Support Chatbot' },
    });
    fireEvent.change(within(dialog).getByLabelText('Status'), {
      target: { value: 'approved' },
    });
    fireEvent.change(within(dialog).getByLabelText('Criticality'), {
      target: { value: 'critical' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save project' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/projects/${projectId}`,
        expect.objectContaining({
          name: 'Updated Academic Support Chatbot',
          status: 'approved',
          criticality: 'critical',
          owner_user_id: project.owner_user_id,
        }),
      );
    });
    expect(
      await screen.findByRole('heading', {
        name: 'Updated Academic Support Chatbot',
      }),
    ).toBeInTheDocument();
  });

  it('saves a retirement plan before explicit approval and execution', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });
    const planned = {
      ...project,
      retirement_communication_plan: 'Notify students',
      retirement_rollback_plan: 'Restore previous service',
      retirement_retention_plan: 'Retain records for 90 days',
    };
    apiClientMocks.put.mockResolvedValueOnce(planned);
    apiClientMocks.post
      .mockResolvedValueOnce({
        ...planned,
        retirement_approved_by: 'user-1',
        retirement_approved_at: '2026-05-21T12:00:00Z',
      })
      .mockResolvedValueOnce({
        ...planned,
        status: 'retired',
        retirement_approved_by: 'user-1',
        retirement_approved_at: '2026-05-21T12:00:00Z',
        retirement_executed_by: 'user-1',
        retirement_executed_at: '2026-05-22T12:00:00Z',
      });

    renderProjectDetail();
    fireEvent.click(
      await screen.findByRole('button', { name: 'Edit project' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Edit project' });
    expect(
      within(within(dialog).getByLabelText('Status')).queryByRole('option', {
        name: 'Retired',
      }),
    ).not.toBeInTheDocument();
    fireEvent.change(
      within(dialog).getByLabelText('Communication to affected users'),
      { target: { value: 'Notify students' } },
    );
    fireEvent.change(
      within(dialog).getByLabelText('Rollback or service continuity'),
      { target: { value: 'Restore previous service' } },
    );
    fireEvent.change(
      within(dialog).getByLabelText('Record and data retention'),
      { target: { value: 'Retain records for 90 days' } },
    );
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save project' }),
    );

    await waitFor(() =>
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/projects/${projectId}`,
        expect.objectContaining({
          status: 'in_production',
          retirement_communication_plan: 'Notify students',
          retirement_rollback_plan: 'Restore previous service',
          retirement_retention_plan: 'Retain records for 90 days',
        }),
      ),
    );
    expect(await screen.findByText('Notify students')).toBeInTheDocument();
    expect(screen.getByText('Restore previous service')).toBeInTheDocument();
    fireEvent.click(
      screen.getByRole('button', { name: 'Approve retirement plan' }),
    );
    await waitFor(() =>
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/projects/${projectId}/retirement/approve`,
      ),
    );
    fireEvent.click(
      await screen.findByRole('button', {
        name: 'Confirm retirement execution',
      }),
    );
    await waitFor(() =>
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/projects/${projectId}/retirement/execute`,
      ),
    );
    expect(await screen.findByText('Retired')).toBeInTheDocument();
  });

  it('does not offer retirement to a project owner', async () => {
    mockProjectDetail({
      map: mapAssessment,
      risks: [],
      role: RoleProjectOwner,
    });
    apiClientMocks.put.mockResolvedValueOnce({
      ...project,
      name: 'Owner edit',
    });
    renderProjectDetail();
    fireEvent.click(
      await screen.findByRole('button', { name: 'Edit project' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'Edit project' });
    await within(dialog).findByRole('option', { name: /Paula Owner/ });
    const status = within(dialog).getByLabelText('Status');
    expect(within(dialog).getByLabelText('Owner')).toBeDisabled();
    expect(
      within(status).queryByRole('option', { name: 'Retired' }),
    ).not.toBeInTheDocument();
    fireEvent.change(within(dialog).getByLabelText('Name'), {
      target: { value: 'Owner edit' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save project' }),
    );
    await waitFor(() =>
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/projects/${projectId}`,
        expect.objectContaining({
          name: 'Owner edit',
          owner_user_id: project.owner_user_id,
        }),
      ),
    );
  });

  it('shows the Map CTA when no assessment exists', async () => {
    mockProjectDetail({ map: null, risks: [] });

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));

    expect(
      screen.getByText('No active Map Assessment for this project.'),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Start Map Assessment' }),
    ).toBeInTheDocument();
  });

  it('prefills the long Map Assessment fields when an assessment exists', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));

    expect(screen.getByLabelText('Purpose')).toHaveValue(
      'Assess academic chatbot risk',
    );
    expect(screen.getByLabelText('Context of use')).toHaveValue(
      'Used in student support flows',
    );
    expect(screen.getByLabelText('Known limitations')).toHaveValue(
      'May hallucinate',
    );
    expect(screen.getByLabelText('Personal data')).toBeChecked();
  });

  it('saves an existing Map Assessment with PUT', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });
    apiClientMocks.put.mockResolvedValueOnce({
      ...mapAssessment,
      purpose: 'Updated Map purpose',
    });

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));
    fireEvent.change(screen.getByLabelText('Purpose'), {
      target: { value: 'Updated Map purpose' },
    });
    fireEvent.click(screen.getByRole('button', { name: 'Save Map' }));

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        `/map-assessments/${mapId}`,
        expect.objectContaining({
          purpose: 'Updated Map purpose',
          status: 'in_progress',
        }),
      );
    });
  });

  it('starts a missing Map Assessment with POST', async () => {
    mockProjectDetail({ map: null, risks: [] });
    apiClientMocks.post.mockResolvedValueOnce(mapAssessment);

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));
    fireEvent.click(
      screen.getByRole('button', { name: 'Start Map Assessment' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/projects/${projectId}/map`,
        expect.objectContaining({
          purpose: null,
          status: 'draft',
        }),
      );
    });
  });

  it('generates a risk from the Map and refreshes the Risks tab', async () => {
    let risks = [] as (typeof generatedRisk)[];
    mockProjectDetail({ map: mapAssessment, risks });
    apiClientMocks.post.mockImplementation((path: string) => {
      if (path === `/map-assessments/${mapId}/generate-risk`) {
        risks = [generatedRisk];
        return Promise.resolve(generatedRisk);
      }

      return Promise.reject(new Error(`unexpected POST ${path}`));
    });
    apiClientMocks.withMetaGet.mockImplementation((path: string) => {
      if (path === `/projects/${projectId}/risks?page=1&page_size=100`) {
        return Promise.resolve({ data: risks, meta: { total: risks.length } });
      }
      if (path === `/risks/${riskId}/actions?page=1&page_size=100`) {
        return Promise.resolve({ data: [], meta: { total: 0 } });
      }

      return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
    });

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));
    fireEvent.click(
      screen.getByRole('button', { name: 'Generate risk from this Map' }),
    );

    const drawer = screen.getByRole('dialog', {
      name: 'Generate risk from this Map',
    });
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Personal data leakage through prompts' },
    });
    fireEvent.change(within(drawer).getByLabelText('Description'), {
      target: { value: 'The system may expose personal data.' },
    });
    fireEvent.change(within(drawer).getByLabelText('Category'), {
      target: { value: 'privacy' },
    });
    fireEvent.change(within(drawer).getByLabelText('Cause'), {
      target: { value: 'Free text input' },
    });
    fireEvent.change(within(drawer).getByLabelText('Consequence'), {
      target: { value: 'Exposure of personal data' },
    });
    fireEvent.click(
      within(drawer).getByRole('button', { name: 'Create risk' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        `/map-assessments/${mapId}/generate-risk`,
        {
          title: 'Personal data leakage through prompts',
          description: 'The system may expose personal data.',
          category: 'privacy',
          cause: 'Free text input',
          consequence: 'Exposure of personal data',
        },
      );
    });
    expect(
      await screen.findByRole('link', { name: generatedRisk.title }),
    ).toHaveAttribute('href', '/risks/' + riskId);
    expect(screen.getByRole('button', { name: 'Risks' })).toHaveClass('act');
  });

  it('creates a manual risk from the project Risks tab with fixed project_id', async () => {
    let risks = [] as (typeof generatedRisk)[];
    const manualRisk = {
      ...generatedRisk,
      id: '55555555-5555-5555-5555-555555555555',
      map_assessment_id: mapId,
      title: 'Manual vendor lock-in risk',
      description: 'The project may depend on a single provider.',
      source: 'manual',
      cause: 'Provider-specific integration',
      consequence: 'Migration cost',
    };
    mockProjectDetail({ map: mapAssessment, risks });
    apiClientMocks.post.mockImplementation((path: string) => {
      if (path === '/risks') {
        risks = [manualRisk];
        return Promise.resolve(manualRisk);
      }

      return Promise.reject(new Error(`unexpected POST ${path}`));
    });
    apiClientMocks.withMetaGet.mockImplementation((path: string) => {
      if (path === `/projects/${projectId}/risks?page=1&page_size=100`) {
        return Promise.resolve({ data: risks, meta: { total: risks.length } });
      }
      if (path === `/risks/${manualRisk.id}/actions?page=1&page_size=100`) {
        return Promise.resolve({ data: [], meta: { total: 0 } });
      }

      return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
    });

    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Risks' }));
    fireEvent.click(screen.getByRole('button', { name: 'New risk' }));

    const drawer = screen.getByRole('dialog', { name: 'Create risk' });
    expect(within(drawer).getByLabelText('Project')).toHaveValue(project.name);
    expect(within(drawer).getByLabelText('Project')).toBeDisabled();
    fireEvent.change(within(drawer).getByLabelText('Title'), {
      target: { value: 'Manual vendor lock-in risk' },
    });
    fireEvent.change(within(drawer).getByLabelText('Category'), {
      target: { value: 'security' },
    });
    fireEvent.change(within(drawer).getByLabelText('Cause'), {
      target: { value: 'Provider-specific integration' },
    });
    fireEvent.change(within(drawer).getByLabelText('Consequence'), {
      target: { value: 'Migration cost' },
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Create' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/risks',
        expect.objectContaining({
          project_id: projectId,
          title: 'Manual vendor lock-in risk',
          source: 'manual',
          category: 'security',
        }),
      );
    });
    expect(
      await screen.findByText('Manual vendor lock-in risk'),
    ).toBeInTheDocument();
  });

  it('deletes the project from the header and navigates back to projects', async () => {
    mockProjectDetail({
      map: mapAssessment,
      risks: [],
      projectStatus: 'draft',
    });
    vi.spyOn(window, 'confirm').mockReturnValue(true);
    apiClientMocks.delete.mockResolvedValueOnce(null);

    const rendered = renderProjectDetail();

    fireEvent.click(
      await screen.findByRole('button', { name: 'Delete project' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        `/projects/${projectId}`,
      );
    });
    await waitFor(() => {
      expect(rendered.location?.pathname).toBe('/projects');
    });
  });

  it('deletes a Map only after warning that risks are retained and evidence is removed', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [generatedRisk] });
    apiClientMocks.delete.mockResolvedValueOnce(null);
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValue(true);
    renderProjectDetail();

    fireEvent.click(await screen.findByRole('button', { name: 'Map' }));
    fireEvent.click(
      screen.getByRole('button', { name: 'Delete Map Assessment' }),
    );

    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('risks remain but lose their Map link'),
    );
    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('Map evidences are deleted'),
    );
    await waitFor(() =>
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        `/map-assessments/${mapId}`,
      ),
    );
    expect(
      await screen.findByText('No active Map Assessment for this project.'),
    ).toBeInTheDocument();
  });

  it('does not offer destructive deletion for an active project', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [] });
    renderProjectDetail();
    expect(
      await screen.findByText('Active and retired projects cannot be deleted.'),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Delete project' }),
    ).not.toBeInTheDocument();
  });

  it('marks a legacy retired project as unverified and read-only', async () => {
    mockProjectDetail({
      map: mapAssessment,
      risks: [],
      projectStatus: 'retired',
    });
    renderProjectDetail();
    expect(
      await screen.findByText(/Legacy retirement is unverified/),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Edit project' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Delete project' }),
    ).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Map' }));
    expect(
      screen.queryByRole('button', { name: 'Delete Map Assessment' }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Save Map' }),
    ).not.toBeInTheDocument();
  });

  it('does not show delete project action for auditors', async () => {
    mockProjectDetail({ map: mapAssessment, risks: [], role: RoleAuditor });

    renderProjectDetail();

    expect(
      await screen.findByRole('heading', { name: 'Academic Support Chatbot' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /delete project/i }),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: /edit project/i }),
    ).not.toBeInTheDocument();
  });
});

function renderProjectDetail() {
  return renderWithProviders(
    <Routes>
      <Route element={<ProjectDetail />} path="/projects/:id" />
      <Route element={<div>Projects list</div>} path="/projects" />
    </Routes>,
    { initialEntries: [`/projects/${projectId}`] },
  );
}

function mockProjectDetail({
  map,
  risks,
  role = RoleAdmin,
  projectStatus = 'in_production',
}: {
  map: typeof mapAssessment | null;
  risks: (typeof generatedRisk)[];
  role?: string;
  projectStatus?: 'draft' | 'approved' | 'in_production' | 'retired';
}) {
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
    if (path === `/projects/${projectId}`) {
      return Promise.resolve({ ...project, status: projectStatus });
    }
    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }
    if (path === `/evidences/related/project/${projectId}`) {
      return Promise.resolve([]);
    }
    if (path === `/projects/${projectId}/map`) {
      if (map) {
        return Promise.resolve(map);
      }

      return Promise.reject(
        new ApiError({
          code: 'NOT_FOUND',
          message: 'map assessment not found',
          status: 404,
        }),
      );
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });

  apiClientMocks.withMetaGet.mockImplementation((path: string) => {
    if (path === `/projects/${projectId}/suppliers?page=1&page_size=20`) {
      return Promise.resolve({ data: [], meta: { total: 0 } });
    }
    if (path === `/projects/${projectId}/risks?page=1&page_size=100`) {
      return Promise.resolve({ data: risks, meta: { total: risks.length } });
    }
    if (
      path.startsWith('/risks/') &&
      path.endsWith('/actions?page=1&page_size=100')
    ) {
      return Promise.resolve({ data: [], meta: { total: 0 } });
    }

    return Promise.reject(new Error(`unexpected withMeta GET ${path}`));
  });
}
