import { screen, waitFor } from '@testing-library/react';
import { Route, Routes } from 'react-router-dom';
import { describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../../test/renderWithProviders';
import { RequireAuth } from './RequireAuth';

const apiClientMocks = vi.hoisted(() => ({
  get: vi.fn(),
  post: vi.fn(),
  setAuthTokenProvider: vi.fn(),
  setOrgIdProvider: vi.fn(),
}));

vi.mock('../../lib/apiClient', () => ({
  apiClient: {
    get: apiClientMocks.get,
    post: apiClientMocks.post,
  },
  setAuthTokenProvider: apiClientMocks.setAuthTokenProvider,
  setOrgIdProvider: apiClientMocks.setOrgIdProvider,
}));

describe('RequireAuth', () => {
  it('redirects protected routes to login when no token is stored', async () => {
    const view = renderWithProviders(
      <Routes>
        <Route path="/protected" element={<RequireAuth />}>
          <Route index element={<p>Protected content</p>} />
        </Route>
        <Route path="/login" element={<p>Login route</p>} />
      </Routes>,
      {
        initialEntries: ['/protected'],
      },
    );

    expect(await screen.findByText('Login route')).toBeInTheDocument();
    await waitFor(() => expect(view.location?.pathname).toBe('/login'));
    expect(screen.queryByText('Protected content')).not.toBeInTheDocument();
  });
});
