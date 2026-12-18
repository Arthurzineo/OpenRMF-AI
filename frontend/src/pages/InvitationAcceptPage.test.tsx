import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, expect, it, vi } from 'vitest';

import { InvitationAcceptPage } from './InvitationAcceptPage';

const mocks = vi.hoisted(() => ({ post: vi.fn() }));
vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();
  return { ...actual, apiClient: { ...actual.apiClient, post: mocks.post } };
});

afterEach(() => {
  vi.clearAllMocks();
  window.history.replaceState(null, '', '/');
});

it('accepts a fragment token without retaining it in browser history', async () => {
  window.history.replaceState(
    null,
    '',
    '/invitations/accept#token=fragment-secret',
  );
  mocks.post.mockResolvedValue({ organization_id: 'org-1' });
  render(
    <MemoryRouter>
      <InvitationAcceptPage />
    </MemoryRouter>,
  );
  await waitFor(() => expect(window.location.hash).toBe(''));
  fireEvent.change(screen.getByLabelText('Email'), {
    target: { value: 'admin@example.test' },
  });
  fireEvent.change(screen.getByLabelText('Name'), {
    target: { value: 'First Admin' },
  });
  fireEvent.change(screen.getByLabelText('Password'), {
    target: { value: 'StrongPassword123!' },
  });
  fireEvent.click(screen.getByRole('button', { name: 'Activate institution' }));
  await screen.findByText(/Institution activated/);
  expect(mocks.post).toHaveBeenCalledWith('/invitations/accept', {
    token: 'fragment-secret',
    email: 'admin@example.test',
    name: 'First Admin',
    password: 'StrongPassword123!',
  });
  expect(window.location.href).not.toContain('fragment-secret');
});
