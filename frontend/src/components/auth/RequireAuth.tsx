import { Navigate, Outlet } from 'react-router-dom';

import { useAuth } from '../../context/AuthContext';

export function RequireAuth() {
  const { isAuthenticated, loading } = useAuth();

  if (loading) {
    return null;
  }

  if (!isAuthenticated) {
    return <Navigate replace to="/login" />;
  }

  return <Outlet />;
}
