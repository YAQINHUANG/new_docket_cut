import { useEffect, useMemo, useState, useRef, useCallback, memo } from "react";
import { listSources, connectProgress, sourceFrameURL } from "./api";
import type { Source, ProgressMsg } from "./api";
import { fmtDuration, fmtBitrate, fmtFrames, fmtSize, fileFormat, fmtDims } from "./mediaFmt";
import { SourcePreviewModal } from "./SourcePreviewModal";
import { formatError } from "./utils/formatError";

// v5.35 C-8/D-8: 状态指示器配色镜像 app.css 中 --color-viz-status-* 变量
// 跨主题一致：深色/浅色模式使用相同值，确保状态可读性一致
const STATUS_COLOR: Record<string, string> = {
  ready: "var(--color-viz-status-ready)",
  missing: "var(--color-viz-status-missing)",
  failed: "var(--color-viz-status-failed)",
  pending: "var(--color-viz-status-pending)",
};

// 状态图标（缩略图左上角）
const STATUS_ICON: Record<string, string> = {
  ready: "",
  missing: "🚫",
  failed: "⚠",
  pending: "⏳",
};

export const SourceLibrary = memo(function SourceLibrary({ projectId, onAdd, currentClipId, online = true }: { projectId: number; onAdd: (sourceId: number, mode: "insert" | "append") => void; currentClipId?: number; online?: boolean }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [filterCodec, setFilterCodec] = useState("");
  const [previewSource, setPreviewSource] = useState<Source | null>(null);
  const [loading, setLoading] = useState(true);
  // P1-5 v3.6: 错误态——listSources 失败时展示提示+重试按钮，不再静默吞错让用户看到永远转圈
  const [loadError, setLoadError] = useState<string | null>(null);
  const [progress, setProgress] = useState({ projectId, reconnect: 0, exhausted: false });
  if (progress.projectId !== projectId) {
    setProgress({ projectId, reconnect: 0, exhausted: false });
  }
  const { reconnect, exhausted } = progress;

  const reqIdRef = useRef(0);
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);
  const refresh = useCallback(async function refresh() {
    const reqId = ++reqIdRef.current;
    try {
      const s = await listSources(projectId);
      // v4.7 P2-FE-1: 卸载后不 setState（与 reqId 竞态守卫叠加）
      if (!mountedRef.current || reqId !== reqIdRef.current) return;
      setSources(s);
      setLoadError(null);
    } catch (e) {
      if (!mountedRef.current || reqId !== reqIdRef.current) return;
      setLoadError(formatError(
        "素材列表加载失败",
        "无法获取素材。建议：检查网络连接后重试。",
        e,
      ));
    } finally {
      if (mountedRef.current && reqId === reqIdRef.current) setLoading(false);
    }
  }, [projectId]);

  useEffect(() => { setLoading(true); setLoadError(null); setSources([]); refresh(); }, [projectId, refresh]);

  // P2-1 v3.6: WS 消息节流 500ms，且仅在素材到达终态（ready/failed/exists）时触发 refresh，
  // 避免批量转码时每条 progress 消息都全量刷新列表造成抖动
  const wsThrottleRef = useRef<number | null>(null);
  const wsPendingRef = useRef(false);
  const scheduleRefresh = useCallback(() => {
    if (wsThrottleRef.current !== null) { wsPendingRef.current = true; return; }
    refresh();
    wsThrottleRef.current = window.setTimeout(() => {
      wsThrottleRef.current = null;
      if (wsPendingRef.current) { wsPendingRef.current = false; refresh(); }
    }, 500);
  }, [refresh]);
  useEffect(() => {
    // isTerminalMsg: 判断是否为终态消息（需要刷新列表）
    // ready=素材就绪；failed=失败；exists=重复源已删除；unsupported:xxx=编码不支持（均为终态）
    // done=子阶段完成（probe/proxy/strips 等中间态，不需要刷新）
    const isTerminal = (msg: ProgressMsg) =>
      msg.status === "ready" || msg.status === "failed" || msg.status === "exists" || msg.status.startsWith("unsupported:");
    const disconnect = connectProgress(projectId, (msg: ProgressMsg) => {
      if (isTerminal(msg)) scheduleRefresh();
    }, () => {
      // WS 重连后补偿刷新，追回断连期间错过的终态消息
      scheduleRefresh();
    }, undefined, reconnect > 0, () => {
      setProgress(current => current.projectId === projectId && current.reconnect === reconnect
        ? { ...current, exhausted: true } : current);
    });
    return () => {
      disconnect();
      if (wsThrottleRef.current !== null) { clearTimeout(wsThrottleRef.current); wsThrottleRef.current = null; }
      wsPendingRef.current = false;
    };
  }, [projectId, reconnect, scheduleRefresh]);

  function restoreProgress() {
    if (!online || !exhausted) return;
    setProgress({ projectId, reconnect: reconnect + 1, exhausted: false });
    // HTTP 可能已恢复，而进度通道仍在重试。先读取服务端状态，连接成功后再补偿一次。
    void refresh();
  }

  const codecs = useMemo(() => [...new Set(sources.map((s) => s.codec).filter((c): c is string => !!c))], [sources]);
  const filtered = useMemo(
    () => (filterCodec ? sources.filter((s) => s.codec === filterCodec) : sources),
    [sources, filterCodec],
  );

  // 从 path 取文件名
  const fileName = (s: Source) => s.path.split(/[\\/]/).pop() ?? s.path;

  // 行1元信息：分辨率 · 帧率 · 格式 · 时长
  const metaRow1 = (s: Source): string => {
    const parts: string[] = [];
    const dims = fmtDims(s.width, s.height, s.rotation);
    if (dims) parts.push(dims);
    if ((s.fps ?? 0) > 0) parts.push(`${Math.round(s.fps!)}fps`);
    const fmt = fileFormat(s.path);
    if (fmt) parts.push(fmt);
    if (s.duration_sec > 0) parts.push(fmtDuration(s.duration_sec));
    return parts.join(" · ");
  };

  // 行2元信息：帧数 · 文件大小 · 码率
  const metaRow2 = (s: Source): string => {
    const parts: string[] = [];
    const frames = fmtFrames(s.frame_count);
    if (frames) parts.push(frames);
    const size = fmtSize(s.file_size);
    if (size) parts.push(size);
    const br = fmtBitrate(s.bitrate);
    if (br) parts.push(br);
    return parts.join(" · ");
  };

  return (
    <>
      <div>
      <h4>素材库</h4>
      {codecs.length > 0 && (
        <div style={{ marginBottom: 4 }}>
          <label htmlFor="src-filter" style={{ fontSize: 11, marginRight: 4 }}>格式</label>
          <select id="src-filter" value={filterCodec} onChange={(e) => setFilterCodec(e.target.value)} style={{ fontSize: 16 }}>
            <option value="">全部</option>
            {codecs.map((c) => <option key={c} value={c}>{c.toUpperCase()}</option>)}
          </select>
        </div>
      )}
      {loading && filtered.length === 0 && !loadError && <p style={{ color: "var(--color-text-muted)" }}>加载中...</p>}
      {loadError && (
        <div style={{ color: "var(--color-viz-warning-text)", fontSize: 12 }}>
          <p style={{ margin: "4px 0" }}>{loadError}</p>
          <button onClick={() => { setLoading(true); setLoadError(null); refresh(); }} style={{ fontSize: 12, minHeight: "var(--toolbar-min-h)", padding: "4px 10px" }}>重试</button>
        </div>
      )}
      {exhausted && (
        <div style={{ color: "var(--color-viz-warning-text)", fontSize: 12 }}>
          <p role="status" style={{ margin: "4px 0" }}>素材进度连接已停止，列表可能未更新。</p>
          <button type="button" disabled={!online} onClick={restoreProgress} style={{ fontSize: 12, minHeight: "var(--toolbar-min-h)", padding: "4px 10px" }}>恢复素材进度</button>
        </div>
      )}
      {!loading && !loadError && filtered.length === 0 && <p style={{ color: "var(--color-text-muted)" }}>暂无素材</p>}
      {filtered.map((s) => {
        const isReady = s.status === "ready";
        const isMissing = s.status === "missing";
        const isFailed = s.status === "failed";
        // 非就绪状态不显示操作按钮（missing/failed/pending 等）
        const showActions = isReady;
        const statusColor = STATUS_COLOR[s.status] ?? "var(--color-viz-status-pending)";
        const statusIcon = STATUS_ICON[s.status] ?? "";
        const dur = s.duration_sec > 0 ? fmtDuration(s.duration_sec) : "";

        return (
          <div key={s.id} className="list-item row" style={{ display: "flex", alignItems: "center", gap: 8, padding: "4px 4px", opacity: isMissing ? 0.6 : 1 }}>
            {/* 缩略图区 */}
            <div style={{ position: "relative", width: 64, height: 48, flexShrink: 0, borderRadius: 4, overflow: "hidden", background: isMissing ? "#3a1a1a" : "var(--color-bg)" }}>
              {isMissing ? (
                <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>🚫</div>
              ) : isFailed ? (
                <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>⚠</div>
              ) : isReady ? (
                <img
                  src={sourceFrameURL(projectId, s.id, 0)}
                  alt={fileName(s)}
                  loading="lazy"
                  style={{ width: "100%", height: "100%", objectFit: "contain", display: "block" }}
                  onError={(e) => {
                    // 加载失败显示占位图标
                    const img = e.currentTarget;
                    img.style.display = "none";
                    const fallback = img.nextElementSibling as HTMLElement | null;
                    if (fallback) fallback.style.display = "flex";
                  }}
                />
              ) : (
                <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>⏳</div>
              )}
              {/* 缩略图加载失败时的占位 */}
              {isReady && (
                <div style={{ position: "absolute", inset: 0, display: "none", alignItems: "center", justifyContent: "center", fontSize: 22, background: "var(--color-bg)" }}>🎬</div>
              )}
              {/* 状态指示器：缩略图左上角 */}
              <div style={{ position: "absolute", top: 2, left: 2, width: 8, height: 8, borderRadius: "50%", background: statusColor, border: "1px solid rgba(0,0,0,0.5)" }} title={s.status} />
              {/* 时长 badge：缩略图右下角 */}
              {dur && (
                <div style={{ position: "absolute", bottom: 2, right: 2, background: "rgba(0,0,0,0.7)", color: "var(--color-accent-text)", fontSize: 9, padding: "1px 4px", borderRadius: 3, lineHeight: 1.2 }}>{dur}</div>
              )}
            </div>

            {/* 信息区 */}
            <div style={{ flex: 1, minWidth: 0, overflow: "hidden" }}>
              <div style={{ fontWeight: 600, fontSize: 12, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }} title={fileName(s)}>{fileName(s)}</div>
              {/* 状态 badge（非 ready 显示；missing 显示中文"文件缺失"，其他保持 status 原文便于检索） */}
              {!isReady && (
                <div style={{ fontSize: 10, color: statusColor, marginTop: 1 }}>
                  {statusIcon} {isMissing ? "文件缺失" : s.status}
                </div>
              )}
              {metaRow1(s) && (
                <div style={{ fontSize: 10, color: "var(--color-text-muted)", marginTop: 1, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{metaRow1(s)}</div>
              )}
              {metaRow2(s) && (
                <div style={{ fontSize: 10, color: "var(--color-text-muted)", marginTop: 1, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{metaRow2(s)}</div>
              )}
            </div>

            {/* 按钮列：右垂直排列（仅 ready 显示） — 缩减到 2/3 尺寸与其他功能区一致 */}
            {showActions && (
              <div style={{ display: "flex", flexDirection: "column", gap: 4, flexShrink: 0 }}>
                <button
                  onClick={() => onAdd(s.id, "insert")}
                  disabled={currentClipId == null || !online}
                  style={{ fontSize: 12, minHeight: "var(--toolbar-min-h)", padding: "4px 8px" }}
                  title={online ? "插入到当前片段之后" : "离线模式不可操作"}
                >插入到当前之后</button>
                <button
                  onClick={() => onAdd(s.id, "append")}
                  disabled={!online}
                  style={{ fontSize: 12, minHeight: "var(--toolbar-min-h)", padding: "4px 8px" }}
                  title={online ? "追加到时间线末尾" : "离线模式不可操作"}
                >追加到末尾</button>
                <button
                  onClick={() => setPreviewSource(s)}
                  style={{ fontSize: 12, minHeight: "var(--toolbar-min-h)", padding: "4px 8px" }}
                  title="播放素材"
                >▶ 播放</button>
              </div>
            )}
          </div>
        );
      })}
    </div>

      {/* 素材预览弹窗：自定义控制条 + 可拖动进度条 + 倍数循环 */}
      {previewSource && (
        <SourcePreviewModal source={previewSource} onClose={() => setPreviewSource(null)} />
      )}
    </>
  );
});
