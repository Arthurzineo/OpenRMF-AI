import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { ApiError } from '../lib/apiClient';
import { RegisterPage } from './RegisterPage';

const mocks = vi.hoisted(() => ({
  login: vi.fn(),
  post: vi.fn(),
  get: vi.fn(),
}));

vi.mock('../context/AuthContext', () => ({
  useAuth: () => ({
    loading: false,
    login: mocks.login,
  }),
}));

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      post: mocks.post,
      get: mocks.get,
    },
  };
});

function renderRegisterPage() {
  return render(
    <MemoryRouter>
      <RegisterPage />
    </MemoryRouter>,
  );
}

async function fillRegisterForm() {
  const user = userEvent.setup();

  await user.type(await screen.findByLabelText('Name'), 'Jane Doe');
  await user.type(screen.getByLabelText('Email'), 'jane@example.test');
  await user.type(screen.getByLabelText('Password'), 'secret123');
  await user.type(screen.getByLabelText('Organization'), 'Acme RMF');

  return user;
}

describe('RegisterPage', () => {
  beforeEach(() => {
    mocks.login.mockReset();
    mocks.post.mockReset();
    mocks.get.mockReset();
    mocks.get.mockResolvedValue({ public_registration: true });
  });

  it('registers the workspace and logs in with the same credentials', async () => {
    mocks.post.mockResolvedValueOnce({
      user_id: 'user-1',
      organization_id: 'org-1',
    });
    mocks.login.mockResolvedValueOnce(undefined);
    renderRegisterPage();

    const user = await fillRegisterForm();
    await user.click(screen.getByRole('button', { name: 'Create workspace' }));

    await waitFor(() => {
      expect(mocks.post).toHaveBeenCalledWith('/auth/register', {
        name: 'Jane Doe',
        email: 'jane@example.test',
        password: 'secret123',
        organization_name: 'Acme RMF',
      });
    });
    expect(mocks.login).toHaveBeenCalledWith('jane@example.test', 'secret123');
  });

  it('displays a generic registration message for conflict errors', async () => {
    mocks.post.mockRejectedValueOnce(
      new ApiError({
        code: 'CONFLICT',
        message: 'registration could not be completed',
        status: 409,
      }),
    );
    renderRegisterPage();

    const user = await fillRegisterForm();
    await user.click(screen.getByRole('button', { name: 'Create workspace' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'Unable to complete registration. Try another email or sign in to an existing workspace.',
    );
    expect(mocks.login).not.toHaveBeenCalled();
  });

  it('does not offer self-service registration when the API disables it', async () => {
    mocks.get.mockResolvedValueOnce({ public_registration: false });
    renderRegisterPage();
    expect(
      await screen.findByText('Public registration unavailable'),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole('button', { name: 'Create workspace' }),
    ).not.toBeInTheDocument();
  });
});
