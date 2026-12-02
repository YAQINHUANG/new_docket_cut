import { useEffect, useLayoutEffect, useState, useCallback, useRef, memo } from "react";
import type { ExportDeletion, ExportRecord } from "./api";
import { listExports, deleteExport, deleteAllExports, renameExport, exportFileURL } from "./api";
import { formatError } from "./utils/formatError";
const DELETION_LABEL: Record<ExportDeletion["outcome"], string> = {
  deleted: "文件和记录已永久删除",
  protected: "受保护，记录已保留",
  missing: "文件原本不在，记录已保留",
  pending: "待恢复，记录已保留",
  failed: "清理失败，记录已保留",
};
const FILE_ISSUE_LABEL: Record<NonNullable<ExportRecord["file_issue"]>, string> = {
  file_absent: "成片文件已移走，原记录已保留。",
  file_changed: "成片已移走或更换，原记录和现有文件已保留。",
  ownership_unverified: "旧版成片缺少完整核对记录，请核对画面后使用。文件已保留。",
};

function deletionLabel(result: ExportDeletion) {
  if (result.reason === "target_changed") return "目标已变化，未执行清理";
  if (result.reason === "active_export") return "导出仍在运行，记录已保留";
  if (result.reason === "shared_reference") return "仍有项目使用此文件，文件和记录已保留。";
  if (result.reason === "references_unavailable") return "有素材暂时无法核对。请恢复素材盘连接后重试。";
  if (result.reason === "manual_cleanup_storage") {
    const location = result.relative_path ? `数据目录中的 ${result.relative_path}。` : "";
    return `此存储上的成片请在 NAS 文件管理中核对后手工清理。${location}文件和记录已保留。`;
  }
  if (result.reason === "file_changed" || result.reason === "ownership_unverified") return FILE_ISSUE_LABEL[result.reason];
  return DELETION_LABEL[result.outcome];
}

function exportDisplayName(record: ExportRecord) {
  return record.display_name || record.file.split("/").pop() || "";
}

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
  insufficient_space: "数据盘空间不足",
  probe: "源损坏",
  panic: "异常崩溃",
  interrupted: "异常中断",
  registration_pending: "成片待登记",
  proxy_consent_required: "待确认使用代理",
  source_changed: "原视频已变化",
  unknown: "未知错误",
};

type ExportedListProps = {
  projectId: number;
  refreshKey?: number;
  readOnly?: boolean;
  onBackToEdit?: (projectId: number) => void;
  onDeleted?: (ids: number[]) => void;
};

// 各项目持有独立的列表、确认态和异步操作结果。
export const ExportedList = memo(function ExportedList(props: ExportedListProps) {
  return <ProjectExportedList key={props.projectId} {...props} />;
});

