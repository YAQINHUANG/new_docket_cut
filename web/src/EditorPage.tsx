import { useEffect, useState } from "react";
import type { Source, Clip } from "./api";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus } from "./api";

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [path, setPath] = useState("");
  const [exportFile, setExportFile] = useState("");
  const [exporting, setExporting] = useState(false);

  async function refresh() {
    setSources(await listSources(projectId));
    setClips(await listClips(projectId));
  }
  useEffect(() => { refresh(); }, [projectId]);

  async function doImport() {
    if (!path) return;
    await importSource(projectId, path);
    setPath("");
    // 轮询直到无 pending 源
    const poll = setInterval(async () => {
      const ss = await listSources(projectId);
      setSources(ss);
      if (ss.every((s) => s.status !== "pending")) clearInterval(poll);
    }, 2000);
    setTimeout(refresh, 500); // 立即刷一次
  }
  async function add(srcId: number) { await appendClip(projectId, srcId); refresh(); }
  async function doExport() {
    setExporting(true); setExportFile("");
    await startExport(projectId);
    const poll = setInterval(async () => {
      const st = await exportStatus(projectId);
      if (st.status === "done" && st.file) { setExportFile(st.file); setExporting(false); clearInterval(poll); }
      if (st.status === "failed") { setExporting(false); clearInterval(poll); }
    }, 1500);
  }

  const firstReady = sources.find((s) => s.status === "ready");
  return (
    <div className="phone">
      <div className="row"><button onClick={onBack}>{"←"} 项目</button><h3>编辑器</h3></div>

      {firstReady && <video src={`/files/proxy/${firstReady.id}.mp4`} controls style={{ width: "100%", background: "#000" }} />}

      <h4>素材</h4>
      <div className="row">
        <input placeholder="/media/xxx.mp4" value={path} onChange={(e) => setPath(e.target.value)} />
        <button onClick={doImport}>导入</button>
      </div>
      {sources.map((s) => (
        <div key={s.id} className="list-item row" style={{ justifyContent: "space-between" }}>
          <span>{s.path.split("/").pop()} [{s.status}]</span>
          <button disabled={s.status !== "ready"} onClick={() => add(s.id)}>添加到时间线</button>
        </div>
      ))}

      <h4>时间线</h4>
      {clips.map((c) => <div key={c.id} className="list-item">片段 #{c.id}（源 {c.source_id}，{c.out_frame - c.in_frame} 帧）</div>)}

      <div style={{ height: 12 }} />
      <button disabled={clips.length === 0 || exporting} onClick={doExport}>{exporting ? "导出中…" : "导出"}</button>
      {exportFile && <video src={exportFile} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />}
    </div>
  );
}
