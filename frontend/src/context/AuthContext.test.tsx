import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../test/renderWithProviders';
import { useAuth } from './AuthContext';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('../lib/apiClient', () => ({
  apiClient: {
    get: apiClientMocks.get,
    post: apiClientMocks.post,
  },
  setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
  setOrgIdProvider: apiClientMocks.setOrgIdProvider,
}));

function LoginHarness() {
  const { isAuthenticated, loading, login } = useAuth();

  return (
    <div>
      <span>{isAuthenticated ? 'authenticated' : 'anonymous'}</span>
      <button
        disabled={loading}
        type="button"
        onClick={() => void login('user@example.test', 'secret')}
      >
        Login
      </button>
    </div>
  );
}

describe('AuthContext.login', () => {
  beforeEach(() => {
    apiClientMocks.get.mockReset();
    apiClientMocks.post.mockReset();
    apiClientMocks.setAuthTokenProvider.mockReset();
    apiClientMocks.setOrgIdProvider.mockReset();
  });

  it('authenticates the session without persisting the token and navigates to dashboard', async () => {
    apiClientMocks.get.mockResolvedValue({
      user: {
        id: 'user-1',
        name: 'Jane Doe',
        email: 'user@example.test',
      },
      organizations: [
        {
          id: 'org-1',
          name: 'Acme RMF',
          role: 'admin',
        },
      ],
    });
    apiClientMocks.post.mockResolvedValueOnce({
      token_type: 'Bearer',
      expires_in: 3600,
      user: {
        id: 'user-1',
        name: 'Jane Doe',
        email: 'user@example.test',
      },
      organizations: [
        {
          id: 'org-1',
          name: 'Acme RMF',
          role: 'admin',
        },
      ],
    });
    const user = userEvent.setup();
    const view = renderWithProviders(<LoginHarness />);

    const loginButton = screen.getByRole('button', { name: 'Login' });
    await waitFor(() => expect(loginButton).toBeEnabled());
    await user.click(loginButton);

    await waitFor(() =>
      expect(screen.getByText('authenticated')).toBeInTheDocument(),
    );
    expect(window.localStorage.getItem('openrmf.token')).toBeNull();
    expect(apiClientMocks.post).toHaveBeenCalledWith('/auth/login', {
      email: 'user@example.test',
      password: 'secret',
    });
    await waitFor(() => expect(view.location?.pathname).toBe('/dashboard'));
  });
});