function ProjectExportedList({ projectId, refreshKey, readOnly = false, onBackToEdit, onDeleted }: ExportedListProps) {
  const [items, setItems] = useState<ExportRecord[]>([]);
  const [renamingId, setRenamingId] = useState<number | null>(null);
  const [renameVal, setRenameVal] = useState("");
  const [err, setErr] = useState("");
  const [deletions, setDeletions] = useState<ExportDeletion[]>([]);
  const [recent, setRecent] = useState<ExportDeletion[]>([]);
  const [confirmation, setConfirmation] = useState<{ records: ExportRecord[]; bulk: boolean } | null>(null);
  const [deleting, setDeleting] = useState(false);
  const deletionInFlight = useRef(false);
  // v5.16: 行内展开 last_error 详情
  const [detailId, setDetailId] = useState<number | null>(null);
  const mountedRef = useRef(false);
  const reqIdRef = useRef(0);

  useLayoutEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
    };
  }, []);

  const reload = useCallback(async () => {
    if (!mountedRef.current) return;
    const reqId = ++reqIdRef.current;
    setDeletions((current) => current.filter((result) => result.reason !== "manual_cleanup_storage"));
    try {
      const list = await listExports(projectId);
      // v4.9 P2-FE-1: 卸载/切换项目后不覆盖 state
      if (!mountedRef.current || reqId !== reqIdRef.current) return;
      setItems(list.exports ?? []);
      setDeletions(list.deletions ?? []);
      return list;
    } catch {
      return false;
    }
  }, [projectId]);

  useEffect(() => {
    let active = true;
    queueMicrotask(() => {
      if (active) void reload();
    });
    return () => { active = false; };
  }, [reload, refreshKey]);

  function requestConfirmation(records: ExportRecord[], bulk = false) {
    if (deletionInFlight.current) return;
    setConfirmation({ records, bulk });
  }

  async function confirmDeletion() {
    if (!confirmation?.records.length || deletionInFlight.current) return;
    const { records, bulk } = confirmation;
    const targets = records.map(({ id, file }) => ({ id, file }));
    const targetIDs = new Set(targets.map((target) => target.id));
    const notifyDeleted = (results: ExportDeletion[]) => {
      const ids = results.filter((result) => result.outcome === "deleted" && targetIDs.has(result.export_id)).map((result) => result.export_id);
      if (ids.length > 0) onDeleted?.(ids);
      return new Set(ids);
    };
    deletionInFlight.current = true;
    setDeleting(true);
    setConfirmation(null);
    setRecent([]);
    setDeletions((current) => current.filter((result) => result.reason !== "manual_cleanup_storage" || !targetIDs.has(result.export_id)));
    setErr("");
    // Ignore any list response started before the confirmed deletion.
    ++reqIdRef.current;
    try {
      const response = bulk
        ? await deleteAllExports(projectId, targets)
        : await deleteExport(targets[0]);
      if (!mountedRef.current) return;
      const results = response.results ?? [];
      setRecent(results);
      const deleted = notifyDeleted(results);
      setItems((current) => current.filter((item) => !deleted.has(item.id)));
      if (!(await reload()) && mountedRef.current) setErr("列表暂时无法核对，请刷新后查看最新清理结果。");
    } catch {
      const checked = await reload();
      if (checked) notifyDeleted(checked.deletions ?? []);
      if (mountedRef.current) setErr(checked
        ? "删除响应未收到，已重新读取列表和清理结果。"
        : "暂时无法核对清理结果，请刷新后查看。");
    } finally {
      deletionInFlight.current = false;
      if (mountedRef.current) setDeleting(false);
    }
  }

  async function handleRename(eid: number) {
    const name = renameVal.replace(/\.mp4$/i, "");
    try {
      await renameExport(eid, name);
      if (!mountedRef.current) return;
      setRenamingId(null);
      setErr("");
      void reload();
    } catch (e) {
      if (mountedRef.current) setErr(formatError("重命名失败", "导出记录重命名失败。建议：刷新页面后重试。", e));
    }
  }

  const outcomes = new Map(deletions.map((result) => [result.export_id, result]));
  for (const result of recent) {
    if (result.reason === "manual_cleanup_storage") continue;
    if (!outcomes.has(result.export_id) || result.reason === "target_changed") outcomes.set(result.export_id, result);
  }
  if (items.length === 0 && outcomes.size === 0 && !err) return null;
  return (
    <div style={{ marginTop: 12 }}>
      <div className="row">
        <h4>已导出 ({items.length})</h4>
        {err && <p role="status" aria-live="polite" style={{ color: "var(--color-error)", fontSize: 12 }}>{err}</p>}
        {!readOnly && items.length > 0 && <button type="button" style={{ marginLeft: "auto" }} disabled={deleting} onClick={() => requestConfirmation(items, true)}>全部删除</button>}
      </div>
      {!readOnly && confirmation && (
        <section role="dialog" aria-label="确认永久删除成片">
          <p>确认清理以下成片。实际永久删除的文件及其记录不可撤销。</p>
          <ul>{confirmation.records.map((record) => <li key={record.id}>#{record.id} {exportDisplayName(record) || (record.unregistered_file ? "未登记的成片文件" : "无成片文件")}</li>)}</ul>
          <button type="button" onClick={() => void confirmDeletion()}>确认永久删除</button>
          <button type="button" onClick={() => setConfirmation(null)}>取消</button>
        </section>
      )}
      {outcomes.size > 0 && (
        <ul aria-label="逐条清理结果" aria-live="polite">
          {[...outcomes.values()].map((result) => <li key={result.export_id}>#{result.export_id} {deletionLabel(result)}</li>)}
        </ul>
      )}
      {items.map((e) => {
        const displayName = exportDisplayName(e);
        const params = parseExportParams(e.params);
        const statusLabel = EXPORT_STATUS_LABEL[e.status] ?? e.status;
        const timeStr = (e.finished_at || e.created_at)?.replace("T", " ").replace("Z", "") ?? "";
        const showPct = e.status !== "done" && typeof e.progress === "number";
        const playbackUnavailable = e.file_issue === "file_absent" || e.file_issue === "file_changed";
        const errShort = e.status === "failed" && e.error_code
          ? (EXPORT_ERROR_SHORT[e.error_code] ?? e.error_code)
          : "";
        return (
        <div key={e.id} style={{ borderTop: "1px solid var(--color-border)", padding: "6px 0" }}>
          {!readOnly && renamingId === e.id ? (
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
            {displayName && <span style={{ overflowWrap: "anywhere" }}>{displayName}</span>}
            {e.unregistered_file && <span>文件已保留，可在这里清理。</span>}
            {e.file_issue && <span>{FILE_ISSUE_LABEL[e.file_issue]}</span>}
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
            {!readOnly && e.status === "done" && e.file && renamingId !== e.id && (
              <button onClick={() => { setRenamingId(e.id); setRenameVal(displayName.replace(/\.mp4$/i, "")); }} style={{ fontSize: 11 }}>重命名</button>
            )}
            {onBackToEdit && (
              <button onClick={() => onBackToEdit(projectId)} style={{ fontSize: 11, minHeight: 44 }} aria-label="回退编辑">回退编辑</button>
            )}
            {!readOnly && <button type="button" style={{ marginLeft: "auto" }} disabled={deleting} aria-label={`删除成片 #${e.id}`} onClick={() => requestConfirmation([e])}>删除</button>}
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
          {e.status === "done" && e.file && !playbackUnavailable && !["pending", "missing"].includes(outcomes.get(e.id)?.outcome ?? "") && (
            <video src={exportFileURL(e.id)} controls onError={() => void reload()} style={{ width: "100%", marginTop: 4, background: "var(--color-bg)" }} />
          )}
        </div>
        );
      })}
    </div>
  );
}

function parseExportParams(s: string): { out_w?: number; out_h?: number; fps?: number; bitrate?: string; vcodec?: string; resolution?: string } | null {
  try { return JSON.parse(s); } catch { return null; }
}
