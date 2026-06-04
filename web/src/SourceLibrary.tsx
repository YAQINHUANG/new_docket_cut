import { useEffect, useState } from "react";
import { listSources, connectProgress } from "./api";
import type { Source } from "./api";
import { fmtDuration, fmtBitrate, fileFormat } from "./mediaFmt";

export function SourceLibrary({ projectId, onAdd }: { projectId: number; onAdd: (sourceId: number) => void }) {
  const [sources, setSources] = useState<Source[]>([]);

  async function refresh() {
    setSources(await listSources(projectId));
  }
  useEffect(() => { refresh(); }, [projectId]);

  useEffect(() => {
    const disconnect = connectProgress(projectId, () => refresh());
    return () => disconnect();
  }, [projectId]);

  return (
    <div>
      <h4>素材库</h4>
      {sources.length === 0 && <p style={{ color: "#666" }}>暂无素材</p>}
      {sources.map((s) => (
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
          {s.status === "ready" && <button onClick={() => onAdd(s.id)}>添加到时间线</button>}
        </div>
      ))}
    </div>
  );
}
