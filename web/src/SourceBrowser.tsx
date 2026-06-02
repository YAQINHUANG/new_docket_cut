import { useEffect, useState } from "react";
import { browse } from "./api";
import type { BrowseEntry } from "./api";

export function SourceBrowser({ basePath, onImport }: { basePath: string; onImport: (paths: string[]) => void }) {
  const [entries, setEntries] = useState<BrowseEntry[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [currentPath, setCurrentPath] = useState(basePath);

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

  return (
    <div>
      <div className="row" style={{ fontSize: 14, marginBottom: 8 }}>
        <button onClick={() => setCurrentPath((p) => p.substring(0, p.lastIndexOf("/")) || basePath)}>← 上级</button>
        <span style={{ marginLeft: 8, color: "#aaa", overflow: "hidden", textOverflow: "ellipsis" }}>{currentPath}</span>
      </div>
      {entries.map((e) => (
        <div key={e.path} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span onClick={() => e.is_dir && setCurrentPath(e.path)} style={{ flex: 1, cursor: e.is_dir ? "pointer" : "default" }}>
            {e.is_dir ? "📁" : "🎬"} <span>{e.name}</span>
          </span>
          {!e.is_dir && (
            <input type="checkbox" checked={selected.has(e.path)} onChange={() => toggle(e.path)} />
          )}
        </div>
      ))}
      {selected.size > 0 && (
        <div style={{ marginTop: 8 }}>
          <button onClick={() => { onImport([...selected]); setSelected(new Set()); }}>导入选中 ({selected.size})</button>
        </div>
      )}
    </div>
  );
}
