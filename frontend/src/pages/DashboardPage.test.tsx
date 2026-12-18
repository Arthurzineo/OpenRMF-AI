import { screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import { renderWithProviders } from '../test/renderWithProviders';
import { DashboardPage } from './DashboardPage';

const mocks = vi.hoisted(() => ({
  get: vi.fn(),
}));

vi.mock('../lib/apiClient', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../lib/apiClient')>();

  return {
    ...actual,
    apiClient: {
      ...actual.apiClient,
      get: mocks.get,
    },
  };
});

const populatedSummary = {
  alerts: {
    reviews_due: 3,
    expiring_evidence: 1,
    severity_limit: 9,
    above_limit: 2,
  },
  projects: {
    total: 12,
    in_production: 5,
    under_assessment: 3,
    high_criticality: 4,
  },
  risks: {
    total: 25,
    critical: 4,
    high: 9,
    medium: 8,
    low: 4,
    without_owner: 3,
    overdue_actions: 2,
  },
  profile: {
    current_score: 2.1,
    target_score: 4,
    progress_percentage: 52.5,
    scores_by_function: {
      govern: 2.4,
      map: 3.1,
      measure: 1.8,
      manage: 2,
    },
  },
  evidences: {
    total: 40,
    pending: 12,
    expired: 2,
  },
};

const populatedProfile = {
  govern: [
    {
      id: 'govern-1',
      function: 'govern',
      category: null,
      code: '1.1',
      title: 'Govern item',
      description: null,
      current_level: 2,
      target_level: 4,
      priority: null,
      plan_notes: null,
      owner_user_id: null,
      due_date: null,
      status: null,
      evidence_required: false,
    },
  ],
};

const emptySummary = {
  projects: {
    total: 0,
    in_production: 0,
    under_assessment: 0,
    high_criticality: 0,
  },
  risks: {
    total: 0,
    critical: 0,
    high: 0,
    medium: 0,
    low: 0,
    without_owner: 0,
    overdue_actions: 0,
  },
  profile: {
    current_score: 0,
    target_score: 0,
    progress_percentage: 0,
    scores_by_function: {
      govern: 0,
      map: 0,
      measure: 0,
      manage: 0,
    },
  },
  evidences: {
    total: 0,
    pending: 0,
    expired: 0,
  },
};

function renderDashboardPage() {
  return renderWithProviders(<DashboardPage />);
}

describe('DashboardPage', () => {
  beforeEach(() => {
    mocks.get.mockReset();
  });

  it('loads dashboard summary and renders backend numbers', async () => {
    mocks.get.mockImplementation((path: string) => {
      if (path === '/dashboard/summary') {
        return Promise.resolve(populatedSummary);
      }
      if (path === '/profile/current') {
        return Promise.resolve(populatedProfile);
      }
      return Promise.resolve([]);
    });

    renderDashboardPage();

    await waitFor(() => {
      expect(mocks.get).toHaveBeenCalledWith('/dashboard/summary');
    });

    expect(await screen.findByText('Executive overview')).toBeInTheDocument();
    expect(
      screen.getByText('AI risk posture across 12 projects'),
    ).toBeInTheDocument();
    expect(screen.getByText('Projects').closest('.card')).toHaveTextContent(
      '12',
    );
    expect(screen.getByText('Projects').closest('.card')).toHaveTextContent(
      'In production5',
    );
    expect(screen.getByText('Risks').closest('.card')).toHaveTextContent('25');
    expect(screen.getByText('Risks').closest('.card')).toHaveTextContent(
      'Overdue actions2',
    );
    expect(screen.getByText('Profile').closest('.card')).toHaveTextContent(
      '2.1 / 5',
    );
    expect(screen.getByText('Profile').closest('.card')).toHaveTextContent(
      'Progress to target50.0%',
    );
    expect(screen.getByText('Profile').closest('.card')).toHaveTextContent(
      '% to perfect40.0%',
    );
    expect(
      screen.getByRole('link', { name: /2 risks above severity limit 9/i }),
    ).toHaveAttribute('href', '/risks?alert=above_limit');
    expect(
      screen.getByRole('link', { name: /3 governance reviews/i }),
    ).toHaveAttribute('href', '/governance?alert=reviews_due');
    expect(
      screen.getByRole('link', { name: /1 evidence item/i }),
    ).toHaveAttribute('href', '/evidence?alert=expiring_evidence');
    expect(screen.getByText('Evidences').closest('.card')).toHaveTextContent(
      '40',
    );
    expect(screen.getByText('Evidences').closest('.card')).toHaveTextContent(
      'Pending12',
    );
    expect(screen.getByText('Projects').closest('a')).toHaveAttribute(
      'href',
      '/projects',
    );
    expect(screen.getByText('Risks').closest('a')).toHaveAttribute(
      'href',
      '/risks',
    );
    expect(screen.getByText('Profile').closest('a')).toHaveAttribute(
      'href',
      '/profile/current',
    );
    expect(screen.getByText('Evidences').closest('a')).toHaveAttribute(
      'href',
      '/evidence',
    );
    expect(screen.getByText('Govern 2.4 / 5')).toBeInTheDocument();
    expect(screen.getAllByText('Progress to target')).toHaveLength(5);
    expect(screen.getAllByText('% to perfect (/5)')).toHaveLength(4);
    expect(screen.getByLabelText('Overall progress to target')).toHaveAttribute(
      'aria-valuenow',
      '50',
    );
    expect(screen.getByLabelText('Overall percent to perfect')).toHaveAttribute(
      'aria-valuenow',
      '40',
    );
    expect(screen.getByLabelText('Govern progress to target')).toHaveAttribute(
      'aria-valuenow',
      '50',
    );
    expect(screen.getByLabelText('Govern percent to perfect')).toHaveAttribute(
      'aria-valuenow',
      '48',
    );
    expect(screen.queryByText('Recent activity')).not.toBeInTheDocument();
  });

  it('renders an empty organization summary without crashing', async () => {
    mocks.get.mockImplementation((path: string) => {
      if (path === '/dashboard/summary') {
        return Promise.resolve(emptySummary);
      }
      if (path === '/profile/current') {
        return Promise.resolve({});
      }
      return Promise.resolve([]);
    });

    renderDashboardPage();

    expect(await screen.findByText('Executive overview')).toBeInTheDocument();
    expect(
      screen.getByText('AI risk posture across 0 projects'),
    ).toBeInTheDocument();
    expect(screen.getByText('Projects').closest('.card')).toHaveTextContent(
      '0',
    );
    expect(screen.getByText('Risks').closest('.card')).toHaveTextContent('0');
    expect(screen.getByText('Profile').closest('.card')).toHaveTextContent(
      '0.0 / 5',
    );
    expect(screen.getByText('Evidences').closest('.card')).toHaveTextContent(
      '0',
    );
    expect(screen.getByText('Govern 0.0 / 5')).toBeInTheDocument();
    expect(
      screen.queryByText(/No recent activity yet/i),
    ).not.toBeInTheDocument();
  });
});
