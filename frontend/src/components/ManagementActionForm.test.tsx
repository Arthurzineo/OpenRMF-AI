import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from '@testing-library/react';
import type { ReactElement } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../lib/apiClient';
import { ToastProvider } from './feedback/ToastContext';
import { ManagementActionForm } from './ManagementActionForm';

const apiClientMocks = vi.hoisted(() => ({
  delete: vi.fn(),
  get: vi.fn(),
  post: vi.fn(),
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
      post: apiClientMocks.post,
      put: apiClientMocks.put,
    },
    setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
    setOrgIdProvider: apiClientMocks.setOrgIdProvider,
  };
});

vi.mock('./EntityEvidences', () => ({
  EntityEvidences: ({
    entityId,
    entityType,
    title,
  }: {
    entityId: string;
    entityType: string;
    title: string;
  }) => (
    <section
      aria-label={title}
      data-entity-id={entityId}
      data-entity-type={entityType}
    >
      Inline evidences
    </section>
  ),
}));

vi.mock('./UserSelect', () => ({
  UserSelect: ({
    value,
    onChange,
    'aria-label': ariaLabel,
  }: {
    value: string | null;
    onChange: (userId: string | null) => void;
    'aria-label'?: string;
  }) => (
    <select
      aria-label={ariaLabel}
      value={value ?? ''}
      onChange={(event) => onChange(event.target.value || null)}
    >
      <option value="">Unassigned</option>
      <option value="22222222-2222-2222-2222-222222222222">Ana Owner</option>
    </select>
  ),
}));

const riskId = '11111111-1111-1111-1111-111111111111';
const ownerId = '22222222-2222-2222-2222-222222222222';
const action = {
  id: 'action-1',
  risk_id: riskId,
  profile_item_id: null,
  title: 'Add prompt filtering',
  description: 'Block sensitive prompts before execution',
  treatment_decision: 'mitigate',
  owner_user_id: ownerId,
  due_date: '2026-08-01',
  priority: 'high',
  status: 'plan_defined',
  expected_evidence: 'Filter logs',
  residual_risk_notes: null,
  created_at: '2026-05-20T12:00:00Z',
  updated_at: '2026-05-20T12:00:00Z',
};

