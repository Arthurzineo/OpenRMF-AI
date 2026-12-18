import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import { OrgProfileRoadmap } from './OrgProfileRoadmap';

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

const roadmapItem = {
  id: 'item-roadmap-1',
  organization_id: 'org-1',
  function: 'govern',
  category: 'Govern',
  code: 'GV-1.1',
  title: 'AI risk management strategy is established',
  description: null,
  current_level: 3,
  target_level: 5,
  priority: 'high',
  plan_notes: 'Treat with a phased owner review.',
  owner_user_id: null,
  due_date: '2026-06-15',
  status: 'in_progress',
  evidence_required: true,
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const orgMembers = [
  {
    user_id: '22222222-2222-2222-2222-222222222222',
    name: 'Rafael Roadmap',
    email: 'rafael@example.test',
    role: RoleAdmin,
  },
];

const treatmentAction = {
  id: 'action-profile-1',
  risk_id: null,
  profile_item_id: 'item-roadmap-1',
  title: 'Run governance owner review',
  description: 'Confirm roadmap owner and target evidence.',
  treatment_decision: 'mitigate',
  owner_user_id: '22222222-2222-2222-2222-222222222222',
  due_date: '2026-07-10',
  priority: 'medium',
  status: 'new',
  expected_evidence: 'Owner review notes',
  residual_risk_notes: null,
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

describe('OrgProfileRoadmap', () => {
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

  it('opens an item drawer, edits roadmap fields, and saves with PUT', async () => {
    mockAuthenticatedRole(RoleAdmin, [roadmapItem]);
    apiClientMocks.put.mockResolvedValueOnce({
      ...roadmapItem,
      priority: 'critical',
      due_date: '2026-07-01',
      status: 'monitoring',
      plan_notes: 'Updated planning notes',
      owner_user_id: '22222222-2222-2222-2222-222222222222',
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    fireEvent.change(within(drawer).getByLabelText('Priority'), {
      target: { value: 'critical' },
    });
    fireEvent.change(within(drawer).getByLabelText('Due date'), {
      target: { value: '2026-07-01' },
    });
    fireEvent.change(within(drawer).getByLabelText('Status'), {
      target: { value: 'monitoring' },
    });
    fireEvent.change(within(drawer).getByLabelText('Owner'), {
      target: { value: '22222222-2222-2222-2222-222222222222' },
    });
    fireEvent.change(
      within(drawer).getByLabelText('Planning / treatment notes'),
      {
        target: { value: 'Updated planning notes' },
      },
    );
    fireEvent.click(within(drawer).getByRole('button', { name: 'Save' }));

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        '/profile/items/item-roadmap-1',
        {
          priority: 'critical',
          due_date: '2026-07-01',
          status: 'monitoring',
          owner_user_id: '22222222-2222-2222-2222-222222222222',
          plan_notes: 'Updated planning notes',
        },
      );
    });
    await waitFor(() => {
      expect(
        apiClientMocks.withMetaGet.mock.calls.length,
      ).toBeGreaterThanOrEqual(2);
    });
    expect(apiClientMocks.withMetaGet).toHaveBeenCalledWith(
      '/profile/items?page_size=100',
    );
  });

  it('opens and consumes a deep-linked roadmap item once', async () => {
    mockAuthenticatedRole(RoleAdmin, [roadmapItem]);

    const rendered = renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap?item=item-roadmap-1'],
    });

    expect(
      await screen.findByRole('complementary', { name: /edit roadmap item/i }),
    ).toBeInTheDocument();
    await waitFor(() => {
      expect(rendered.location?.search).toBe('');
    });

    fireEvent.click(screen.getByRole('button', { name: 'Close' }));
    await waitFor(() => {
      expect(
        screen.queryByRole('complementary', { name: /edit roadmap item/i }),
      ).not.toBeInTheDocument();
    });
  });

  it('clears roadmap planning with POST and resets the open drawer fields', async () => {
    mockAuthenticatedRole(RoleAdmin, [roadmapItem]);
    vi.spyOn(window, 'confirm').mockReturnValueOnce(true);
    apiClientMocks.post.mockResolvedValueOnce({
      ...roadmapItem,
      priority: null,
      due_date: null,
      status: 'not_started',
      owner_user_id: null,
      plan_notes: null,
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    fireEvent.click(within(drawer).getByRole('button', { name: 'Clear plan' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/profile/items/item-roadmap-1/clear-plan',
        {
          delete_evidences: false,
        },
      );
    });
    expect(apiClientMocks.delete).not.toHaveBeenCalled();
    await waitFor(() => {
      expect(within(drawer).getByLabelText('Priority')).toHaveValue('');
    });
    expect(within(drawer).getByLabelText('Due date')).toHaveValue('');
    expect(within(drawer).getByLabelText('Status')).toHaveValue('not_started');
    expect(within(drawer).getByLabelText('Owner')).toHaveValue('');
    expect(
      within(drawer).getByLabelText('Planning / treatment notes'),
    ).toHaveValue('');
  });

  it('sends one clear-plan intent with linked evidence deletion when the checkbox is marked', async () => {
    mockAuthenticatedRole(
      RoleAdmin,
      [roadmapItem],
      [
        {
          id: 'evidence-1',
          organization_id: 'org-1',
          related_entity_type: 'profile_item',
          related_entity_id: 'item-roadmap-1',
          evidence_type: 'policy',
          file_name: 'treatment-policy.pdf',
          mime_type: 'application/pdf',
          file_size_bytes: 1200,
          url: null,
          description: 'Approved treatment policy',
          review_status: 'approved',
          uploaded_by: 'user-1',
          reviewed_by: null,
          reviewed_at: null,
          created_at: '2026-05-20T12:00:00Z',
          updated_at: '2026-05-20T12:00:00Z',
        },
        {
          id: 'evidence-2',
          organization_id: 'org-1',
          related_entity_type: 'profile_item',
          related_entity_id: 'item-roadmap-1',
          evidence_type: 'link',
          file_name: null,
          mime_type: null,
          file_size_bytes: null,
          url: 'https://example.test/evidence',
          description: null,
          review_status: 'pending',
          uploaded_by: 'user-1',
          reviewed_by: null,
          reviewed_at: null,
          created_at: '2026-05-20T12:00:00Z',
          updated_at: '2026-05-20T12:00:00Z',
        },
      ],
    );
    vi.spyOn(window, 'confirm').mockReturnValueOnce(true);
    apiClientMocks.post.mockResolvedValueOnce({
      ...roadmapItem,
      priority: null,
      due_date: null,
      status: 'not_started',
      owner_user_id: null,
      plan_notes: null,
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    expect(
      await within(drawer).findByText('treatment-policy.pdf'),
    ).toBeInTheDocument();
    fireEvent.click(
      within(drawer).getByLabelText('Also delete linked evidences'),
    );
    fireEvent.click(within(drawer).getByRole('button', { name: 'Clear plan' }));

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/profile/items/item-roadmap-1/clear-plan',
        {
          delete_evidences: true,
        },
      );
    });
    expect(apiClientMocks.delete).not.toHaveBeenCalled();
  });

  it('opens roadmap items read-only for auditors without save controls', async () => {
    mockAuthenticatedRole(RoleAuditor, [roadmapItem]);

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /view roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /view roadmap item/i,
    });
    expect(within(drawer).getByLabelText('Priority')).toBeDisabled();
    expect(within(drawer).getByLabelText('Due date')).toBeDisabled();
    expect(within(drawer).getByLabelText('Status')).toBeDisabled();
    await within(drawer).findByRole('option', { name: /Rafael Roadmap/ });
    expect(within(drawer).getByLabelText('Owner')).toBeDisabled();
    expect(
      await within(drawer).findByRole('option', { name: /Rafael Roadmap/ }),
    ).toBeInTheDocument();
    expect(
      within(drawer).getByLabelText('Planning / treatment notes'),
    ).toBeDisabled();
    expect(
      within(drawer).queryByRole('button', { name: 'Save' }),
    ).not.toBeInTheDocument();
    expect(
      within(drawer).queryByRole('button', { name: 'Clear plan' }),
    ).not.toBeInTheDocument();
    expect(
      within(drawer).queryByRole('button', { name: 'Attach evidence' }),
    ).not.toBeInTheDocument();
    expect(
      within(drawer).queryByRole('button', { name: 'New treatment action' }),
    ).not.toBeInTheDocument();
    expect(apiClientMocks.put).not.toHaveBeenCalled();
  });

  it('creates a treatment action scoped to the selected roadmap item', async () => {
    let actions = [] as (typeof treatmentAction)[];
    mockAuthenticatedRole(RoleAdmin, [roadmapItem], [], actions);
    apiClientMocks.post.mockImplementation((path: string, body: unknown) => {
      if (path === '/management/actions/') {
        actions.splice(0, actions.length, {
          ...treatmentAction,
          ...(body as Partial<typeof treatmentAction>),
        });
        return Promise.resolve(actions[0]);
      }

      return Promise.reject(new Error(`unexpected POST ${path}`));
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    fireEvent.click(
      within(drawer).getByRole('button', { name: 'New treatment action' }),
    );
    const dialog = screen.getByRole('dialog', { name: 'New treatment action' });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Run governance owner review' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create action' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith(
        '/management/actions/',
        expect.objectContaining({
          profile_item_id: 'item-roadmap-1',
          title: 'Run governance owner review',
          status: 'new',
        }),
      );
    });
    const [, body] =
      apiClientMocks.post.mock.calls.find(
        ([path]) => path === '/management/actions/',
      ) ?? [];
    expect(body).not.toHaveProperty('risk_id');
    expect(
      await within(drawer).findByText('Run governance owner review'),
    ).toBeInTheDocument();
  });

  it('renders linked treatment actions and opens them for editing', async () => {
    mockAuthenticatedRole(RoleAdmin, [roadmapItem], [], [treatmentAction]);
    apiClientMocks.put.mockResolvedValueOnce({
      ...treatmentAction,
      title: 'Updated owner review',
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    expect(
      await within(drawer).findByText('Run governance owner review'),
    ).toBeInTheDocument();
    expect(within(drawer).getByText('Rafael Roadmap')).toBeInTheDocument();
    fireEvent.click(within(drawer).getByRole('button', { name: 'Edit' }));

    const dialog = screen.getByRole('dialog', {
      name: 'Edit treatment action',
    });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Updated owner review' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        '/management/actions/action-profile-1',
        expect.objectContaining({
          profile_item_id: 'item-roadmap-1',
          title: 'Updated owner review',
        }),
      );
    });
  });

  it('loads and renders evidences linked to the selected profile item', async () => {
    mockAuthenticatedRole(
      RoleAdmin,
      [roadmapItem],
      [
        {
          id: 'evidence-1',
          organization_id: 'org-1',
          related_entity_type: 'profile_item',
          related_entity_id: 'item-roadmap-1',
          evidence_type: 'policy',
          file_name: 'treatment-policy.pdf',
          mime_type: 'application/pdf',
          file_size_bytes: 1200,
          url: null,
          description: 'Approved treatment policy',
          review_status: 'approved',
          uploaded_by: 'user-1',
          reviewed_by: null,
          reviewed_at: null,
          created_at: '2026-05-20T12:00:00Z',
          updated_at: '2026-05-20T12:00:00Z',
        },
      ],
    );

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    expect(
      await within(drawer).findByText('treatment-policy.pdf'),
    ).toBeInTheDocument();
    expect(within(drawer).getAllByText('Policy').length).toBeGreaterThan(0);
    expect(within(drawer).getByText('approved')).toBeInTheDocument();
    expect(apiClientMocks.get).toHaveBeenCalledWith(
      '/evidences/related/profile_item/item-roadmap-1',
    );
  });

  it('attaches URL evidence with fixed profile item relationship', async () => {
    mockAuthenticatedRole(RoleAdmin, [roadmapItem]);
    apiClientMocks.post.mockResolvedValueOnce({
      id: 'evidence-url-1',
      related_entity_type: 'profile_item',
      related_entity_id: 'item-roadmap-1',
    });

    renderWithProviders(<OrgProfileRoadmap />, {
      initialEntries: ['/profile/roadmap'],
    });

    fireEvent.click(
      await screen.findByRole('button', {
        name: /edit roadmap item ai risk management strategy is established/i,
      }),
    );

    const drawer = screen.getByRole('complementary', {
      name: /edit roadmap item/i,
    });
    fireEvent.click(within(drawer).getByRole('tab', { name: 'URL' }));
    fireEvent.change(within(drawer).getByLabelText('Evidence type'), {
      target: { value: 'link' },
    });
    fireEvent.change(within(drawer).getByLabelText('Name'), {
      target: { value: 'Decision memo' },
    });
    fireEvent.change(within(drawer).getByLabelText('URL'), {
      target: { value: 'https://example.test/evidence/memo' },
    });
    fireEvent.click(
      within(drawer).getByRole('button', { name: 'Attach evidence' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/evidences', {
        related_entity_type: 'profile_item',
        related_entity_id: 'item-roadmap-1',
        evidence_type: 'link',
        name: 'Decision memo',
        description: null,
        url: 'https://example.test/evidence/memo',
        valid_until: null,
      });
    });
  });
});

function mockAuthenticatedRole(
  role: string,
  items: unknown[],
  evidences: unknown[] = [],
  actions: unknown[] = [],
) {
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

    if (path === '/evidences/related/profile_item/item-roadmap-1') {
      return Promise.resolve(evidences);
    }

    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
  apiClientMocks.withMetaGet.mockImplementation((path: string) => {
    if (path === '/profile/items?page_size=100') {
      return Promise.resolve({ data: items });
    }
    if (path === '/profile/items/item-roadmap-1/actions?page=1&page_size=100') {
      return Promise.resolve({ data: actions });
    }

    return Promise.reject(new Error(`unexpected GET with meta ${path}`));
  });
}
