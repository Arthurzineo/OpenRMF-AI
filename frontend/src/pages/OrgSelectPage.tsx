import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { useAuth } from '../context/AuthContext';
import { apiClient } from '../lib/apiClient';

export function OrgSelectPage() {
  const { logout, organizations } = useAuth();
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
    <section className="card org-select-card">
      <p className="label">Organization</p>
      <h1 className="h1">No organization available</h1>
      {organizations.length === 0 ? (
        <p className="muted org-select-copy">
          Your account is authenticated, but it is not assigned to any
          organization yet.
        </p>
      ) : (
        <p className="muted org-select-copy">
          Choose an organization from the top bar to continue.
        </p>
      )}
      <button className="btn sm" onClick={logout} type="button">
        Log out
      </button>
      {platformAccess ? (
        <Link className="btn sm" to="/platform">
          Platform administration
        </Link>
      ) : null}
    </section>
  );
}
