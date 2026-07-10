// v4.1 P1-ERR-BOUNDARY-1: React ErrorBoundary 防止未捕获渲染异常导致白屏
// 任何渲染层组件抛出未捕获异常时，React 会卸载整个组件树 → 白屏
// ErrorBoundary 捕获异常后渲染友好错误提示，用户可刷新恢复
import { Component, type ErrorInfo, type ReactNode } from 'react';

interface Props {
  children: ReactNode;
}

interface State {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends Component<Props, State> {
  constructor(props: Props) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): State {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('[ErrorBoundary] uncaught render error:', error.message, info.componentStack);
  }

  render() {
    if (this.state.hasError) {
      return (
        <div style={{
          display: 'flex', flexDirection: 'column', alignItems: 'center', justifyContent: 'center',
          minHeight: '100vh', padding: '2rem', fontFamily: 'system-ui, sans-serif', color: '#ccc', background: '#1a1a2e',
        }}>
          <h1 style={{ fontSize: '1.5rem', marginBottom: '1rem' }}>Something went wrong</h1>
          <p style={{ marginBottom: '0.5rem', color: '#888', maxWidth: '400px', textAlign: 'center' }}>
            The application encountered an unexpected error. Please refresh the page to continue.
          </p>
          <button
            onClick={() => window.location.reload()}
            style={{
              marginTop: '1rem', padding: '0.6rem 1.5rem', fontSize: '1rem',
              border: 'none', borderRadius: '6px', background: '#4a6cf7', color: '#fff', cursor: 'pointer',
            }}
          >
            Refresh Page
          </button>
        </div>
      );
    }
    return this.props.children;
  }
}