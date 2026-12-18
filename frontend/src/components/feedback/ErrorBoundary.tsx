import { Component, type ErrorInfo, type ReactNode } from 'react';

interface ErrorBoundaryProps {
  children: ReactNode;
}

interface ErrorBoundaryState {
  error: Error | null;
}

export class ErrorBoundary extends Component<
  ErrorBoundaryProps,
  ErrorBoundaryState
> {
  state: ErrorBoundaryState = { error: null };

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error };
  }

  componentDidCatch(error: Error, errorInfo: ErrorInfo) {
    console.error('Route render failed', error, errorInfo);
  }

  private reload = () => {
    window.location.reload();
  };

  private goBack = () => {
    window.history.back();
  };

  render() {
    if (!this.state.error) {
      return this.props.children;
    }

    return (
      <main className="shell-content">
        <section className="card error-boundary-card" role="alert">
          <p className="label">Erro inesperado</p>
          <h1 className="h1">Could not render this screen.</h1>
          <p className="muted error-boundary-copy">
            The application is still running. Try reloading the screen or going
            back to the previous page.
          </p>
          <div className="feedback-actions">
            <button className="btn pri" type="button" onClick={this.reload}>
              Recarregar
            </button>
            <button className="btn" type="button" onClick={this.goBack}>
              Voltar
            </button>
          </div>
        </section>
      </main>
    );
  }
}
