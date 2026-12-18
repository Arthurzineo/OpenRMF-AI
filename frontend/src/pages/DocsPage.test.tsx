import { screen, within } from '@testing-library/react';
import { describe, expect, it } from 'vitest';

import { renderWithProviders } from '../test/renderWithProviders';
import { DocsPage } from './DocsPage';

describe('DocsPage', () => {
  it('renders the docs content and anchor sidebar', () => {
    renderWithProviders(<DocsPage />, { initialEntries: ['/docs'] });

    expect(
      screen.getByRole('heading', { name: 'OpenRMF AI Docs' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'Welcome to OpenRMF AI' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'NIST AI RMF - Framework overview' }),
    ).toBeInTheDocument();
    expect(
      screen.getByRole('heading', { name: 'REST API' }),
    ).toBeInTheDocument();

    expect(
      screen.getByText(/Documentation · v\d+\.\d+\.\d+/),
    ).toBeInTheDocument();
    const sidebar = screen.getByRole('complementary', {
      name: 'Docs sections',
    });
    expect(
      within(sidebar).getByRole('link', { name: 'Welcome' }),
    ).toHaveAttribute('href', '#getting-started');
    expect(
      within(sidebar).getByRole('link', { name: 'Manage function' }),
    ).toHaveAttribute('href', '#nist-manage');
    expect(within(sidebar).getByRole('link', { name: 'FAQ' })).toHaveAttribute(
      'href',
      '#faq',
    );

    expect(screen.getByText('AI governance manager')).toBeInTheDocument();
    expect(screen.getByText('Project owner')).toBeInTheDocument();
    expect(screen.getByText(/Print \/ Save PDF/)).toBeInTheDocument();
    expect(document.querySelector('iframe')).toBeNull();
  });
});
