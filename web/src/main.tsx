import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import './index.css'
import App from './App.tsx'
import { initApiBaseFromStorage, setApiBase } from './api'
import { isNativePlatform, getNativePref, setNativePref } from './native'

// v1.6 L-11 阻塞式 bootstrap：原生壳先从 Preferences 恢复 apiBase，再 render（P-3.3/P-3.4 修复）
// 浏览器：保持现有同步读取 localStorage（PWA 同源行为不变）
// 原生壳：await getNativePref + setApiBase，避免 50ms 窗口 apiBase="" 误判离线
// 双写一致性修复（审核 P1-1）：Preferences 为空时回退 localStorage + 回写 Preferences
// 导出 bootstrap 供测试直接调用（审核 P1-5 修复：避免 main.test.tsx 使用 vi.resetModules 污染模块缓存）
export async function bootstrap() {
  if (isNativePlatform()) {
    // 原生壳：优先从 Preferences 读取，为空时回退 localStorage（双写一致性修复 P1-1）
    try {
      let v = await getNativePref('apiBase');
      if (!v) {
        // Preferences 为空时回退 localStorage（SettingsPanel.save 已同步写入）
        try { v = localStorage.getItem('apiBase'); } catch { /* 静默降级 */ }
        if (v) {
          // 回写 Preferences 修复不一致（SettingsPanel.save 的异步写入可能未完成）
          setNativePref('apiBase', v).catch(() => { /* 静默降级，不阻塞启动 */ });
        }
      }
      if (v) {
        try { localStorage.setItem('apiBase', v); } catch { /* 静默降级 */ }
        setApiBase(v); // 显式同步设置 apiBase 模块变量（P-3.3 修复）
      }
    } catch (e) {
      console.warn('bootstrap getNativePref failed:', e);
    }
  } else {
    // 浏览器：保持现有同步读取 localStorage（PWA 同源行为不变）
    initApiBaseFromStorage();
  }
  // 渲染（此时 apiBase 已正确设置，避免 50ms 窗口误判离线）
  createRoot(document.getElementById('root')!).render(
    <StrictMode>
      <App />
    </StrictMode>,
  );
}

// 仅在生产环境自动调用 bootstrap（测试环境由 main.test.tsx 显式调用，避免加载时副作用污染其他测试文件）
if (!import.meta.env.TEST) {
  bootstrap();
}
