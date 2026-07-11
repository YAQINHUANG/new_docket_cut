import { useCallback, useEffect, useState } from "react";
import "./app.css";
import { AuthError, listProjects } from "./api";
import { LoginPage } from "./LoginPage";
import { ProjectsPage } from "./ProjectsPage";
import { EditorPage } from "./EditorPage";

export default function App() {
  // null=正在用 cookie 探测会话；避免刷新后有有效 cookie 仍强制登录 (v5.5 P1-FE-1)
  const [authed, setAuthed] = useState<boolean | null>(null);
  const [projectId, setProjectId] = useState<number | null>(null);
  // v5.6 P1-FE-2: 网络错误不误判为未登录
  const [bootError, setBootError] = useState(false);
  const [bootRetry, setBootRetry] = useState(0);

  useEffect(() => {
    let cancelled = false;
    setBootError(false);
    listProjects()
      .then(() => {
        // #region agent log
        fetch('http://127.0.0.1:7265/ingest/64104a82-6361-4e25-b909-29ba867002a8',{method:'POST',headers:{'Content-Type':'application/json','X-Debug-Session-Id':'804b7d'},body:JSON.stringify({sessionId:'804b7d',runId:'v5.6',hypothesisId:'H2',location:'App.tsx:sessionRestore',message:'session ok',data:{authed:true},timestamp:Date.now()})}).catch(()=>{});
        // #endregion
        if (!cancelled) setAuthed(true);
      })
      .catch((e) => {
        // #region agent log
        fetch('http://127.0.0.1:7265/ingest/64104a82-6361-4e25-b909-29ba867002a8',{method:'POST',headers:{'Content-Type':'application/json','X-Debug-Session-Id':'804b7d'},body:JSON.stringify({sessionId:'804b7d',runId:'v5.6',hypothesisId:'H2',location:'App.tsx:sessionRestore',message:'session fail',data:{isAuth:e instanceof AuthError,name:e instanceof Error?e.name:typeof e},timestamp:Date.now()})}).catch(()=>{});
        // #endregion
        if (cancelled) return;
        if (e instanceof AuthError) {
          setAuthed(false);
        } else {
          setBootError(true);
        }
      });
    return () => { cancelled = true; };
  }, [bootRetry]);

  const handleLogout = useCallback(() => {
    setAuthed(false);
    setProjectId(null);
  }, []);

  if (bootError) {
    return (
      <div className="phone" role="alert">
        <p>网络错误，无法验证登录状态</p>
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
