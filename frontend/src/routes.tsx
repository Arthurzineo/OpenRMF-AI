import { lazy, Suspense, type ReactNode } from 'react';
import { createBrowserRouter, Navigate, Outlet } from 'react-router-dom';

import { RequireAuth } from './components/auth/RequireAuth';
import { RequireOrg } from './components/auth/RequireOrg';
import { ErrorBoundary } from './components/feedback/ErrorBoundary';
import { ToastProvider } from './components/feedback/ToastContext';
import { Layout } from './components/shell/Layout';
import { AuthProvider } from './context/AuthContext';
import { OrganizationProvider } from './context/OrganizationContext';
import { DashboardPage } from './pages/DashboardPage';
import { EvidenceCenter } from './pages/EvidenceCenter';
import { GovernancePage } from './pages/GovernancePage';
import { LoginPage } from './pages/LoginPage';
import { InvitationAcceptPage } from './pages/InvitationAcceptPage';
import { PlatformAdminPage } from './pages/PlatformAdminPage';
import { MembersPage } from './pages/MembersPage';
import { OrgProfileGap } from './pages/OrgProfileGap';
import { OrgProfileRoadmap } from './pages/OrgProfileRoadmap';
import { OrgProfileTarget } from './pages/OrgProfileTarget';
import { OrgSelectPage } from './pages/OrgSelectPage';
import { OrgActivityPage } from './pages/OrgActivityPage';
import { ProjectsList } from './pages/ProjectsList';
import { RegisterPage } from './pages/RegisterPage';
import { RiskRegister } from './pages/RiskRegister';

const DocsPage = lazy(() =>
  import('./pages/DocsPage').then(({ DocsPage }) => ({ default: DocsPage })),
);
const ManageKanban = lazy(() =>
  import('./pages/ManageKanban').then(({ ManageKanban }) => ({
    default: ManageKanban,
  })),
);
const MeasurePage = lazy(() =>
  import('./pages/MeasurePage').then(({ MeasurePage }) => ({
    default: MeasurePage,
  })),
);
const OrgProfileCurrent = lazy(() =>
  import('./pages/OrgProfileCurrent').then(({ OrgProfileCurrent }) => ({
    default: OrgProfileCurrent,
  })),
);
const ProjectDetail = lazy(() =>
  import('./pages/ProjectDetail').then(({ ProjectDetail }) => ({
    default: ProjectDetail,
  })),
);
const ReportsPage = lazy(() =>
  import('./pages/ReportsPage').then(({ ReportsPage }) => ({
    default: ReportsPage,
  })),
);
const RiskDetail = lazy(() =>
  import('./pages/RiskDetail').then(({ RiskDetail }) => ({
    default: RiskDetail,
  })),
);

function deferredPage(page: ReactNode) {
  return (
    <Suspense fallback={<p role="status">Loading page...</p>}>{page}</Suspense>
  );
}

export const router = createBrowserRouter([
  {
    element: (
      <AuthProvider>
        <OrganizationProvider>
          <ToastProvider>
            <ErrorBoundary>
              <Outlet />
            </ErrorBoundary>
          </ToastProvider>
        </OrganizationProvider>
      </AuthProvider>
    ),
    children: [
      {
        path: '/login',
        element: <LoginPage />,
      },
      { path: '/invitations/accept', element: <InvitationAcceptPage /> },
      {
        path: '/register',
        element: <RegisterPage />,
      },
      {
        path: '/orgs/select',
        element: <OrgSelectPage />,
      },
      {
        path: '/',
        element: <Navigate replace to="/dashboard" />,
      },
      {
        element: <RequireAuth />,
        children: [
          { path: '/platform', element: <PlatformAdminPage /> },
          {
            element: <RequireOrg />,
            children: [
              {
                element: <Layout />,
                children: [
                  {
                    path: '/dashboard',
                    element: <DashboardPage />,
                  },
                  {
                    path: '/profile/current',
                    element: deferredPage(<OrgProfileCurrent />),
                  },
                  {
                    path: '/profile/target',
                    element: <OrgProfileTarget />,
                  },
                  {
                    path: '/profile/gap',
                    element: <OrgProfileGap />,
                  },
                  {
                    path: '/profile/roadmap',
                    element: <OrgProfileRoadmap />,
                  },
                  {
                    path: '/governance',
                    element: <GovernancePage />,
                  },
                  {
                    path: '/projects',
                    element: <ProjectsList />,
                  },
                  {
                    path: '/projects/:id',
                    element: deferredPage(<ProjectDetail />),
                  },
                  {
                    path: '/risks',
                    element: <RiskRegister />,
                  },
                  {
                    path: '/risks/:id',
                    element: deferredPage(<RiskDetail />),
                  },
                  {
                    path: '/risks/:id/measure',
                    element: deferredPage(<MeasurePage />),
                  },
                  {
                    path: '/manage',
                    element: deferredPage(<ManageKanban />),
                  },
                  {
                    path: '/evidence',
                    element: <EvidenceCenter />,
                  },
                  {
                    path: '/reports',
                    element: deferredPage(<ReportsPage />),
                  },
                  {
                    path: '/docs',
                    element: deferredPage(<DocsPage />),
                  },
                  {
                    path: '/organization/activity',
                    element: <OrgActivityPage />,
                  },
                  {
                    path: '/organization/members',
                    element: <MembersPage />,
                  },
                ],
              },
            ],
          },
        ],
      },
    ],
  },
]);
