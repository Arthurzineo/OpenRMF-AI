/* eslint-disable react-refresh/only-export-components */
import {
  createContext,
  type PropsWithChildren,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useState,
} from 'react';
import { useNavigate } from 'react-router-dom';

import { apiClient } from '../lib/apiClient';

const TOKEN_STORAGE_KEY = 'openrmf.token';
const CSRF_COOKIE_NAME = 'openrmf_csrf';
const AUTH_LOGOUT_EVENT = 'auth:logout';

export interface AuthUser {
  email_verified?: boolean;
  can_verify?: boolean;
  id: string;
  name: string;
  email: string;
}

export interface AuthOrganization {
  id: string;
  name: string;
  role: string;
}

interface LoginResponse {
  token_type: string;
  expires_in: number;
  user: AuthUser;
  organizations: AuthOrganization[];
}

interface MeResponse {
  user: AuthUser;
  organizations: AuthOrganization[];
}

interface AuthContextValue {
  user: AuthUser | null;
  token: string | null;
  organizations: AuthOrganization[];
  isAuthenticated: boolean;
  loading: boolean;
  login: (email: string, password: string) => Promise<void>;
  logout: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

function readStoredToken(): string | null {
  if (typeof window === 'undefined') {
    return null;
  }

  return window.localStorage.getItem(TOKEN_STORAGE_KEY);
}

function clearStoredToken() {
  if (typeof window !== 'undefined') {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
  }
}

function readCookie(name: string): string | null {
  if (typeof document === 'undefined') {
    return null;
  }

  const prefix = `${name}=`;
  const cookie = document.cookie
    .split(';')
    .map((item) => item.trim())
    .find((item) => item.startsWith(prefix));

  return cookie ? decodeURIComponent(cookie.slice(prefix.length)) : null;
}

function hasSessionHint(): boolean {
  return Boolean(readCookie(CSRF_COOKIE_NAME) || readStoredToken());
}

export function AuthProvider({ children }: PropsWithChildren) {
  const navigate = useNavigate();
  const [user, setUser] = useState<AuthUser | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [organizations, setOrganizations] = useState<AuthOrganization[]>([]);
  const [loading, setLoading] = useState(true);

  const clearSession = useCallback(() => {
    clearStoredToken();
    setToken(null);
    setUser(null);
    setOrganizations([]);
  }, []);

  const logout = useCallback(() => {
    void apiClient
      .post('/auth/logout')
      .catch(() => undefined)
      .finally(() => {
        clearSession();
        navigate('/login', { replace: true });
      });
  }, [clearSession, navigate]);

  const login = useCallback(
    async (email: string, password: string) => {
      const response = await apiClient.post<LoginResponse>('/auth/login', {
        email,
        password,
      });

      if (!response) {
        throw new Error('empty login response');
      }

      clearStoredToken();
      setToken(null);
      setUser(response.user);
      setOrganizations(response.organizations);
      navigate('/dashboard', { replace: true });
    },
    [navigate],
  );

  useEffect(() => {
    let active = true;

    async function hydrateSession() {
      if (!hasSessionHint()) {
        if (active) {
          setLoading(false);
        }
        return;
      }

      try {
        const response = await apiClient.get<MeResponse>('/auth/me');

        if (!active) {
          return;
        }

        if (!response) {
          throw new Error('empty auth profile response');
        }

        clearStoredToken();
        setToken(null);
        setUser(response.user);
        setOrganizations(response.organizations);
      } catch {
        if (active) {
          clearSession();
          navigate('/login', { replace: true });
        }
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }

    void hydrateSession();

    return () => {
      active = false;
    };
  }, [clearSession, navigate]);

  useEffect(() => {
    window.addEventListener(AUTH_LOGOUT_EVENT, logout);

    return () => {
      window.removeEventListener(AUTH_LOGOUT_EVENT, logout);
    };
  }, [logout]);

  const value = useMemo<AuthContextValue>(
    () => ({
      user,
      token,
      organizations,
      isAuthenticated: Boolean(user),
      loading,
      login,
      logout,
    }),
    [loading, login, logout, organizations, token, user],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);

  if (!context) {
    throw new Error('useAuth must be used within AuthProvider');
  }

  return context;
}
