// 存储管理面板 (切片42 + v5.10 配额管理)
// 显示磁盘剩余比例 + 配额进度条 + 分类占用 + 孤儿源列表 + 一键清理按钮
// 对抗性审核 P0-5/P1-1：后端原子校验+磁盘清理，前端二次确认防误删
// v5.10：新增分类统计、配额进度条、一键 LRU 清理（二次确认 3 秒复位）

import { memo, useEffect, useState, useCallback, useRef } from "react";
import { getStorage, deleteOrphanSource, getStorageDetails, cleanupStorage, type OrphanItem, type StorageDetails, type StorageCategory } from "./api";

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

// 分类中文名映射（v5.10）
const CATEGORY_LABELS: Record<StorageCategory, string> = {
  proxy: "代理视频",
  strip: "条带缩略图",
  frames: "项目帧截图",
  file_frames: "未导入帧预览",
  waveform: "波形数据",
  export: "导出文件",
  uploads: "上传源文件",
  other: "其他",
};

// 分类显示顺序（按可清理优先级从高到低，便于用户判断清理价值）
const CATEGORY_ORDER: StorageCategory[] = ["export", "frames", "file_frames", "waveform", "strip", "proxy", "uploads", "other"];

export const StoragePanel = memo(function StoragePanel({ projectId, online, onError }: StoragePanelProps) {
  // 初始值 -1 表示未知，避免首次加载前显示 0.0% 误导（与后端 free_ratio=-1 语义一致）
  const [freeRatio, setFreeRatio] = useState(-1);
  const [low, setLow] = useState(false);
  const [orphans, setOrphans] = useState<OrphanItem[]>([]);
  const [loading, setLoading] = useState(false);
  const [confirmingId, setConfirmingId] = useState<number | null>(null); // 二次确认状态
  const [deleting, setDeleting] = useState(false);

  // v5.10: 分类详情与配额信息
  const [details, setDetails] = useState<StorageDetails | null>(null);
  const [cleanupConfirming, setCleanupConfirming] = useState(false); // 一键清理二次确认
  const [cleanupRunning, setCleanupRunning] = useState(false);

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
      // 并行拉取基础信息与分类详情
      const [s, d] = await Promise.all([getStorage(projectId), getStorageDetails()]);
      // v4.8 P2-FE-1: 卸载后不 setState
      if (!mountedRef.current || localId !== reqIdRef.current) return;
      setFreeRatio(s.free_ratio);
      setLow(s.low);
      setOrphans(s.orphans ?? []);
      setDetails(d);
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

  // 一键清理二次确认 3 秒复位（v5.10）
  useEffect(() => {
    if (!cleanupConfirming) return;
    const id = setTimeout(() => setCleanupConfirming(false), 3000);
    return () => clearTimeout(id);
  }, [cleanupConfirming]);

  // 对抗性审查 B8：切换项目时复位二次确认态，避免误操作新项目的孤儿源。
  useEffect(() => { setConfirmingId(null); setCleanupConfirming(false); }, [projectId]);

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

  // v5.10: 一键 LRU 清理（二次确认防误操作）
  const handleCleanup = useCallback(async () => {
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    // 第一次点击：进入确认态
    if (!cleanupConfirming) {
      setCleanupConfirming(true);
      return;
    }
    // 第二次点击：执行清理
    setCleanupConfirming(false);
    setCleanupRunning(true);
    try {
      const result = await cleanupStorage();
      if (!mountedRef.current) return;
      if (result.skipped) {
        onError?.("无需清理: " + (result.reason ?? "未超阈值"));
      } else {
        // 清理完成后刷新详情
        await refresh();
      }
    } catch (e) {
      const msg = e instanceof Error ? e.message : String(e);
      onError?.("清理失败: " + msg);
    } finally {
      if (mountedRef.current) setCleanupRunning(false);
    }
  }, [online, cleanupConfirming, refresh, onError]);

  // v5.10: 配额进度条计算
  const quotaBytes = details?.storage_quota_bytes ?? 0;
  const usedBytes = details?.total_bytes ?? 0;
  const freeBytes = details?.free_bytes ?? 0;
  const emergency = details?.emergency === true;
  // 配额使用率：优先使用后端返回的 quota_usage_ratio（更准确，避免前端除零）
  const quotaRatio = quotaBytes > 0 ? (details?.quota_usage_ratio ?? usedBytes / quotaBytes) : 0;
  // 剩余空间告警：low=true 或 emergency=true
  const spaceWarning = low || emergency;

  // 分类列表（仅显示有占用的分类）
  const categoryList = details
    ? CATEGORY_ORDER
        .filter((cat) => (details.by_category?.[cat] ?? 0) > 0)
        .map((cat) => ({
          cat,
          bytes: details.by_category?.[cat] ?? 0,
          count: details.count_by_category?.[cat] ?? 0,
        }))
    : [];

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
        <span style={{ color: spaceWarning ? "#ff6b6b" : "#888" }}>
          磁盘剩余 {fmtPct(freeRatio)}{spaceWarning ? "（不足）" : ""}
        </span>
      </div>

      {/* v5.10: 紧急空间告警 */}
      {emergency && (
        <div style={{ padding: "6px 8px", marginBottom: 8, background: "#3a1515", border: "1px solid #c4452b", borderRadius: 4, color: "#ff6b6b" }}>
          剩余空间不足，已触发紧急清理模式。请释放磁盘空间或联系管理员调整 min_free_gb 配置。
        </div>
      )}

      {/* v5.10: 配额进度条（仅配额启用时显示） */}
      {quotaBytes > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div style={{ display: "flex", justifyContent: "space-between", color: "#aaa", marginBottom: 4 }}>
            <span>存储配额使用</span>
            <span>{fmtSize(usedBytes)} / {fmtSize(quotaBytes)}（{fmtPct(quotaRatio)}）</span>
          </div>
          <div style={{ height: 8, background: "#222", borderRadius: 4, overflow: "hidden", border: "1px solid #333" }}>
            <div
              style={{
                width: `${Math.min(100, quotaRatio * 100).toFixed(1)}%`,
                height: "100%",
                background: quotaRatio > 0.9 ? "#c4452b" : quotaRatio > 0.7 ? "#d4a017" : "#4a8c4a",
                transition: "width 0.3s ease",
              }}
            />
          </div>
          <div style={{ display: "flex", justifyContent: "space-between", color: "#666", fontSize: 11, marginTop: 2 }}>
            <span>剩余 {fmtSize(Math.max(0, quotaBytes - usedBytes))}</span>
            <span>磁盘空闲 {fmtSize(freeBytes)}</span>
          </div>
        </div>
      )}

      {/* v5.10: 一键清理按钮（二次确认防误操作） */}
      <div style={{ marginBottom: 12 }}>
        <button
          onClick={handleCleanup}
          disabled={!online || cleanupRunning || loading}
          aria-label={cleanupConfirming ? "再次点击确认执行 LRU 清理" : "一键清理（LRU 自动清理可重新生成的文件）"}
          style={{
            padding: "6px 12px",
            minHeight: 32,
            fontSize: 12,
            borderRadius: 4,
            border: "1px solid #555",
            background: cleanupConfirming ? "#c4452b" : "#3a3a3a",
            color: "#eee",
            cursor: !online || cleanupRunning ? "not-allowed" : "pointer",
            width: "100%",
          }}
        >
          {cleanupRunning ? "清理中…" : cleanupConfirming ? "确认执行清理？" : "一键清理（LRU）"}
        </button>
        <div style={{ color: "#666", fontSize: 11, marginTop: 4 }}>
          自动清理可重新生成的文件（导出/帧/波形/条带/代理），保留 uploads 上传源文件
        </div>
      </div>

      {/* v5.10: 分类占用列表 */}
      {details && categoryList.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div style={{ color: "#aaa", marginBottom: 4 }}>分类占用详情</div>
          {categoryList.map(({ cat, bytes, count }) => (
            <div key={cat} style={{ display: "flex", justifyContent: "space-between", padding: "3px 0", borderBottom: "1px solid #222" }}>
              <span style={{ color: "#ddd" }}>{CATEGORY_LABELS[cat]}</span>
              <span style={{ color: "#888" }}>
                {fmtSize(bytes)} <span style={{ color: "#555" }}>· {count} 个</span>
              </span>
            </div>
          ))}
          <div style={{ display: "flex", justifyContent: "space-between", padding: "4px 0", fontWeight: 600, borderTop: "1px solid #444", marginTop: 2 }}>
            <span style={{ color: "#eee" }}>合计</span>
            <span style={{ color: "#eee" }}>{fmtSize(usedBytes)}</span>
          </div>
        </div>
      )}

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
