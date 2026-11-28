import { useEffect, useState, useRef } from "react";
import type { Project } from "./api";
import { listProjects, createProject, renameProject, duplicateProject, deleteProject, logout } from "./api";
import { formatError } from "./utils/formatError";
import { formatCleanupDelete } from "./utils/cleanupStatus";

// 二次点击确认复位的自动复位延时（ms）
const CONFIRM_RESET_MS = 3000;

export function ProjectsPage({ onOpen, onLogout }: { onOpen: (id: number) => void; onLogout?: () => void }) {
  const [projects, setProjects] = useState<Project[]>([]);
  const [name, setName] = useState("");
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editName, setEditName] = useState("");
  const [err, setErr] = useState("");
  const [cleanupNotice, setCleanupNotice] = useState("");
  // 删除项目：二次点击确认模式，避免使用 window.confirm
  // confirmingId 记录当前在确认态的项目 id，3 秒后自动复位
  const [confirmingId, setConfirmingId] = useState<number | null>(null);
  const confirmTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (confirmTimerRef.current) clearTimeout(confirmTimerRef.current);
    };
  }, []);

  async function refresh() {
    try {
      const list = await listProjects();
      // v5.0 P2-FE-1: 卸载后不 setState
      if (!mountedRef.current) return;
      setProjects(list);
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
  // projects 列表变化后，若 confirmingId 指向的项目已不存在（如被其他途径删除），清理确认态避免 state 泄漏
  useEffect(() => {
    if (confirmingId !== null && !projects.some((p) => p.id === confirmingId)) {
      // eslint-disable-next-line react-hooks/set-state-in-effect -- 删除或外部刷新后清理失效的确认态。
      setConfirmingId(null);
      if (confirmTimerRef.current) { clearTimeout(confirmTimerRef.current); confirmTimerRef.current = null; }
    }
  }, [projects, confirmingId]);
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

  function handleDeleteClick(p: Project) {
    if (confirmingId !== p.id) {
      // 第一次点击：进入确认态，3 秒后自动复位
      setConfirmingId(p.id);
      if (confirmTimerRef.current) clearTimeout(confirmTimerRef.current);
      confirmTimerRef.current = setTimeout(() => setConfirmingId(null), CONFIRM_RESET_MS);
      return;
    }
    // 第二次点击：执行删除
    setConfirmingId(null);
    if (confirmTimerRef.current) clearTimeout(confirmTimerRef.current);
    setCleanupNotice("");
    deleteProject(p.id).then((result) => {
      if (!mountedRef.current) return;
      setErr("");
      setCleanupNotice(formatCleanupDelete(result, "项目"));
      refresh();
    }).catch((e) => {
      if (!mountedRef.current) return;
      setErr(formatError("删除失败", "项目删除失败。建议：检查项目是否被其他设备占用，或稍后重试。", e));
    });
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
              <button
                onClick={() => handleDeleteClick(p)}
                style={{ fontSize: 11, color: "var(--color-error)", fontWeight: confirmingId === p.id ? "bold" : "normal" }}
                title={confirmingId === p.id ? "再次点击确认删除" : "删除项目"}
              >{confirmingId === p.id ? "确认删除" : "删除"}</button>
              {confirmingId === p.id && <span role="status" style={{fontSize:11}}>
                删除项目后无法从编辑历史恢复；无引用的受管文件可能永久删除。
              </span>}
            </>
          )}
        </div>
      ))}
    </div>
  );
}
