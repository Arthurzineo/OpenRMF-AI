import { fireEvent, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { RoleAdmin, RoleAuditor } from '../lib/rbac';
import { renderWithProviders } from '../test/renderWithProviders';
import {
  ManageKanban,
  consumeSuppressedCardClick,
  emptyBoard,
  getDropTargetState,
  isAllowedStatusTransition,
  managementStatuses,
  tryMoveKanbanCard,
  type KanbanBoard,
  type KanbanItem,
} from './ManageKanban';

const apiClientMocks = vi.hoisted(() => ({
  delete: vi.fn(),
  get: vi.fn(),
  put: vi.fn(),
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
      put: apiClientMocks.put,
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

const action: KanbanItem = {
  id: '11111111-1111-1111-1111-111111111111',
  title: 'Add prompt filtering',
  owner_user_id: '22222222-2222-2222-2222-222222222222',
  priority: 'high',
  due_date: '2026-06-01',
  risk_id: '33333333-3333-3333-3333-333333333333',
  profile_item_id: null,
};

const actionDetail = {
  ...action,
  description: 'Block sensitive prompts before execution',
  treatment_decision: 'mitigate',
  expected_evidence: 'Filter logs',
  residual_risk_notes: null,
  status: 'new',
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

const orgMembers = [
  {
    user_id: '22222222-2222-2222-2222-222222222222',
    name: 'Rafael Owner',
    email: 'rafael@example.test',
    role: RoleAdmin,
  },
];

describe('ManageKanban', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('loads the board with the nine backend status columns', async () => {
    mockAuthenticatedRole(RoleAdmin);
    apiClientMocks.get.mockImplementation((path: string) => {
      if (path === '/management/kanban') {
        return Promise.resolve({
          ...emptyBoard(),
          new: [action],
        });
      }

      if (path === '/auth/me') {
        return authenticatedResponse(RoleAdmin);
      }
      if (path === '/organization/assignees') {
        return Promise.resolve(orgMembers);
      }

      return Promise.reject(new Error(`unexpected GET ${path}`));
    });

    renderWithProviders(<ManageKanban />, { initialEntries: ['/manage'] });

    expect(await screen.findByText('Add prompt filtering')).toBeInTheDocument();
    expect(screen.getByText('Rafael Owner')).toBeInTheDocument();
    const board = screen.getByLabelText('Management action kanban');
    for (const status of managementStatuses) {
      expect(within(board).getByText(statusLabel(status))).toBeInTheDocument();
    }
    expect(apiClientMocks.get).toHaveBeenCalledWith('/management/kanban');
  });

  it('shows a global empty state when the kanban has no actions', async () => {
    mockKanban(RoleAdmin, emptyBoard());

    renderWithProviders(<ManageKanban />, { initialEntries: ['/manage'] });

    expect(
      await screen.findByRole('region', { name: 'Empty management kanban' }),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        'Create a management action from a risk to populate this board.',
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('link', { name: 'Open Risk Register' }),
    ).toHaveAttribute('href', '/risks');
  });

  it('explains read-only mode for roles without management edit permission', async () => {
    mockKanban(RoleAuditor, {
      ...emptyBoard(),
      new: [action],
    });

    renderWithProviders(<ManageKanban />, { initialEntries: ['/manage'] });

    expect(await screen.findByText('Add prompt filtering')).toBeInTheDocument();
    expect(screen.getByText('Read only')).toBeInTheDocument();
    expect(
      screen.getByText(
        'Your current role can view management actions but cannot move them between statuses.',
      ),
    ).toBeInTheDocument();
  });

  it('allows valid transitions and persists the new status', async () => {
    const board = boardWithAction('new');
    const persist = vi.fn().mockResolvedValue(null);
    const onOptimistic = vi.fn();

    const result = await tryMoveKanbanCard({
      board,
      canEdit: true,
      cardId: action.id,
      onOptimistic,
      persist,
      toStatus: 'under_review',
    });

    expect(isAllowedStatusTransition('new', 'under_review')).toBe(true);
    expect(result.status).toBe('moved');
    expect(persist).toHaveBeenCalledWith(action.id, 'under_review');
    expect(onOptimistic).toHaveBeenCalledWith(
      expect.objectContaining({ under_review: [action] }),
    );
  });

  it('allows moving backward and reopening closed actions', async () => {
    const board = boardWithAction('closed');
    const persist = vi.fn().mockResolvedValue(null);

    const result = await tryMoveKanbanCard({
      board,
      canEdit: true,
      cardId: action.id,
      persist,
      toStatus: 'under_review',
    });

    expect(isAllowedStatusTransition('plan_defined', 'under_review')).toBe(
      true,
    );
    expect(isAllowedStatusTransition('closed', 'under_review')).toBe(true);
    expect(result.status).toBe('moved');
    expect(persist).toHaveBeenCalledWith(action.id, 'under_review');
  });

  it('classifies drag target columns as valid or invalid', () => {
    expect(getDropTargetState('new', 'new', true)).toBe('valid');
    expect(getDropTargetState('new', 'under_review', true)).toBe('valid');
    expect(getDropTargetState('new', 'closed', true)).toBe('invalid');
    expect(getDropTargetState('closed', 'under_review', true)).toBe('valid');
    expect(getDropTargetState('new', 'under_review', false)).toBeNull();
    expect(getDropTargetState(null, 'under_review', true)).toBeNull();
  });

  it('opens a card for editing and refreshes the board after saving', async () => {
    const board = {
      ...emptyBoard(),
      new: [action],
    };
    mockKanban(RoleAdmin, board);
    apiClientMocks.put.mockResolvedValueOnce({
      ...actionDetail,
      title: 'Updated prompt filtering',
    });

    renderWithProviders(<ManageKanban />, { initialEntries: ['/manage'] });

    fireEvent.click(
      await screen.findByRole('button', { name: /add prompt filtering/i }),
    );
    const dialog = await screen.findByRole('dialog', {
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
          risk_id: action.risk_id,
          title: 'Updated prompt filtering',
        }),
      );
    });
    await waitFor(() => {
      expect(apiClientMocks.get).toHaveBeenCalledWith('/management/kanban');
    });
  });

  it('suppresses exactly one card click after a drag marker', () => {
    const suppressNextClickRef = { current: true };

    expect(consumeSuppressedCardClick(suppressNextClickRef)).toBe(true);
    expect(suppressNextClickRef.current).toBe(false);
    expect(consumeSuppressedCardClick(suppressNextClickRef)).toBe(false);
  });

  it('rejects invalid transitions without calling the backend', async () => {
    const board = boardWithAction('new');
    const persist = vi.fn();

    const result = await tryMoveKanbanCard({
      board,
      canEdit: true,
      cardId: action.id,
      persist,
      toStatus: 'closed',
    });

    expect(isAllowedStatusTransition('new', 'closed')).toBe(false);
    expect(result.status).toBe('invalid');
    expect(persist).not.toHaveBeenCalled();
    expect(result).toMatchObject({
      message: expect.stringContaining('Transicao invalida'),
    });
  });
});

function boardWithAction(status: keyof KanbanBoard): KanbanBoard {
  return {
    ...emptyBoard(),
    [status]: [action],
  };
}

function statusLabel(status: string) {
  return status
    .split('_')
    .map((part) => part[0].toUpperCase() + part.slice(1))
    .join(' ');
}

function mockAuthenticatedRole(role: string) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return authenticatedResponse(role);
    }
    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}

function mockKanban(role: string, board: KanbanBoard) {
  window.localStorage.setItem('openrmf.token', 'stored-token');
  apiClientMocks.get.mockImplementation((path: string) => {
    if (path === '/auth/me') {
      return authenticatedResponse(role);
    }
    if (path === '/management/kanban') {
      return Promise.resolve(board);
    }
    if (path === `/management/actions/${action.id}`) {
      return Promise.resolve(actionDetail);
    }
    if (path === '/organization/assignees') {
      return Promise.resolve(orgMembers);
    }

    return Promise.reject(new Error(`unexpected GET ${path}`));
  });
}

function authenticatedResponse(role: string) {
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
