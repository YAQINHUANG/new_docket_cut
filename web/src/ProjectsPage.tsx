import { useEffect, useState } from "react";
import type { Project } from "./api";
import { listProjects, createProject, renameProject, duplicateProject, deleteProject } from "./api";

export function ProjectsPage({ onOpen }: { onOpen: (id: number) => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [err, setErr] = useState("");
  async function refresh() {
    try { setProjects(await listProjects()); }
    catch { setErr("加载项目失败"); }
  }
  useEffect(() => { refresh(); }, []);
  async function create() {
    if (!name) return;
    try {
      await createProject(name); setName(""); setErr(""); refresh();
    } catch { setErr("创建失败"); }
  }

  async function handleRename(p: Project) {
    try {
      await renameProject(p.id, editName);
      setEditingId(null); setErr(""); refresh();
    } catch { setErr("重命名失败"); }
  }

  async function handleDuplicate(p: Project) {
    try { await duplicateProject(p.id); setErr(""); refresh(); }
    catch { setErr("复制失败"); }
  }

  async function handleDelete(p: Project) {
    if (!confirm(`确定删除项目「${p.name}」？此操作不可撤销。`)) return;
    try { await deleteProject(p.id); setErr(""); refresh(); }
    catch { setErr("删除失败"); }
  }

  return (
    <div className="phone">
      <h2>项目</h2>
      {err && <p style={{ color: "salmon", fontSize: 13 }}>{err}</p>}
      <div className="row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && create()} />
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
