import { useEffect, useState, useRef } from "react";
import type { Project } from "./api";
import { listProjects, listArchivedProjects, createProject, renameProject, duplicateProject, deleteProject, restoreProject, logout } from "./api";
import { formatError } from "./utils/formatError";

export function ProjectsPage({ onOpen, onLogout }: { onOpen: (id: number) => void; onLogout?: () => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [archived, setArchived] = useState<Project[]>([]);
  const [name, setName] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [err, setErr] = useState("");
  const [cleanupNotice, setCleanupNotice] = useState("");
  const [confirmingId, setConfirmingId] = useState<number | null>(null);
  const changeInFlight = useRef(false);
  const [changing, setChanging] = useState(false);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  async function refresh() {
    try {
      const [list, archivedList] = await Promise.all([listProjects(), listArchivedProjects()]);
      // v5.0 P2-FE-1: 卸载后不 setState
      if (!mountedRef.current) return;
      setProjects(list);
      setArchived(archivedList);
    } catch (e) {
      if (!mountedRef.current) return;
      setErr(formatError("加载项目失败", "项目列表加载失败。建议：刷新页面后重试。", e));
    }
  }
  useEffect(() => {
    // 列表由远端 API 驱动，首次挂载必须主动拉取。
    // eslint-disable-next-line react-hooks/set-state-in-effect -- refresh 内部根据异步结果更新列表/错误状态。
    refresh();
  }, []);
  async function create() {
    if (!name) return;
    try {
      await createProject(name);
      if (!mountedRef.current) return;
      setName(""); setErr(""); refresh();
    } catch (e) {
      if (!mountedRef.current) return;
      setErr(formatError("创建失败", "项目创建失败。建议：检查项目名称是否重复，或稍后重试。", e));
    }
  }

  async function handleRename(p: Project) {
    try {
      await renameProject(p.id, editName);
      if (!mountedRef.current) return;
      setEditingId(null); setErr(""); refresh();
    } catch (e) {
      if (!mountedRef.current) return;
      setErr(formatError("重命名失败", "项目重命名失败。建议：刷新页面后重试，或检查名称是否重复。", e));
    }
  }

  async function handleDuplicate(p: Project) {
    try {
      await duplicateProject(p.id);
      if (!mountedRef.current) return;
      setErr(""); refresh();
    } catch (e) {
      if (!mountedRef.current) return;
      setErr(formatError("复制失败", "项目复制失败。建议：稍后重试，或检查磁盘空间。", e));
    }
  }

  async function changeArchive(p: Project, remove: boolean) {
    if (changeInFlight.current) return;
    changeInFlight.current = true;
    setChanging(true);
    setConfirmingId(null);
    setCleanupNotice("");
    setErr("");
    try {
      await (remove ? deleteProject(p.id) : restoreProject(p.id));
      if (!mountedRef.current) return;
      setCleanupNotice(remove ? "项目已移出列表，可在已移出的项目中恢复。" : "项目已恢复。");
    } catch (e) {
      if (mountedRef.current) {
        setErr(formatError("操作结果待核对", "请查看刷新后的项目列表和已移出的项目。", e));
      }
    } finally {
      if (mountedRef.current) await refresh();
      changeInFlight.current = false;
      if (mountedRef.current) setChanging(false);
    }
  }

  async function handleLogout() {
    try {
      await logout();
    } catch { /* 即使失败也清本地会话态 */ }
    if (!mountedRef.current) return;
    onLogout?.();
  }

  return (
    <div className="phone">
      <div className="row" style={{ justifyContent: "space-between", alignItems: "center" }}>
        <h2 style={{ margin: 0 }}>项目</h2>
        {onLogout && (
          <button type="button" onClick={handleLogout} title="退出登录" style={{ fontSize: 12, minHeight: 44 }}>
            退出
          </button>
        )}
      </div>
      {cleanupNotice && <p role="status">{cleanupNotice}</p>}
      {err && <p role="status" aria-live="polite" style={{ color: "var(--color-error)", fontSize: 13 }}>{err}</p>}
      <div className="row project-create-row">
        <input placeholder="新项目名" value={name} onChange={(e) => setName(e.target.value)}
          onKeyDown={(e) => e.key === "Enter" && create()} />
        <button onClick={create} title="创建新项目">新建</button>
      </div>
      {projects.map((p) => (
        <div key={p.id} className="list-item" style={{ display: "flex", alignItems: "center", gap: 6 }}>
          {editingId === p.id ? (
            <>
              <input value={editName} onChange={(e) => setEditName(e.target.value)} autoFocus
                onKeyDown={(e) => e.key === "Enter" && handleRename(p)} style={{ flex: 1 }} />
              <button onClick={() => handleRename(p)} style={{ fontSize: 11 }} title="确认重命名">确定</button>
            </>
          ) : (
            <>
              <span style={{ flex: 1, cursor: "pointer" }} onClick={() => onOpen(p.id)}>{p.name}</span>
              <button onClick={() => { setEditingId(p.id); setEditName(p.name); }} style={{ fontSize: 11 }} title="重命名项目">重命名</button>
              <button onClick={() => handleDuplicate(p)} style={{ fontSize: 11 }} title="复制项目">复制</button>
              {confirmingId === p.id ? (
                <>
                  <span role="status" style={{fontSize:11}}>可恢复项目，素材及编辑历史会保留。</span>
                  <button type="button" disabled={changing} onClick={() => void changeArchive(p, true)}>确认移出</button>
                  <button type="button" onClick={() => setConfirmingId(null)}>取消</button>
                </>
              ) : (
                <button type="button" disabled={changing} onClick={() => setConfirmingId(p.id)} title="移出项目列表">移出列表</button>
              )}
            </>
          )}
        </div>
      ))}
      {archived.length > 0 && (
        <details>
          <summary>已移出的项目 ({archived.length})</summary>
          {archived.map((p) => (
            <div key={p.id} className="list-item">
              <span>{p.name}</span>
              <button type="button" disabled={changing} onClick={() => void changeArchive(p, false)}>恢复项目</button>
            </div>
          ))}
        </details>
      )}
    </div>
  );
}
