import { Navigate, Outlet } from 'react-router-dom';

import { useAuth } from '../../context/AuthContext';
import { useOrganization } from '../../context/OrganizationContext';

export function RequireOrg() {
  const { loading } = useAuth();
  const { activeOrg, organizations } = useOrganization();

  if (loading) {
    return null;
  }

  if (organizations.length === 0 || !activeOrg) {
    return <Navigate replace to="/orgs/select" />;
  }

  return <Outlet />;
}
