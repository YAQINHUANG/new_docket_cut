import { useEffect, useMemo, useState, memo } from "react";
import { listSources, connectProgress } from "./api";
import type { Source } from "./api";
import { fmtDuration, fmtBitrate, fileFormat } from "./mediaFmt";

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
      {filtered.map((s) => (
        <div key={s.id} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span>
            {s.path.split("/").pop()} [{s.status}]
            <span style={{ fontSize: 10, color: "#888", marginLeft: 6 }}>
              {[
                (s.width ?? 0) > 0 && (s.height ?? 0) > 0 ? `${s.width}×${s.height}` : "",
                (s.fps ?? 0) > 0 ? `${Math.round(s.fps!)}fps` : "",
                fileFormat(s.path),
                s.duration_sec > 0 ? fmtDuration(s.duration_sec) : "",
                fmtBitrate(s.bitrate),
              ].filter(Boolean).join(" · ")}
            </span>
          </span>
          <div>
            {s.status === "ready" && (
              <>
                {/* O-10 两种添加模式：插入到当前片段之后 / 追加到时间线末尾 */}
                <button
                  onClick={() => onAdd(s.id, "insert")}
                  disabled={currentClipId == null || !online}
                  style={{ fontSize: 11, minHeight: 44 }}
                  title={online ? "插入到当前片段之后" : "离线模式不可操作"}
                >插入到当前之后</button>
                <button
                  onClick={() => onAdd(s.id, "append")}
                  disabled={!online}
                  style={{ fontSize: 11, marginLeft: 4, minHeight: 44 }}
                  title={online ? "追加到时间线末尾" : "离线模式不可操作"}
                >追加到末尾</button>
              </>
            )}
            <button onClick={() => setPreviewId(s.id)} style={{ fontSize: 11, marginLeft: 4 }} title="预览素材">预览</button>
          </div>
        </div>
      ))}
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
