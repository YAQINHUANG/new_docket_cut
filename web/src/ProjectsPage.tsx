import { useEffect, useState } from "react";
import type { Project } from "./api";
import { listProjects, createProject } from "./api";

export function ProjectsPage({ onOpen }: { onOpen: (id: number) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  async function refresh() { setProjects(await listProjects()); }
  useEffect(() => { refresh(); }, []);
  async function create() {
    if (!name) return;
    await createProject(name); setName(""); refresh();
  }
  return (
    <div className="phone">
      <h2>项目</h2>
      <div className="row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)} />
        <button onClick={create}>新建</button>
      </div>
      {projects.map((p) => (
        <div key={p.id} className="list-item" onClick={() => onOpen(p.id)}>{p.name}</div>
      ))}
    </div>
  );
}