describe('ManagementActionForm', () => {
  beforeEach(() => {
    window.localStorage.clear();
    apiClientMocks.delete.mockReset();
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.put.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('creates a risk-scoped management action with optional fields', async () => {
    const onCreated = vi.fn();
    apiClientMocks.post.mockResolvedValueOnce({
      id: 'action-1',
      risk_id: riskId,
      title: 'Add prompt filtering',
      status: 'under_review',
    });

    renderForm(
      <ManagementActionForm
        target={{ risk_id: riskId }}
        onClose={vi.fn()}
        onCreated={onCreated}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'New treatment action' });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Add prompt filtering' },
    });
    fireEvent.change(within(dialog).getByLabelText('Description'), {
      target: { value: 'Block sensitive prompts before execution' },
    });
    expect(statusOptions(dialog)).not.toContain('closed');
    fireEvent.change(await within(dialog).findByLabelText('Owner'), {
      target: { value: ownerId },
    });
    fireEvent.change(within(dialog).getByLabelText('Priority'), {
      target: { value: 'high' },
    });
    fireEvent.change(within(dialog).getByLabelText('Status'), {
      target: { value: 'under_review' },
    });
    fireEvent.change(within(dialog).getByLabelText('Treatment decision'), {
      target: { value: 'mitigate' },
    });
    fireEvent.change(within(dialog).getByLabelText('Due date'), {
      target: { value: '2026-08-01' },
    });
    fireEvent.change(within(dialog).getByLabelText('Expected evidence'), {
      target: { value: 'Filter logs' },
    });
    fireEvent.change(within(dialog).getByLabelText('Residual risk notes'), {
      target: { value: 'Residual exposure accepted after review' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create action' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.post).toHaveBeenCalledWith('/management/actions/', {
        risk_id: riskId,
        title: 'Add prompt filtering',
        description: 'Block sensitive prompts before execution',
        treatment_decision: 'mitigate',
        owner_user_id: ownerId,
        due_date: '2026-08-01',
        priority: 'high',
        status: 'under_review',
        expected_evidence: 'Filter logs',
        residual_risk_notes: 'Residual exposure accepted after review',
      });
    });
    expect(onCreated).toHaveBeenCalledWith(
      expect.objectContaining({ id: 'action-1' }),
    );
  });

  it('updates an existing action with all edit statuses available', async () => {
    const onUpdated = vi.fn();
    apiClientMocks.put.mockResolvedValueOnce({
      ...action,
      title: 'Updated prompt filtering',
      status: 'closed',
    });

    renderForm(
      <ManagementActionForm
        mode="edit"
        action={action}
        onClose={vi.fn()}
        onDeleted={vi.fn()}
        onUpdated={onUpdated}
      />,
    );

    const dialog = screen.getByRole('dialog', {
      name: 'Edit treatment action',
    });
    expect(within(dialog).getByLabelText('Title')).toHaveValue(
      'Add prompt filtering',
    );
    expect(statusOptions(dialog)).toContain('closed');
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Updated prompt filtering' },
    });
    fireEvent.change(within(dialog).getByLabelText('Status'), {
      target: { value: 'closed' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );

    await waitFor(() => {
      expect(apiClientMocks.put).toHaveBeenCalledWith(
        '/management/actions/action-1',
        {
          risk_id: riskId,
          title: 'Updated prompt filtering',
          description: 'Block sensitive prompts before execution',
          treatment_decision: 'mitigate',
          owner_user_id: ownerId,
          due_date: '2026-08-01',
          priority: 'high',
          status: 'closed',
          expected_evidence: 'Filter logs',
          residual_risk_notes: null,
        },
      );
    });
    expect(onUpdated).toHaveBeenCalledWith(
      expect.objectContaining({ status: 'closed' }),
    );
  });

  it('renders inline evidences only when editing an existing action', () => {
    const { rerender } = renderForm(
      <ManagementActionForm
        target={{ risk_id: riskId }}
        onClose={vi.fn()}
        onCreated={vi.fn()}
      />,
    );

    expect(
      screen.queryByRole('region', { name: 'Action evidences' }),
    ).not.toBeInTheDocument();

    rerender(
      <ToastProvider>
        <ManagementActionForm
          mode="edit"
          action={action}
          onClose={vi.fn()}
          onDeleted={vi.fn()}
          onUpdated={vi.fn()}
        />
      </ToastProvider>,
    );

    const evidences = screen.getByRole('region', { name: 'Action evidences' });
    expect(evidences).toHaveAttribute('data-entity-type', 'management_action');
    expect(evidences).toHaveAttribute('data-entity-id', action.id);
  });

  it('deletes an existing action after confirmation', async () => {
    const onDeleted = vi.fn();
    const confirmSpy = vi.spyOn(window, 'confirm').mockReturnValueOnce(true);
    apiClientMocks.delete.mockResolvedValueOnce(null);

    renderForm(
      <ManagementActionForm
        mode="edit"
        action={action}
        onClose={vi.fn()}
        onDeleted={onDeleted}
        onUpdated={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'Delete action' }));

    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('removes it from Kanban'),
    );
    expect(confirmSpy).toHaveBeenCalledWith(
      expect.stringContaining('deletes related evidences'),
    );
    await waitFor(() => {
      expect(apiClientMocks.delete).toHaveBeenCalledWith(
        '/management/actions/action-1',
      );
    });
    expect(onDeleted).toHaveBeenCalledWith(action);
  });

  it('blocks empty titles before calling the API', async () => {
    renderForm(
      <ManagementActionForm
        target={{ risk_id: riskId }}
        onClose={vi.fn()}
        onCreated={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'New treatment action' });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create action' }),
    );

    expect(screen.getByText('Title is required.')).toBeInTheDocument();
    expect(apiClientMocks.post).not.toHaveBeenCalled();
  });

  it('shows backend 422 field details without closing the form', async () => {
    apiClientMocks.post.mockRejectedValueOnce(
      new ApiError({
        code: 'VALIDATION_ERROR',
        message: 'invalid request body',
        status: 422,
        details: {
          due_date: ['due_date must use YYYY-MM-DD'],
        },
      }),
    );

    renderForm(
      <ManagementActionForm
        target={{ risk_id: riskId }}
        onClose={vi.fn()}
        onCreated={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'New treatment action' });
    fireEvent.change(within(dialog).getByLabelText('Title'), {
      target: { value: 'Treat risk' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Create action' }),
    );

    expect(
      await screen.findByText('due_date must use YYYY-MM-DD'),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('dialog', { name: 'New treatment action' }),
    ).toBeInTheDocument();
  });

  it('shows a specific forbidden message when closing is not allowed', async () => {
    apiClientMocks.put.mockRejectedValueOnce(
      new ApiError({
        code: 'FORBIDDEN',
        message: 'forbidden',
        status: 403,
      }),
    );

    renderForm(
      <ManagementActionForm
        mode="edit"
        action={action}
        onClose={vi.fn()}
        onDeleted={vi.fn()}
        onUpdated={vi.fn()}
      />,
    );

    const dialog = screen.getByRole('dialog', {
      name: 'Edit treatment action',
    });
    fireEvent.change(within(dialog).getByLabelText('Status'), {
      target: { value: 'closed' },
    });
    fireEvent.click(
      within(dialog).getByRole('button', { name: 'Save changes' }),
    );

    expect(
      await screen.findByText(
        'Closing this action requires admin role or being the action owner.',
      ),
    ).toBeInTheDocument();
  });
});

function renderForm(ui: ReactElement) {
  return render(<ToastProvider>{ui}</ToastProvider>);
}

function statusOptions(dialog: HTMLElement) {
  return Array.from(
    (within(dialog).getByLabelText('Status') as HTMLSelectElement).options,
  ).map((option) => option.value);
}
