import { Fragment, useEffect, useState } from 'react';
import { NavLink } from 'react-router-dom';

import { version } from '../../../package.json';
import { useOrganization } from '../../context/OrganizationContext';
import { ActionAuditRead, can, ROLES, type Action } from '../../lib/rbac';
import { apiClient } from '../../lib/apiClient';

type NavigationItem = {
  label: string;
  path: string;
  adminOnly?: boolean;
  action?: Action;
};

type NavigationGroup = {
  heading: string;
  items: NavigationItem[];
};

const navigationGroups: NavigationGroup[] = [
  {
    heading: 'Strategy',
    items: [
      { label: 'Dashboard', path: '/dashboard' },
      { label: 'Current Profile', path: '/profile/current' },
      { label: 'Target Profile', path: '/profile/target' },
      { label: 'Gap Analysis', path: '/profile/gap' },
      { label: 'Roadmap', path: '/profile/roadmap' },
      { label: 'Governance', path: '/governance' },
    ],
  },
  {
    heading: 'Operations',
    items: [
      { label: 'AI Projects', path: '/projects' },
      { label: 'Risk Register', path: '/risks' },
      { label: 'Manage', path: '/manage' },
    ],
  },
  {
    heading: 'Compliance',
    items: [
      { label: 'Evidence Center', path: '/evidence' },
      { label: 'Reports', path: '/reports' },
    ],
  },
  {
    heading: 'Help',
    items: [{ label: 'Documentation', path: '/docs' }],
  },
  {
    heading: 'Organization',
    items: [
      {
        label: 'Activity',
        path: '/organization/activity',
        action: ActionAuditRead,
      },
      { label: 'Members', path: '/organization/members', adminOnly: true },
    ],
  },
];

export function Sidebar() {
  const { activeOrg } = useOrganization();
  const [platformAccess, setPlatformAccess] = useState(false);
  useEffect(() => {
    let active = true;
    void apiClient
      .get('/platform/me')
      .then(() => {
        if (active) setPlatformAccess(true);
      })
      .catch(() => undefined);
    return () => {
      active = false;
    };
  }, []);

  return (
    <aside className="sb" aria-label="Primary navigation">
      <div className="logo">
        <div className="logo-mk" aria-hidden="true" />
        <div>
          <div className="logo-name">OpenRMF AI</div>
          <div className="dim mono shell-logo-subtitle">v{version}</div>
        </div>
      </div>

      <nav className="nav">
        {navigationGroups.map((group) => (
          <Fragment key={group.heading}>
            <div className="nx">{group.heading}</div>
            {group.items
              .filter((item) => {
                const passesAdminGate =
                  !item.adminOnly || activeOrg?.role === 'admin';
                const passesActionGate =
                  !item.action ||
                  (activeOrg?.role !== undefined &&
                    ROLES.includes(activeOrg.role as (typeof ROLES)[number]) &&
                    can(activeOrg.role as (typeof ROLES)[number], item.action));

                return passesAdminGate && passesActionGate;
              })
              .map((item) => (
                <NavLink
                  className={({ isActive }) =>
                    isActive ? 'active' : undefined
                  }
                  key={item.path}
                  to={item.path}
                >
                  <span className="dot" aria-hidden="true" />
                  {item.label}
                </NavLink>
              ))}
          </Fragment>
        ))}
        {platformAccess ? (
          <>
            <div className="nx">Platform</div>
            <NavLink to="/platform">
              <span className="dot" aria-hidden="true" />
              Administration
            </NavLink>
          </>
        ) : null}
      </nav>

      <div className="shell-workspace">
        <div className="label shell-workspace-label">Workspace</div>
        <div className="shell-workspace-name">
          {activeOrg?.name ?? 'No organization'}
        </div>
        <div className="dim shell-workspace-meta">
          {activeOrg?.role ?? 'No role'}
        </div>
      </div>
    </aside>
  );
}
