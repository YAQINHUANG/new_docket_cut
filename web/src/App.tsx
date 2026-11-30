import { useCallback, useEffect, useState } from "react";
import "./app.css";
import { AuthError, isApiBaseConfigured, listProjects } from "./api";
import { LoginPage } from "./LoginPage";
import { ProjectsPage } from "./ProjectsPage";
import { EditorPage } from "./EditorPage";
import { SettingsPanel } from "./SettingsPanel";
import { isNativePlatform } from "./native";
import { useLowBandwidth } from "./useLowBandwidth";

export default function App() {
  if (globalThis.isSecureContext) return <AppContent />;
  return (
    <div className="app-insecure">
      <p className="connection-notice">当前不是安全连接，添加到桌面和断网页面不可用</p>
      <AppContent />
    </div>
  );
}

function AppContent() {
  // null=正在用 cookie 探测会话；避免刷新后有有效 cookie 仍强制登录 (v5.5 P1-FE-1)
  const [authed, setAuthed] = useState<boolean | null>(null);
  const [projectId, setProjectId] = useState<number | null>(null);
  // v5.6 P1-FE-2: 网络错误不误判为未登录
  const [bootError, setBootError] = useState(false);
  const [bootRetry, setBootRetry] = useState(0);
  useLowBandwidth(authed === true && !bootError);
  const nativeNeedsBackend = isNativePlatform() && !isApiBaseConfigured();

  useEffect(() => {
    let cancelled = false;
    if (nativeNeedsBackend) {
      /* eslint-disable react-hooks/set-state-in-effect -- 原生壳未配置后端时必须立即进入登录态。 */
      setBootError(false);
      setAuthed(false);
      /* eslint-enable react-hooks/set-state-in-effect */
      return () => { cancelled = true; };
    }
    setBootError(false);
    listProjects()
      .then(() => {
        if (!cancelled) setAuthed(true);
      })
      .catch((e) => {
        if (cancelled) return;
        if (e instanceof AuthError) {
          setAuthed(false);
        } else {
          setBootError(true);
        }
      });
    return () => { cancelled = true; };
  }, [bootRetry, nativeNeedsBackend]);

  const handleLogout = useCallback(() => {
    setAuthed(false);
    setProjectId(null);
  }, []);

  if (bootError) {
    return (
      <div className="phone" role="alert">
        <p>网络错误，无法验证登录状态</p>
        <SettingsPanel />
        <button type="button" onClick={() => setBootRetry((n) => n + 1)} style={{ minHeight: 44 }}>
          重试
        </button>
      </div>
    );
  }
  if (authed === null) {
    return <div className="phone" role="status" aria-live="polite">加载中…</div>;
  }
  if (!authed) return <LoginPage onLoggedIn={() => setAuthed(true)} />;
  if (projectId == null) return <ProjectsPage onOpen={setProjectId} onLogout={handleLogout} />;
  return <EditorPage projectId={projectId} onBack={() => setProjectId(null)} />;
}
