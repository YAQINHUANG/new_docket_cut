import { useEffect, useState, useCallback } from "react";
import type { ExportRecord } from "./api";
import { listExports, deleteExport, deleteAllExports } from "./api";

// 已导出项目管理：列出、播放、删除、全部删除（二次确认）。
export function ExportedList({ projectId, refreshKey }: { projectId: number; refreshKey?: number }) {
  const [items, setItems] = useState<ExportRecord[]>([]);

  const reload = useCallback(async () => {
    try {
      setItems(await listExports(projectId));
    } catch { /* 忽略 */ }
  }, [projectId]);

  useEffect(() => { reload(); }, [reload, refreshKey]);

  async function onDelete(eid: number) {
    await deleteExport(eid);
    reload();
  }
  async function onDeleteAll() {
    if (!window.confirm("确定删除该项目的全部导出文件？此操作不可恢复。")) return;
    await deleteAllExports(projectId);
    reload();
  }

  if (items.length === 0) return null;
  return (
    <div style={{ marginTop: 12 }}>
      <div className="row">
        <h4>已导出 ({items.length})</h4>
        <button style={{ marginLeft: "auto" }} onClick={onDeleteAll}>全部删除</button>
      </div>
      {items.map((e) => (
        <div key={e.id} style={{ borderTop: "1px solid #333", padding: "6px 0" }}>
          <div style={{ fontSize: 12, color: "#aaa", display: "flex", gap: 8 }}>
            <span>#{e.id}</span>
            <span>{e.status}</span>
            <span>{e.created_at?.replace("T", " ").replace("Z", "")}</span>
            <button style={{ marginLeft: "auto" }} onClick={() => onDelete(e.id)}>删除</button>
          </div>
          {e.status === "done" && e.file && (
            <video src={e.file} controls style={{ width: "100%", marginTop: 4, background: "#000" }} />
          )}
        </div>
      ))}
    </div>
  );
}
