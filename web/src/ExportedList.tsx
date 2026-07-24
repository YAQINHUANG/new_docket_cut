import { useEffect, useState, useCallback, useRef, memo } from "react";
import type { ExportRecord } from "./api";
import { listExports, deleteExport, deleteAllExports, renameExport, exportFileURL } from "./api";
import { formatError } from "./utils/formatError";

// 二次点击确认复位的自动复位延时（ms）
const CONFIRM_RESET_MS = 3000;

/** v5.16: 导出 status → 中文短标签 */
const EXPORT_STATUS_LABEL: Record<string, string> = {
  done: "完成",
  failed: "失败",
  cancelled: "已取消",
  running: "进行中",
};

const EXPORT_ERROR_SHORT: Record<string, string> = {
  cancelled: "已取消",
  timeout: "超时",
  oom: "内存不足",
  codec: "编码失败",
  io: "磁盘/IO",
  probe: "源损坏",
  panic: "异常崩溃",
  interrupted: "异常中断",
  unknown: "未知错误",
};

// 已导出项目管理：列出、播放、删除、重命名、属性显示、回退编辑(F-04)。
export const ExportedList = memo(function ExportedList({ projectId, refreshKey, onBackToEdit }: { projectId: number; refreshKey?: number; onBackToEdit?: (projectId: number) => void }) {
  const [items, setItems] = useState<ExportRecord[]>([]);
  const [renamingId, setRenamingId] = useState<number | null>(null);
  const [renameVal, setRenameVal] = useState("");
  const [err, setErr] = useState("");
  // v5.16: 行内展开 last_error 详情
  const [detailId, setDetailId] = useState<number | null>(null);
  // 删除全部：二次点击确认模式，避免使用 window.confirm
  // 第一次点击 → confirmAll=true 显示"再次点击确认"，3 秒后自动复位
  const [confirmAll, setConfirmAll] = useState(false);
  const confirmAllTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);
  const reqIdRef = useRef(0);

  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);

  const reload = useCallback(async () => {
    const reqId = ++reqIdRef.current;
    try {
      const list = await listExports(projectId);
      // v4.9 P2-FE-1: 卸载/切换项目后不覆盖 state
      if (!mountedRef.current || reqId !== reqIdRef.current) return;
      setItems(list);
    } catch { /* 忽略 */ }
  }, [projectId]);

  useEffect(() => { reload(); }, [reload, refreshKey]);
  useEffect(() => () => { if (confirmAllTimerRef.current) clearTimeout(confirmAllTimerRef.current); }, []);

  // 对抗性审查 B2：projectId 同挂载切换时复位 confirmAll，避免切到新项目后
  // 残留的「再次点击确认」态导致误删新项目的全部导出(静默数据丢失)。
  useEffect(() => { setConfirmAll(false); setDetailId(null); }, [projectId]);

  async function onDelete(eid: number) {
    try { await deleteExport(eid); setErr(""); reload(); }
    catch (e) { setErr(formatError("删除失败", "导出记录删除失败。建议：刷新页面后重试。", e)); }
  }
  function onDeleteAllClick() {
    if (!confirmAll) {
      // 第一次点击：进入确认态，3 秒后自动复位
      setConfirmAll(true);
      if (confirmAllTimerRef.current) clearTimeout(confirmAllTimerRef.current);
      confirmAllTimerRef.current = setTimeout(() => setConfirmAll(false), CONFIRM_RESET_MS);
      return;
    }
    // 第二次点击：执行删除
    setConfirmAll(false);
    if (confirmAllTimerRef.current) clearTimeout(confirmAllTimerRef.current);
    deleteAllExports(projectId).then(() => { setErr(""); reload(); }).catch((e) => setErr(formatError("删除失败", "全部删除失败。建议：刷新页面后重试，或检查记录是否被占用。", e)));
  }

  async function handleRename(eid: number) {
    const name = renameVal.replace(/\.mp4$/i, "");
    try { await renameExport(eid, name); setRenamingId(null); setErr(""); reload(); }
    catch (e) { setErr(formatError("重命名失败", "导出记录重命名失败。建议：刷新页面后重试。", e)); }
  }

  // items 变空时重置 confirmAll 状态，避免 refreshKey 触发 reload 后残留确认态（移到 useEffect 避免 render 阶段副作用）
  useEffect(() => {
    if (items.length === 0 && confirmAll) {
      setConfirmAll(false);
      if (confirmAllTimerRef.current) { clearTimeout(confirmAllTimerRef.current); confirmAllTimerRef.current = null; }
    }
  }, [items.length, confirmAll]);

  if (items.length === 0) return null;
  return (
    <div style={{ marginTop: 12 }}>
      <div className="row">
        <h4>已导出 ({items.length})</h4>
        {err && <p role="status" aria-live="polite" style={{ color: "var(--color-error)", fontSize: 12 }}>{err}</p>}
        <button style={{ marginLeft: "auto", color: confirmAll ? "var(--color-viz-delete)" : undefined }} onClick={onDeleteAllClick} title={confirmAll ? "再次点击确认删除全部导出文件" : "删除该项目的全部导出文件"}>{confirmAll ? "再次点击确认" : "全部删除"}</button>
      </div>
      {items.map((e) => {
        const params = parseExportParams(e.params);
        const statusLabel = EXPORT_STATUS_LABEL[e.status] ?? e.status;
        const timeStr = (e.finished_at || e.created_at)?.replace("T", " ").replace("Z", "") ?? "";
        const showPct = e.status !== "done" && typeof e.progress === "number";
        const errShort = e.status === "failed" && e.error_code
          ? (EXPORT_ERROR_SHORT[e.error_code] ?? e.error_code)
          : "";
        return (
        <div key={e.id} style={{ borderTop: "1px solid var(--color-border)", padding: "6px 0" }}>
          {renamingId === e.id ? (
            <div style={{ display: "flex", gap: 4, marginBottom: 4 }}>
              <input value={renameVal} onChange={(e2) => setRenameVal(e2.target.value)}
                autoFocus onKeyDown={(e2) => e2.key === "Enter" && handleRename(e.id)} style={{ flex: 1, fontSize: 16 }} />
              <button onClick={() => handleRename(e.id)} style={{ fontSize: 11 }}>确定</button>
            </div>
          ) : (
            <div style={{ fontSize: 12, color: "var(--color-text-muted)" }}>
              {params && (
                <span>{params.out_w}×{params.out_h} · {params.fps}fps · {params.bitrate || "自动"} · {params.vcodec || "自动"}</span>
              )}
            </div>
          )}
          {/* v5.16 P0-3: #id · status · progress% · finished_at/created_at */}
          <div style={{ fontSize: 12, color: "var(--color-text-muted)", display: "flex", flexWrap: "wrap", gap: 8, marginTop: 2, alignItems: "center" }}>
            <span>#{e.id}</span>
            <span data-testid={`export-status-${e.id}`}>{statusLabel}</span>
            {showPct && <span data-testid={`export-progress-${e.id}`}>{Math.round((e.progress ?? 0) * 100)}%</span>}
            {errShort && <span data-testid={`export-errcode-${e.id}`} style={{ color: "var(--color-error)" }}>{errShort}</span>}
            <span data-testid={`export-time-${e.id}`}>{timeStr}</span>
            {e.status === "failed" && e.last_error && (
              <button
                type="button"
                aria-expanded={detailId === e.id}
                aria-controls={`export-hist-detail-${e.id}`}
                onClick={() => setDetailId((id) => id === e.id ? null : e.id)}
                style={{ fontSize: 11, minHeight: 44, padding: "4px 8px" }}
              >
                {detailId === e.id ? "收起" : "详情"}
              </button>
            )}
            {renamingId !== e.id && (
              <button onClick={() => { setRenamingId(e.id); setRenameVal(e.file?.split("/").pop()?.replace(/\.mp4$/i, "") ?? ""); }} style={{ fontSize: 11 }}>重命名</button>
            )}
            {onBackToEdit && (
              <button onClick={() => onBackToEdit(projectId)} style={{ fontSize: 11, minHeight: 44 }} aria-label="回退编辑">回退编辑</button>
            )}
            <button style={{ marginLeft: "auto" }} onClick={() => onDelete(e.id)}>删除</button>
          </div>
          {detailId === e.id && e.last_error && (
            <pre
              id={`export-hist-detail-${e.id}`}
              role="region"
              aria-label="错误详情"
              style={{ marginTop: 4, padding: 6, background: "var(--color-surface)", fontSize: 11, color: "var(--color-text-muted)", whiteSpace: "pre-wrap", wordBreak: "break-all" }}
            >
              {e.last_error}
            </pre>
          )}
          {e.status === "done" && e.file && (
            <video src={exportFileURL(e.file)} controls style={{ width: "100%", marginTop: 4, background: "var(--color-bg)" }} />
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
