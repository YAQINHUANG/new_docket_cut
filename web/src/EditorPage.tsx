import { useEffect, useState } from "react";
import type { Source, Clip } from "./api";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus,
  splitClip, deleteClip, mergeNext, duplicateClip, undo, redo } from "./api";
import { SourceBrowser } from "./SourceBrowser";
import { SourceLibrary } from "./SourceLibrary";
import { Timeline } from "./Timeline";
import { ClipToolbar } from "./ClipToolbar";
import { clipAtFrame } from "./timelineMath";

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [exportFile, setExportFile] = useState("");
  const [exporting, setExporting] = useState(false);
  const [pxPerFrame] = useState(2);
  const [scrollFrame, setScrollFrame] = useState(0);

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
  const centerFrame = Math.round(scrollFrame + 195 / pxPerFrame);
  const currentClip = clipAtFrame(clips, centerFrame);

  async function handleSplit() {
    if (!currentClip) return;
    const offset = centerFrame - currentClip.in_frame;
    await splitClip(projectId, currentClip.id, offset);
    refresh();
  }
  async function handleDelete() {
    if (!currentClip) return;
    await deleteClip(projectId, currentClip.id);
    refresh();
  }
  async function handleMerge() {
    if (!currentClip) return;
    await mergeNext(projectId, currentClip.id);
    refresh();
  }
  async function handleDuplicate() {
    if (!currentClip) return;
    await duplicateClip(projectId, currentClip.id);
    refresh();
  }
  async function handleUndo() {
    await undo(projectId);
    refresh();
  }
  async function handleRedo() {
    await redo(projectId);
    refresh();
  }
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
      <ClipToolbar
        hasClip={!!currentClip}
        onSplit={handleSplit}
        onDelete={handleDelete}
        onMerge={handleMerge}
        onDuplicate={handleDuplicate}
        onUndo={handleUndo}
        onRedo={handleRedo}
      />
      <Timeline
        clips={clips}
        pxPerFrame={pxPerFrame}
        scrollFrame={scrollFrame}
        onSeek={(_frame) => {}}
        onScroll={(frame) => setScrollFrame(frame)}
      />
      <div style={{ fontSize: 11, color: "#888", marginTop: 4 }}>
        播放头: frame {centerFrame}
        {currentClip && ` | 选中片段 #${currentClip.id}`}
      </div>

      <div style={{ height: 12 }} />
      <button disabled={clips.length === 0 || exporting} onClick={doExport}>{exporting ? "导出中…" : "导出"}</button>
      {exportFile && <video src={exportFile} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />}
    </div>
  );
}
