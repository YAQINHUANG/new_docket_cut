import { useEffect, useState } from "react";
import type { Project } from "./api";
import { listProjects, createProject, renameProject, duplicateProject, deleteProject } from "./api";

export function ProjectsPage({ onOpen }: { onOpen: (id: number) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  async function refresh() { setProjects(await listProjects()); }
  useEffect(() => { refresh(); }, []);
  async function create() {
    if (!name) return;
    await createProject(name); setName(""); refresh();
  }

  async function handleRename(p: Project) {
    await renameProject(p.id, editName);
    setEditingId(null); refresh();
  }

  async function handleDuplicate(p: Project) {
    await duplicateProject(p.id); refresh();
  }

  async function handleDelete(p: Project) {
    if (!confirm(`确定删除项目「${p.name}」？此操作不可撤销。`)) return;
    await deleteProject(p.id); refresh();
  }

  return (
    <div className="phone">
      <h2>项目</h2>
      <div className="row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)} />
        <button onClick={create}>新建</button>
      </div>
      {projects.map((p) => (
        <div key={p.id} className="list-item" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {editingId === p.id ? (
            <>
              <input value={editName} onChange={(e) => setEditName(e.target.value)} autoFocus
                onKeyDown={(e) => e.key === "Enter" && handleRename(p)} style={{ flex: 1 }} />
              <button onClick={() => handleRename(p)} style={{ fontSize: 11 }}>确定</button>
            </>
          ) : (
            <>
              <span style={{ flex: 1, cursor: "pointer" }} onClick={() => onOpen(p.id)}>{p.name}</span>
              <button onClick={() => { setEditingId(p.id); setEditName(p.name); }} style={{ fontSize: 11 }}>重命名</button>
              <button onClick={() => handleDuplicate(p)} style={{ fontSize: 11 }}>复制</button>
              <button onClick={() => handleDelete(p)} style={{ fontSize: 11, color: "#c4452b" }}>删除</button>
            </>
          )}
        </div>
      ))}
    </div>
  );
}
