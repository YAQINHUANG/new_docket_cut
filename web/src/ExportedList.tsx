import { useEffect, useState, useCallback, memo } from "react";
import type { ExportRecord } from "./api";
import { listExports, deleteExport, deleteAllExports, renameExport } from "./api";

// 已导出项目管理：列出、播放、删除、重命名、属性显示。
export const ExportedList = memo(function ExportedList({ projectId, refreshKey }: { projectId: number; refreshKey?: number }) {
  const [items, setItems] = useState<ExportRecord[]>([]);
  const [renamingId, setRenamingId] = useState<number | null>(null);
  const [renameVal, setRenameVal] = useState("");
  const [err, setErr] = useState("");

  const reload = useCallback(async () => {
    try {
      setItems(await listExports(projectId));
    } catch { /* 忽略 */ }
  }, [projectId]);

  useEffect(() => { reload(); }, [reload, refreshKey]);

  async function onDelete(eid: number) {
    try { await deleteExport(eid); setErr(""); reload(); }
    catch { setErr("删除失败"); }
  }
  async function onDeleteAll() {
    if (!window.confirm("确定删除该项目的全部导出文件？此操作不可恢复。")) return;
    try { await deleteAllExports(projectId); setErr(""); reload(); }
    catch { setErr("删除失败"); }
  }

  async function handleRename(eid: number) {
    const name = renameVal.replace(/\.mp4$/i, "");
    try { await renameExport(eid, name); setRenamingId(null); setErr(""); reload(); }
    catch { setErr("重命名失败"); }
  }

  if (items.length === 0) return null;
  return (
    <div style={{ marginTop: 12 }}>
      <div className="row">
        <h4>已导出 ({items.length})</h4>
        {err && <p style={{ color: "salmon", fontSize: 12 }}>{err}</p>}
        <button style={{ marginLeft: "auto" }} onClick={onDeleteAll}>全部删除</button>
      </div>
      {items.map((e) => {
        const params = parseExportParams(e.params);
        return (
        <div key={e.id} style={{ borderTop: "1px solid #333", padding: "6px 0" }}>
          {renamingId === e.id ? (
            <div style={{ display: "flex", gap: 4, marginBottom: 4 }}>
              <input value={renameVal} onChange={(e2) => setRenameVal(e2.target.value)}
                autoFocus onKeyDown={(e2) => e2.key === "Enter" && handleRename(e.id)} style={{ flex: 1, fontSize: 12 }} />
              <button onClick={() => handleRename(e.id)} style={{ fontSize: 11 }}>确定</button>
            </div>
          ) : (
            <div style={{ fontSize: 12, color: "#aaa" }}>
              {params && (
                <span>{params.out_w}×{params.out_h} · {params.fps}fps · {params.bitrate || "auto"} · {params.vcodec || "auto"}</span>
              )}
            </div>
          )}
          <div style={{ fontSize: 12, color: "#aaa", display: "flex", gap: 8, marginTop: 2 }}>
            <span>#{e.id}</span>
            <span>{e.status}</span>
            <span>{e.created_at?.replace("T", " ").replace("Z", "")}</span>
            {renamingId !== e.id && (
              <button onClick={() => { setRenamingId(e.id); setRenameVal(e.file?.split("/").pop()?.replace(/\.mp4$/i, "") ?? ""); }} style={{ fontSize: 11 }}>重命名</button>
            )}
            <button style={{ marginLeft: "auto" }} onClick={() => onDelete(e.id)}>删除</button>
          </div>
          {e.status === "done" && e.file && (
            <video src={e.file} controls style={{ width: "100%", marginTop: 4, background: "#000" }} />
          )}
        </div>
        );
      })}
    </div>
  );
});

function parseExportParams(s: string): { out_w?: number; out_h?: number; fps?: number; bitrate?: string; vcodec?: string; resolution?: string } | null {
  try { return JSON.parse(s); } catch { return null; }
}
