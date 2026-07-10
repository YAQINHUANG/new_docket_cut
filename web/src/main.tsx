import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { ErrorBoundary } from './ErrorBoundary'
import { initApiBaseFromStorage, setApiBase } from './api'
import { isNativePlatform, getNativePref, setNativePref, setStatusBarStyle } from './native'

// v1.6 L-11 阻塞式 bootstrap：原生壳先从 Preferences 恢复 apiBase，再 render（P-3.3/P-3.4 修复）
// v1.7 切片56 修复：
//   P0-PERF-1: Promise.race 超时保护（500ms），避免原生桥接卡死导致白屏
//   P1-CORR-2: 双写一致性（不一致时优先信任 localStorage，因用户最新输入先写 localStorage）
//   P1-CORR-3: await setNativePref 回写，避免 fire-and-forget 写写竞态
//   P1-PERF-7: localStorage 重复写优化（双方一致时仅 setApiBase，不重复写）
//   P2-CORR-8: 非空断言防御（#root 元素不存在时 console.error 并退出）
// 导出 bootstrap 供测试直接调用（审核 P1-5 修复：避免 main.test.tsx 使用 vi.resetModules 污染模块缓存）
const BOOTSTRAP_TIMEOUT_MS = 500;

// v1.9 切片63: bootstrap 重入保护（P2-CORR-7）
// 模块级标志位：bootstrap 在生产环境由 main.tsx 末尾自动调用一次，但 HMR/路由错误兜底/原生壳事件可能重复触发
// 重复调用会创建多个 React Root 并 render 多份 <App />，导致事件监听器泄漏、状态混乱
let bootstrapped = false;

// v1.7 切片58: 日志脱敏（审核 P1-1: bootstrap 错误日志不应打印完整错误对象到 logcat）
function sanitizeError(e: unknown): string {
  return e instanceof Error ? e.name : typeof e;
}

export async function bootstrap() {
  // P2-CORR-7: 重入保护——已 bootstrap 过则直接返回，避免重复 render
  if (bootstrapped) return;
  bootstrapped = true;
  // P0-PERF-1: Promise.race 超时保护，原生桥接卡死时 500ms 后强制 render 防白屏
  try {
    await Promise.race([
      setupApiBase(),
      new Promise<void>((resolve) => setTimeout(resolve, BOOTSTRAP_TIMEOUT_MS)),
    ]);
  } catch (e) {
    console.warn('bootstrap setup failed:', sanitizeError(e));
  }

  // v1.7 切片58: 状态栏沉浸式 fire-and-forget（不阻塞首屏渲染，审核 P1-1 修复）
  setStatusBarStyle().catch((e) => console.warn('setStatusBarStyle failed:', sanitizeError(e)));
  // P2-CORR-8: 非空断言防御
  const rootEl = document.getElementById('root');
  if (!rootEl) {
    console.error('bootstrap: #root element not found, cannot render');
    // v1.9 切片65 审核 P2-CORR-1: #root 不存在时未创建 React Root，重置 bootstrapped 允许后续 DOM 就绪后重试
    bootstrapped = false;
    return;
  }
  // v4.1 P1-ERR-BOUNDARY-1: ErrorBoundary 包裹 App，防止未捕获渲染异常导致白屏
  createRoot(rootEl).render(
    <StrictMode>
      <ErrorBoundary>
        <App />
      </ErrorBoundary>
    </StrictMode>,
  );
}

// v1.9 切片63: 测试专用 reset（P2-CORR-7 配套）
// 模块级 bootstrapped 标志位在测试间需重置，否则首个测试后所有 bootstrap() 调用都会被短路
// 仅在测试环境生效，生产环境调用为 no-op
export function __resetBootstrapForTest(): void {
  if (import.meta.env.TEST) {
    bootstrapped = false;
  }
}

// 原生壳 apiBase 恢复 + 双写一致性修复（P1-CORR-2/P1-CORR-3/P1-PERF-7）
async function setupApiBase(): Promise<void> {
  if (isNativePlatform()) {
    try {
      // P1-CORR-2: 不一致时优先信任 localStorage（用户最新输入先写 localStorage）
      let localV: string | null = null;
      try { localV = localStorage.getItem('apiBase'); } catch { /* 静默降级 */ }
      let nativeV: string | null = null;
      try { nativeV = await getNativePref('apiBase'); } catch (e) {
        console.warn('bootstrap getNativePref failed:', sanitizeError(e));
      }

      if (localV && !nativeV) {
        // localStorage 有值，Preferences 为空：回写 Preferences 修复不一致
        // P1-CORR-3: await 写入而非 fire-and-forget，避免写写竞态
        try { await setNativePref('apiBase', localV); } catch { /* 静默降级，不阻塞启动 */ }
        setApiBase(localV);
      } else if (nativeV && !localV) {
        // Preferences 有值，localStorage 为空：同步到 localStorage（P1-PERF-7: 仅写一次）
        try { localStorage.setItem('apiBase', nativeV); } catch { /* 静默降级 */ }
        setApiBase(nativeV);
      } else if (localV && nativeV && localV !== nativeV) {
        // 双方都有值但不一致：优先信任 localStorage（用户最新输入）
        // Preferences 旧值可能由 SettingsPanel.save 异步写入延迟导致
        try { await setNativePref('apiBase', localV); } catch { /* 静默降级 */ }
        setApiBase(localV);
      } else if (localV) {
        // P1-PERF-7: 双方一致，仅设置 apiBase，避免重复写 localStorage
        setApiBase(localV);
      }
    } catch (e) {
      console.warn('bootstrap native setup failed:', sanitizeError(e));
    }
  } else {
    // 浏览器：保持现有同步读取 localStorage（PWA 同源行为不变）
    initApiBaseFromStorage();
  }
}

// 仅在生产环境自动调用 bootstrap（测试环境由 main.test.tsx 显式调用，避免加载时副作用污染其他测试文件）
if (!import.meta.env.TEST) {
  bootstrap();
}
