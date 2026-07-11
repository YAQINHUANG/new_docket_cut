import { useEffect, useState } from "react";
import "./app.css";
import { listProjects } from "./api";
import { LoginPage } from "./LoginPage";
import { ProjectsPage } from "./ProjectsPage";
import { EditorPage } from "./EditorPage";

export default function App() {
  // null=正在用 cookie 探测会话；避免刷新后有有效 cookie 仍强制登录 (v5.5 P1-FE-1)
  const [authed, setAuthed] = useState<boolean | null>(null);
  const [projectId, setProjectId] = useState<number | null>(null);

  useEffect(() => {
    let cancelled = false;
    listProjects()
      .then(() => {
        // #region agent log
        fetch('http://127.0.0.1:7265/ingest/64104a82-6361-4e25-b909-29ba867002a8',{method:'POST',headers:{'Content-Type':'application/json','X-Debug-Session-Id':'804b7d'},body:JSON.stringify({sessionId:'804b7d',runId:'v5.5',hypothesisId:'H2',location:'App.tsx:sessionRestore',message:'session restore ok',data:{authed:true},timestamp:Date.now()})}).catch(()=>{});
        // #endregion
        if (!cancelled) setAuthed(true);
      })
      .catch(() => {
        // #region agent log
        fetch('http://127.0.0.1:7265/ingest/64104a82-6361-4e25-b909-29ba867002a8',{method:'POST',headers:{'Content-Type':'application/json','X-Debug-Session-Id':'804b7d'},body:JSON.stringify({sessionId:'804b7d',runId:'v5.5',hypothesisId:'H2',location:'App.tsx:sessionRestore',message:'session restore fail→login',data:{authed:false},timestamp:Date.now()})}).catch(()=>{});
        // #endregion
        if (!cancelled) setAuthed(false);
      });
    return () => { cancelled = true; };
  }, []);

  if (authed === null) {
    return <div className="phone" role="status" aria-live="polite">加载中…</div>;
  }
  if (!authed) return <LoginPage onLoggedIn={() => setAuthed(true)} />;
  if (projectId == null) return <ProjectsPage onOpen={setProjectId} />;
  return <EditorPage projectId={projectId} onBack={() => setProjectId(null)} />;
}
