/* eslint-disable react-refresh/only-export-components */
import { type ReactElement, useEffect } from 'react';
import { render, type RenderOptions } from '@testing-library/react';
import { MemoryRouter, useLocation, type Location } from 'react-router-dom';

import { ToastProvider } from '../components/feedback/ToastContext';
import { AuthProvider } from '../context/AuthContext';
import { OrganizationProvider } from '../context/OrganizationContext';

interface RenderWithProvidersOptions extends Omit<RenderOptions, 'wrapper'> {
  initialEntries?: string[];
}

function ProviderShell({ children }: { children: ReactElement }) {
  return (
    <AuthProvider>
      <OrganizationProvider>
        <ToastProvider>{children}</ToastProvider>
      </OrganizationProvider>
    </AuthProvider>
  );
}

function LocationProbe({
  onChange,
}: {
  onChange: (location: Location) => void;
}) {
  const location = useLocation();

  useEffect(() => {
    onChange(location);
  }, [location, onChange]);

  return null;
}

export function renderWithProviders(
  ui: ReactElement,
  { initialEntries = ['/'], ...renderOptions }: RenderWithProvidersOptions = {},
) {
  let currentLocation: Location | null = null;

  return {
    get location() {
      return currentLocation;
    },
    ...render(
      <MemoryRouter initialEntries={initialEntries}>
        <ProviderShell>
          <>
            <LocationProbe
              onChange={(location) => {
                currentLocation = location;
              }}
            />
            {ui}
          </>
        </ProviderShell>
      </MemoryRouter>,
      renderOptions,
    ),
  };
}
