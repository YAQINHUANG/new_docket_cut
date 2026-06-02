import { useState } from "react";
import "./app.css";
import { LoginPage } from "./LoginPage";
import { ProjectsPage } from "./ProjectsPage";
import { EditorPage } from "./EditorPage";

export default function App() {
  const [authed, setAuthed] = useState(false);
  const [projectId, setProjectId] = useState<number | null>(null);
  if (!authed) return <LoginPage onLoggedIn={() => setAuthed(true)} />;
  if (projectId == null) return <ProjectsPage onOpen={setProjectId} />;
  return <EditorPage projectId={projectId} onBack={() => setProjectId(null)} />;
}
