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
      .then(() => { if (!cancelled) setAuthed(true); })
      .catch(() => { if (!cancelled) setAuthed(false); });
    return () => { cancelled = true; };
  }, []);

  if (authed === null) {
    return <div className="phone" role="status" aria-live="polite">加载中…</div>;
  }
  if (!authed) return <LoginPage onLoggedIn={() => setAuthed(true)} />;
  if (projectId == null) return <ProjectsPage onOpen={setProjectId} />;
  return <EditorPage projectId={projectId} onBack={() => setProjectId(null)} />;
}
