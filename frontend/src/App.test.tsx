import { render, screen } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

describe('App', () => {
  it('renders the unauthenticated login route without crashing', async () => {
    window.localStorage.clear();
    window.history.pushState({}, '', '/login');
    const { default: App } = await import('./App');

    render(<App />);

    expect(
      await screen.findByRole('heading', { name: 'Sign in to your workspace' }),
    ).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Sign in' })).toBeInTheDocument();
  }, 10000);
});
