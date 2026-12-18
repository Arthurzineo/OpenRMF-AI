import { Fragment, useEffect, useState } from 'react';

import { AccountMenu } from './AccountMenu';
import { useOrganization } from '../../context/OrganizationContext';

export function Topbar() {
  const { activeOrg, organizations, switchOrg } = useOrganization();
  const [theme, setTheme] = useState<'light' | 'dark'>('light');
  const breadcrumbs = [activeOrg?.name ?? 'No organization', 'Dashboard'];

  useEffect(() => {
    if (theme === 'dark') {
      document.documentElement.setAttribute('data-theme', 'dark');
      return;
    }

    document.documentElement.removeAttribute('data-theme');
  }, [theme]);

  return (
    <header className="tb">
      <div className="crumbs" aria-label="Breadcrumb">
        {breadcrumbs.map((crumb, index) => (
          <Fragment key={crumb}>
            {index > 0 && <span className="dim">/</span>}
            <span
              className={
                index === breadcrumbs.length - 1
                  ? 'shell-current-crumb'
                  : 'muted'
              }
            >
              {crumb}
            </span>
          </Fragment>
        ))}
      </div>

      <div className="spacer" />

      <label className="org-switcher">
        <span className="sr-only">Organization</span>
        <select
          aria-label="Organization"
          className="inp org-switcher-select"
          disabled={organizations.length === 0}
          onChange={(event) => switchOrg(event.target.value)}
          value={activeOrg?.id ?? ''}
        >
          {organizations.length === 0 && (
            <option value="">No organizations</option>
          )}
          {organizations.map((organization) => (
            <option key={organization.id} value={organization.id}>
              {organization.name}
            </option>
          ))}
        </select>
      </label>
      <button
        className="btn sm gh"
        onClick={() =>
          setTheme((currentTheme) =>
            currentTheme === 'dark' ? 'light' : 'dark',
          )
        }
        type="button"
      >
        {theme === 'dark' ? 'Light' : 'Dark'}
      </button>
      <AccountMenu />
    </header>
  );
}
