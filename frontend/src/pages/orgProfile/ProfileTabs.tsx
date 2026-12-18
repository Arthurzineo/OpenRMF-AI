import { NavLink } from 'react-router-dom';

const tabs = [
  { label: 'Current Profile', to: '/profile/current' },
  { label: 'Target Profile', to: '/profile/target' },
  { label: 'Gap Analysis', to: '/profile/gap' },
  { label: 'Roadmap', to: '/profile/roadmap' },
];

interface ProfileTabsProps {
  title: string;
  subtitle?: string;
}

export function ProfileTabs({ title, subtitle }: ProfileTabsProps) {
  return (
    <div className="org-profile-head">
      <div className="org-profile-title-row">
        <div>
          <h1 className="h1">Organizational Profile</h1>
          {subtitle ? (
            <p className="muted org-profile-subtitle">{subtitle}</p>
          ) : null}
        </div>
        <span className="label">{title}</span>
      </div>
      <nav
        className="tabs org-profile-tabs"
        aria-label="Organizational profile sections"
      >
        {tabs.map((tab) => (
          <NavLink
            className={({ isActive }) => `t${isActive ? ' act' : ''}`}
            key={tab.to}
            to={tab.to}
          >
            {tab.label}
          </NavLink>
        ))}
      </nav>
    </div>
  );
}
