import { useEffect, useRef, useState } from "react";
import { browse, probeFile } from "./api";
import type { BrowseEntry } from "./api";

export function SourceBrowser({ basePath, onImport }: { basePath: string; onImport: (paths: string[]) => void }) {
  const [entries, setEntries] = useState<BrowseEntry[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [currentPath, setCurrentPath] = useState(basePath);
  const [infoPath, setInfoPath] = useState<string | null>(null);
  const [info, setInfo] = useState<any>(null);
  const [infoLoading, setInfoLoading] = useState(false);

  useEffect(() => {
    browse(currentPath).then(setEntries);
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

  return (
    <div>
      <div className="row" style={{ fontSize: 14, marginBottom: 8 }}>
        <button onClick={() => setCurrentPath((p) => p.substring(0, p.lastIndexOf("/")) || basePath)}>← 上级</button>
        <span style={{ marginLeft: 8, color: "#aaa", overflow: "hidden", textOverflow: "ellipsis" }}>{currentPath}</span>
      </div>
      {entries.map((e) => (
        <div key={e.path} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span onClick={() => e.is_dir && setCurrentPath(e.path)} style={{ flex: 1, cursor: e.is_dir ? "pointer" : "default", overflow: "hidden" }}>
            {e.is_dir ? "📁" : "🎬"} <span>{e.name}</span>
            {e.size && <span style={{ fontSize: 10, color: "#888", marginLeft: 4 }}>{(e.size / 1e6).toFixed(1)}MB</span>}
          </span>
          {!e.is_dir && (
            <div style={{ display: "flex", gap: 4, alignItems: "center" }}>
              <button onClick={() => showInfo(e.path)} style={{ fontSize: 10, padding: "2px 4px" }}>ℹ</button>
              <input type="checkbox" checked={selected.has(e.path)} onChange={() => toggle(e.path)} />
            </div>
          )}
        </div>
      ))}
      {selected.size > 0 && (
        <div style={{ marginTop: 8 }}>
          <button onClick={() => { onImport([...selected]); setSelected(new Set()); }}>导入选中 ({selected.size})</button>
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
                <div>{info.width}×{info.height} · {Math.round(info.fps)}fps</div>
                <div>编码: {info.codec?.toUpperCase()}</div>
                <div>时长: {info.duration_sec?.toFixed(1)}s</div>
                <div>码率: {info.bitrate ? `${(info.bitrate / 1e6).toFixed(1)} Mbps` : "—"}</div>
                <div>音频: {info.has_audio ? "有" : "无"}</div>
              </div>
            )}
            {!info && !infoLoading && <p style={{ color: "#c4452b" }}>无法探测</p>}
            <button onClick={() => setInfoPath(null)} style={{ marginTop: 8, width: "100%" }}>关闭</button>
          </div>
        </div>
      )}
    </div>
  );
}
