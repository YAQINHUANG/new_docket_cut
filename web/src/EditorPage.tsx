import { useEffect, useState } from "react";
import type { Source, Clip } from "./api";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus } from "./api";
import { SourceBrowser } from "./SourceBrowser";
import { SourceLibrary } from "./SourceLibrary";

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [exportFile, setExportFile] = useState("");
  const [exporting, setExporting] = useState(false);

  async function refresh() {
    setSources(await listSources(projectId));
    setClips(await listClips(projectId));
  }
  useEffect(() => { refresh(); }, [projectId]);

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

      <details open>
        <summary>导入素材</summary>
        <SourceBrowser basePath="/app/media" onImport={async (paths) => {
          for (const p of paths) {
            await importSource(projectId, p);
          }
          refresh();
        }} />
      </details>
      <SourceLibrary projectId={projectId} onAdd={async (sourceId) => {
        await appendClip(projectId, sourceId);
        refresh();
      }} />

      <h4>时间线</h4>
      {clips.map((c) => <div key={c.id} className="list-item">片段 #{c.id}（源 {c.source_id}，{c.out_frame - c.in_frame} 帧）</div>)}

      <div style={{ height: 12 }} />
      <button disabled={clips.length === 0 || exporting} onClick={doExport}>{exporting ? "导出中…" : "导出"}</button>
      {exportFile && <video src={exportFile} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />}
    </div>
  );
}
