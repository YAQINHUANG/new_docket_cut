import { useEffect, useRef, useState, memo } from "react";
import { browse, probeFile, uploadSource } from "./api";
import type { BrowseEntry } from "./api";
import { fmtDims } from "./mediaFmt";
import { SourcePreviewModal } from "./SourcePreviewModal";

export const SourceBrowser = memo(function SourceBrowser({ basePath, onImport, projectId, onUploadComplete, onError, online = true }: { basePath: string; onImport: (paths: string[]) => void; projectId: number; onUploadComplete?: () => void; onError?: (msg: string) => void; online?: boolean }) {
  const [entries, setEntries] = useState<BrowseEntry[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [currentPath, setCurrentPath] = useState(basePath);
  const [infoPath, setInfoPath] = useState<string | null>(null);
  const [info, setInfo] = useState<Awaited<ReturnType<typeof probeFile>> | null>(null);
  const [infoLoading, setInfoLoading] = useState(false);
  // 预览未导入文件：点击 ▶ 按钮后用 path 模式弹窗播放
  const [previewPath, setPreviewPath] = useState<string | null>(null);
  // 上传状态 (L-12)
  const [uploading, setUploading] = useState(false);
  const [uploadPct, setUploadPct] = useState(0);
  const fileInputRef = useRef<HTMLInputElement>(null);

  // browse 请求序号防竞态：快速切换目录（A→B→A）时，旧请求的延迟响应不应覆盖新请求的结果 (M-2)
  const browseReqId = useRef(0);
  useEffect(() => {
    const reqId = ++browseReqId.current;
    browse(currentPath)
      .then((entries) => {
        // 仅当本次请求仍是最新请求时才更新 state，避免乱序响应覆盖
        if (reqId !== browseReqId.current) return;
        setEntries(entries);
      })
      .catch(() => {});
  }, [currentPath]);

  function toggle(p: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p); else next.add(p);
      return next;
    });
  }

  const infoReqId = useRef(0);
  async function showInfo(path: string) {
    const reqId = ++infoReqId.current;
    setInfoPath(path);
    setInfoLoading(true);
    try {
      const data = await probeFile(path);
      if (reqId !== infoReqId.current) return;
      setInfo(data);
    } catch {
      if (reqId !== infoReqId.current) return;
      setInfo(null);
    }
    if (reqId === infoReqId.current) setInfoLoading(false);
  }

  // 手机本地上传 (L-12)
  async function handleUpload(file: File) {
    setUploading(true);
    setUploadPct(0);
    try {
      await uploadSource(projectId, file, (pct) => setUploadPct(pct));
      onUploadComplete?.();
    } catch (e) {
      // 上传失败通过 onError 回调通知父组件，由 EditorPage 转发到 StatusToasts 统一展示
      onError?.("上传失败: " + (e instanceof Error ? e.message : ""));
    } finally {
      setUploading(false);
      setUploadPct(0);
    }
  }

  return (
    <div>
      <div className="row" style={{ fontSize: 14, marginBottom: 8 }}>
        <button onClick={() => setCurrentPath((p) => { const parent = p.substring(0, p.lastIndexOf("/")); return parent === basePath || parent.startsWith(basePath + "/") ? parent : basePath; })} title="返回上级目录">← 上级</button>
        <span style={{ marginLeft: 8, color: "#aaa", overflow: "hidden", textOverflow: "ellipsis" }}>{currentPath}</span>
        <button onClick={() => fileInputRef.current?.click()} disabled={uploading || !online} style={{ marginLeft: "auto", fontSize: 12, padding: "2px 8px", opacity: uploading || !online ? 0.5 : 1 }} title={online ? "上传视频文件" : "离线模式不可上传"}>上传</button>
        <input
          type="file"
          accept="video/*"
          ref={fileInputRef}
          style={{ display: "none" }}
          onChange={(e) => {
            const file = e.target.files?.[0];
            if (file) handleUpload(file);
            e.target.value = ""; // reset
          }}
        />
      </div>
      {uploading && (
        <div style={{ marginBottom: 8 }}>
          <div style={{ background: "#333", height: 4, borderRadius: 2, overflow: "hidden" }}>
            <div style={{ background: "#0a84ff", height: "100%", width: `${uploadPct}%`, transition: "width 0.2s" }} />
          </div>
          <span style={{ fontSize: 11, color: "#888" }}>上传中 {uploadPct}%</span>
        </div>
      )}
      {entries.map((e) => (
        <div key={e.path} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span onClick={() => e.is_dir && setCurrentPath(e.path)} style={{ flex: 1, cursor: e.is_dir ? "pointer" : "default", overflow: "hidden" }}>
            {e.is_dir ? "📁" : "🎬"} <span>{e.name}</span>
            {e.size && <span style={{ fontSize: 10, color: "#888", marginLeft: 4 }}>{(e.size / 1e6).toFixed(1)}MB</span>}
          </span>
          {!e.is_dir && (
            <div style={{ display: "flex", gap: 4, alignItems: "center" }}>
              <button
                onClick={() => setPreviewPath(e.path)}
                title="预览视频"
                aria-label="预览视频"
                style={{ minHeight: 44, minWidth: 44, fontSize: 14, padding: "0 4px", border: "none", background: "transparent", cursor: "pointer", borderRadius: 4, display: "flex", alignItems: "center", justifyContent: "center" }}
              >▶</button>
              <button onClick={() => showInfo(e.path)} style={{ fontSize: 10, padding: "2px 4px" }} title="查看文件信息" aria-label="文件信息">ℹ</button>
              <input type="checkbox" checked={selected.has(e.path)} onChange={() => toggle(e.path)} title="选择该文件" />
            </div>
          )}
        </div>
      ))}
      {selected.size > 0 && (
        <div style={{ marginTop: 8 }}>
          <button onClick={() => { onImport([...selected]); setSelected(new Set()); }} title="导入选中的文件到项目">导入选中 ({selected.size})</button>
        </div>
      )}

      {/* 文件信息弹窗 */}
      {infoPath && (
        <div style={{ position: "fixed", inset: 0, background: "rgba(0,0,0,0.8)", display: "flex", alignItems: "center", justifyContent: "center", zIndex: 999 }}>
          <div style={{ background: "#1c1c1e", borderRadius: 8, padding: 16, maxWidth: "80%", minWidth: 260 }}>
            <h4 style={{ margin: "0 0 8px" }}>{infoPath.split("/").pop()}</h4>
            {infoLoading && <p>探测中…</p>}
            {info && !infoLoading && (
              <div style={{ fontSize: 13, lineHeight: 1.8 }}>
                <div>{fmtDims(info.width, info.height, info.rotation)} · {Math.round(info.fps)}fps</div>
                <div>编码: {info.codec?.toUpperCase()}</div>
                <div>时长: {info.duration_sec?.toFixed(1)}s</div>
                <div>码率: {info.bitrate ? `${(info.bitrate / 1e6).toFixed(1)} Mbps` : "—"}</div>
                <div>音频: {info.has_audio ? "有" : "无"}</div>
              </div>
            )}
            {!info && !infoLoading && <p style={{ color: "#c4452b" }}>无法探测</p>}
            <button onClick={() => setInfoPath(null)} style={{ marginTop: 8, width: "100%" }} title="关闭文件信息">关闭</button>
          </div>
        </div>
      )}

      {/* 预览弹窗：path 模式播放未导入文件 */}
      {previewPath && (
        <SourcePreviewModal path={previewPath} onClose={() => setPreviewPath(null)} />
      )}
    </div>
  );
});
