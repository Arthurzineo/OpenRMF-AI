import { ApiError } from '../../lib/apiClient';

interface ErrorPanelProps {
  error: ApiError | Error | null;
  onRetry?: () => void;
}

function resolveError(error: ApiError | Error | null) {
  if (error instanceof ApiError) {
    return {
      code: error.code,
      message: error.message,
    };
  }

  return {
    code: 'ERROR',
    message: error?.message || 'Could not load this data.',
  };
}

export function ErrorPanel({ error, onRetry }: ErrorPanelProps) {
  const resolved = resolveError(error);

  return (
    <section className="card error-panel" role="alert">
      <div>
        <p className="label">Failed to load</p>
        <h2 className="h2">{resolved.message}</h2>
        <p className="mono dim error-panel-code">{resolved.code}</p>
      </div>
      {onRetry ? (
        <button className="btn" type="button" onClick={onRetry}>
          Tentar novamente
        </button>
      ) : null}
    </section>
  );
}
