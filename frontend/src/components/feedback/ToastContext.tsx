/* eslint-disable react-refresh/only-export-components */
import {
  createContext,
  type PropsWithChildren,
  useCallback,
  useContext,
  useMemo,
  useState,
} from 'react';

import { ApiError } from '../../lib/apiClient';

type ToastVariant = 'info' | 'error';

interface Toast {
  id: number;
  title: string;
  message?: string;
  code?: string;
  variant: ToastVariant;
}

interface ToastContextValue {
  dismiss: (id: number) => void;
  error: (error: ApiError | Error | string) => void;
  info: (message: string) => void;
}

const ToastContext = createContext<ToastContextValue | null>(null);
const ToastStateContext = createContext<{
  dismiss: (id: number) => void;
  toasts: Toast[];
} | null>(null);

let nextToastId = 1;

function createErrorToast(error: ApiError | Error | string): Omit<Toast, 'id'> {
  if (error instanceof ApiError) {
    return {
      title: 'Erro da API',
      message: error.message,
      code: error.code,
      variant: 'error',
    };
  }

  return {
    title: 'Erro',
    message: typeof error === 'string' ? error : error.message,
    variant: 'error',
  };
}

export function ToastProvider({ children }: PropsWithChildren) {
  const [toasts, setToasts] = useState<Toast[]>([]);

  const dismiss = useCallback((id: number) => {
    setToasts((current) => current.filter((toast) => toast.id !== id));
  }, []);

  const pushToast = useCallback(
    (toast: Omit<Toast, 'id'>) => {
      const id = nextToastId++;
      setToasts((current) => [...current, { ...toast, id }]);
      window.setTimeout(() => dismiss(id), 5000);
    },
    [dismiss],
  );

  const info = useCallback(
    (message: string) => {
      pushToast({ title: message, variant: 'info' });
    },
    [pushToast],
  );

  const error = useCallback(
    (incomingError: ApiError | Error | string) => {
      pushToast(createErrorToast(incomingError));
    },
    [pushToast],
  );

  const value = useMemo<ToastContextValue>(
    () => ({ dismiss, error, info }),
    [dismiss, error, info],
  );
  const stateValue = useMemo(() => ({ dismiss, toasts }), [dismiss, toasts]);

  return (
    <ToastContext.Provider value={value}>
      <ToastStateContext.Provider value={stateValue}>
        {children}
        <ToastViewport />
      </ToastStateContext.Provider>
    </ToastContext.Provider>
  );
}

export function useToast(): ToastContextValue {
  const context = useContext(ToastContext);

  if (!context) {
    throw new Error('useToast must be used within ToastProvider');
  }

  return context;
}

export function ToastViewport() {
  const context = useContext(ToastStateContext);

  if (!context) {
    throw new Error('ToastViewport must be used within ToastProvider');
  }

  return (
    <div className="toast-viewport" role="region" aria-label="Notifications">
      {context.toasts.map((toast) => (
        <div
          className={`toast toast-${toast.variant}`}
          role="status"
          key={toast.id}
        >
          <div className="toast-content">
            <div className="toast-title-row">
              <strong>{toast.title}</strong>
              {toast.code ? (
                <span className="mono toast-code">{toast.code}</span>
              ) : null}
            </div>
            {toast.message ? <p>{toast.message}</p> : null}
          </div>
          <button
            className="btn sm gh toast-dismiss"
            type="button"
            onClick={() => context.dismiss(toast.id)}
          >
            Fechar
          </button>
        </div>
      ))}
    </div>
  );
}
