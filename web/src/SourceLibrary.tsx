import { useEffect, useMemo, useState, memo } from "react";
import { listSources, connectProgress, sourceFrameURL } from "./api";
import type { Source } from "./api";
import { fmtDuration, fmtBitrate, fileFormat, fmtDims, fmtSize, fmtFrames } from "./mediaFmt";

// 状态指示器配色：ready 绿/missing 红/failed 黄/其它灰
const STATUS_COLOR: Record<string, string> = {
  ready: "#34c759",
  missing: "#ff453a",
  failed: "#ffcc00",
  pending: "#8e8e93",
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
  const [previewId, setPreviewId] = useState<number | null>(null);
  // 加载态：首次加载时显示"加载中..."而非"暂无素材"，避免误导用户
  const [loading, setLoading] = useState(true);

  async function refresh() {
    try {
      setSources(await listSources(projectId));
    } catch {
      // 忽略刷新失败，与 EditorPage 的 refresh 风格一致
    } finally {
      setLoading(false);
    }
  }
  useEffect(() => { setLoading(true); setSources([]); refresh(); }, [projectId]);

  useEffect(() => {
    const disconnect = connectProgress(projectId, () => refresh());
    return () => disconnect();
  }, [projectId]);

  const codecs = useMemo(() => [...new Set(sources.map((s) => s.codec).filter((c): c is string => !!c))], [sources]);
  const filtered = useMemo(
    () => (filterCodec ? sources.filter((s) => s.codec === filterCodec) : sources),
    [sources, filterCodec],
  );

  // 从 path 取文件名
  const fileName = (s: Source) => s.path.split("/").pop() ?? s.path;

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

  // 行2元信息：帧数 · 大小 · 码率
  const metaRow2 = (s: Source): string => {
    const parts: string[] = [];
    const frames = fmtFrames(s.frame_count);
    if (frames) parts.push(`${frames} 帧`);
    const size = fmtSize(s.size_bytes);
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
          <select id="src-filter" value={filterCodec} onChange={(e) => setFilterCodec(e.target.value)} style={{ fontSize: 11 }}>
            <option value="">全部</option>
            {codecs.map((c) => <option key={c} value={c}>{c.toUpperCase()}</option>)}
          </select>
        </div>
      )}
      {loading && filtered.length === 0 && <p style={{ color: "#888" }}>加载中...</p>}
      {!loading && filtered.length === 0 && <p style={{ color: "#666" }}>暂无素材</p>}
      {filtered.map((s) => {
        const isReady = s.status === "ready";
        const isMissing = s.status === "missing";
        const isFailed = s.status === "failed";
        // 非就绪状态不显示操作按钮（missing/failed/pending 等）
        const showActions = isReady;
        const statusColor = STATUS_COLOR[s.status] ?? "#8e8e93";
        const statusIcon = STATUS_ICON[s.status] ?? "";
        const dur = s.duration_sec > 0 ? fmtDuration(s.duration_sec) : "";

        return (
          <div key={s.id} className="list-item row" style={{ display: "flex", alignItems: "center", gap: 8, padding: "4px 4px", opacity: isMissing ? 0.6 : 1 }}>
            {/* 缩略图区 */}
            <div style={{ position: "relative", width: 64, height: 48, flexShrink: 0, borderRadius: 4, overflow: "hidden", background: isMissing ? "#3a1a1a" : "#000" }}>
              {isMissing ? (
                <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>🚫</div>
              ) : isFailed ? (
                <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>⚠</div>
              ) : isReady ? (
                <img
                  src={sourceFrameURL(projectId, s.id, 0)}
                  alt={fileName(s)}
                  loading="lazy"
                  style={{ width: "100%", height: "100%", objectFit: "cover", display: "block" }}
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
                <div style={{ position: "absolute", inset: 0, display: "none", alignItems: "center", justifyContent: "center", fontSize: 22, background: "#000" }}>🎬</div>
              )}
              {/* 状态指示器：缩略图左上角 */}
              <div style={{ position: "absolute", top: 2, left: 2, width: 8, height: 8, borderRadius: "50%", background: statusColor, border: "1px solid rgba(0,0,0,0.5)" }} title={s.status} />
              {/* 时长 badge：缩略图右下角 */}
              {dur && (
                <div style={{ position: "absolute", bottom: 2, right: 2, background: "rgba(0,0,0,0.7)", color: "#fff", fontSize: 9, padding: "1px 4px", borderRadius: 3, lineHeight: 1.2 }}>{dur}</div>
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
                <div style={{ fontSize: 10, color: "#aaa", marginTop: 1, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{metaRow1(s)}</div>
              )}
              {metaRow2(s) && (
                <div style={{ fontSize: 10, color: "#888", marginTop: 1, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis" }}>{metaRow2(s)}</div>
              )}
            </div>

            {/* 按钮列：右垂直排列（仅 ready 显示） */}
            {showActions && (
              <div style={{ display: "flex", flexDirection: "column", gap: 4, flexShrink: 0 }}>
                <button
                  onClick={() => onAdd(s.id, "insert")}
                  disabled={currentClipId == null || !online}
                  style={{ fontSize: 11, minHeight: 44, padding: "2px 8px" }}
                  title={online ? "插入到当前片段之后" : "离线模式不可操作"}
                >插入到当前之后</button>
                <button
                  onClick={() => onAdd(s.id, "append")}
                  disabled={!online}
                  style={{ fontSize: 11, minHeight: 44, padding: "2px 8px" }}
                  title={online ? "追加到时间线末尾" : "离线模式不可操作"}
                >追加到末尾</button>
                <button
                  onClick={() => setPreviewId(s.id)}
                  style={{ fontSize: 11, minHeight: 44, padding: "2px 8px" }}
                  title="预览素材"
                >预览</button>
              </div>
            )}
          </div>
        );
      })}
    </div>

      {/* 素材预览弹窗 */}
      {previewId !== null && (
        <div style={{ position: "fixed", inset: 0, background: "rgba(0,0,0,0.85)", display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", zIndex: 1000 }}>
          <video src={`/files/proxy/${previewId}.mp4`} controls autoPlay playsInline style={{ maxWidth: "90%", maxHeight: "80%", borderRadius: 8 }} />
          <button onClick={() => setPreviewId(null)} style={{ marginTop: 8, padding: "6px 20px" }} title="关闭预览">关闭</button>
        </div>
      )}
    </>
  );
});
