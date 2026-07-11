// 存储管理面板 (切片42)
// 显示磁盘剩余比例 + 孤儿源列表 + 清理按钮（二次确认 3 秒复位，与 ExportedList/ProjectsPage 一致）
// 对抗性审核 P0-5/P1-1：后端原子校验+磁盘清理，前端二次确认防误删

import { memo, useEffect, useState, useCallback, useRef } from "react";
import { getStorage, deleteOrphanSource, type OrphanItem } from "./api";

interface StoragePanelProps {
  projectId: number;
  online: boolean;
  onError?: (msg: string) => void;
}

// v3.8 FE-V38-001: size 可选（后端孤儿扫描时 stat 可能失败），与 mediaFmt.fmtSize 签名对齐
function fmtSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return "未知";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
  if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  return (bytes / (1024 * 1024 * 1024)).toFixed(2) + " GB";
}

function fmtPct(ratio: number): string {
  // P2-1 修复：free_ratio=-1 表示未知（FreeRatio 错误），显示"未知"避免 0.0% 误导
  if (ratio < 0) return "未知";
  return (ratio * 100).toFixed(1) + "%";
}

export const StoragePanel = memo(function StoragePanel({ projectId, online, onError }: StoragePanelProps) {
  // 初始值 -1 表示未知，避免首次加载前显示 0.0% 误导（与后端 free_ratio=-1 语义一致）
  const [freeRatio, setFreeRatio] = useState(-1);
  const [low, setLow] = useState(false);
  const [orphans, setOrphans] = useState<OrphanItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [confirmingId, setConfirmingId] = useState<number | null>(null); // 二次确认状态
  const [deleting, setDeleting] = useState(false);

  // reqId: 竞态保护，快速切换项目时旧响应不覆盖新响应（P2-12）
  const reqIdRef = useRef(0);
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);
  const refresh = useCallback(async () => {
    const localId = ++reqIdRef.current;
    setLoading(true);
    try {
      const s = await getStorage(projectId);
      // v4.8 P2-FE-1: 卸载后不 setState
      if (!mountedRef.current || localId !== reqIdRef.current) return;
      setFreeRatio(s.free_ratio);
      setLow(s.low);
      setOrphans(s.orphans ?? []);
    } catch {
      if (!mountedRef.current || localId !== reqIdRef.current) return;
      onError?.("加载存储信息失败");
    } finally {
      if (mountedRef.current && localId === reqIdRef.current) setLoading(false);
    }
  }, [projectId, onError]);

  useEffect(() => { refresh(); }, [refresh]);

  // 二次确认 3 秒自动复位（与 ExportedList/ProjectsPage 一致）
  useEffect(() => {
    if (confirmingId == null) return;
    const id = setTimeout(() => setConfirmingId(null), 3000);
    return () => clearTimeout(id);
  }, [confirmingId]);

  // 对抗性审查 B8：切换项目时复位二次确认态，避免误操作新项目的孤儿源。
  useEffect(() => { setConfirmingId(null); }, [projectId]);

  const handleDelete = useCallback(async (sid: number) => {
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    // 第一次点击：进入确认态
    if (confirmingId !== sid) {
      setConfirmingId(sid);
      return;
    }
    // 第二次点击：执行删除
    setConfirmingId(null);
    setDeleting(true);
    try {
      await deleteOrphanSource(projectId, sid);
      await refresh();
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      if (msg.includes("409")) {
        onError?.("该素材已被片段引用，无法清理");
      } else {
        onError?.("清理失败: " + msg);
      }
    } finally {
      setDeleting(false);
    }
  }, [online, confirmingId, projectId, refresh, onError]);

  return (
    <div style={{ padding: "8px 4px", fontSize: 12 }}>
      <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 8 }}>
        <button
          onClick={refresh}
          disabled={loading}
          aria-label="刷新存储信息"
          style={{ padding: "4px 8px", minHeight: 30, fontSize: 11, borderRadius: 4, border: "1px solid #555", background: "#333", color: "#eee", cursor: loading ? "wait" : "pointer" }}
        >
          {loading ? "刷新中…" : "刷新"}
        </button>
        <span style={{ color: low ? "#ff6b6b" : "#888" }}>
          磁盘剩余 {fmtPct(freeRatio)}{low ? "（不足）" : ""}
        </span>
      </div>

      {orphans.length > 0 ? (
        <div>
          <div style={{ color: "#aaa", marginBottom: 4 }}>
            孤儿素材（无片段引用，可清理释放空间）：{orphans.length} 个
          </div>
          {orphans.map((o) => (
            <div key={o.id} style={{ display: "flex", alignItems: "center", gap: 6, padding: "4px 0", borderBottom: "1px solid #222" }}>
              <div style={{ flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                <div style={{ color: "#ddd" }}>{o.path.split("/").pop() || o.path}</div>
                <div style={{ color: "#777", fontSize: 11 }}>
                  {fmtSize(o.size)}
                  {o.duration_sec ? ` · ${o.duration_sec.toFixed(1)}s` : ""}
                  {o.codec ? ` · ${o.codec}` : ""}
                  {o.width && o.height ? ` · ${o.width}×${o.height}` : ""}
                </div>
              </div>
              <button
                onClick={() => handleDelete(o.id)}
                disabled={deleting}
                aria-label={confirmingId === o.id ? "再次点击确认清理" : "清理孤儿素材"}
                style={{
                  padding: "4px 8px",
                  minHeight: 30,
                  fontSize: 11,
                  borderRadius: 4,
                  border: "1px solid #555",
                  background: confirmingId === o.id ? "#c4452b" : "#333",
                  color: "#eee",
                  cursor: deleting ? "wait" : "pointer",
                  flexShrink: 0,
                }}
              >
                {confirmingId === o.id ? "确认清理" : "清理"}
              </button>
            </div>
          ))}
        </div>
      ) : (
        <div style={{ color: "#666" }}>{loading ? "加载中…" : "无孤儿素材"}</div>
      )}
    </div>
  );
});
