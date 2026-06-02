import { useEffect, useState } from "react";
import type { Source, Clip } from "./api";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus,
  splitClip, deleteClip, mergeNext, duplicateClip, undo, redo } from "./api";
import { SourceBrowser } from "./SourceBrowser";
import { SourceLibrary } from "./SourceLibrary";
import { Timeline } from "./Timeline";
import { ClipToolbar } from "./ClipToolbar";
import { clipAtFrame, clipStarts } from "./timelineMath";

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [exportFile, setExportFile] = useState("");
  const [exporting, setExporting] = useState(false);
  const [pxPerFrame] = useState(2);
  const [scrollFrame, setScrollFrame] = useState(0);
  const [canUndo, setCanUndo] = useState(false);
  const [canRedo, setCanRedo] = useState(false);
  const [lastAction, setLastAction] = useState("");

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
  // 预览：取当前片段所对应源的代理，而非首个源
  const previewSource = currentClip
    ? sources.find((s) => s.id === currentClip.source_id)
    : firstReady;

  async function handleSplit() {
    if (!currentClip) return;
    const starts = clipStarts(clips);
    const clipIdx = clips.findIndex((c) => c.id === currentClip.id);
    if (clipIdx < 0) { setLastAction("找不到片段"); setTimeout(() => setLastAction(""), 2000); return; }
    const cumulativeStart = starts[clipIdx];
    const offsetWithin = centerFrame - cumulativeStart; // 在片段内的偏移帧
    const clipLen = currentClip.out_frame - currentClip.in_frame;
    if (offsetWithin <= 0 || offsetWithin >= clipLen) {
      setLastAction("分割位置无效（中线在片段边界上）");
      setTimeout(() => setLastAction(""), 2000);
      return;
    }
    try {
      await splitClip(projectId, currentClip.id, offsetWithin);
      setCanUndo(true); setCanRedo(false); setLastAction("分割完成");
    } catch (e) {
      setLastAction("分割失败: " + ((e instanceof Error ? e.message : String(e)) || ""));
    }
    setTimeout(() => setLastAction(""), 2000);
    refresh();
  }
  async function handleDelete() {
    if (!currentClip) return;
    try {
      await deleteClip(projectId, currentClip.id);
      setCanUndo(true); setCanRedo(false); setLastAction("已删除");
    } catch (e) {
      setLastAction("删除失败: " + ((e instanceof Error ? e.message : String(e)) || ""));
    }
    setTimeout(() => setLastAction(""), 2000);
    refresh();
  }
  async function handleMerge() {
    if (!currentClip) return;
    try {
      await mergeNext(projectId, currentClip.id);
      setCanUndo(true); setCanRedo(false); setLastAction("合并完成");
    } catch (e) {
      setLastAction("合并失败: " + ((e instanceof Error ? e.message : String(e)) || ""));
    }
    setTimeout(() => setLastAction(""), 2000);
    refresh();
  }
  async function handleDuplicate() {
    if (!currentClip) return;
    try {
      await duplicateClip(projectId, currentClip.id);
      setCanUndo(true); setCanRedo(false); setLastAction("已复制");
    } catch (e) {
      setLastAction("复制失败: " + ((e instanceof Error ? e.message : String(e)) || ""));
    }
    setTimeout(() => setLastAction(""), 2000);
    refresh();
  }
  async function handleUndo() {
    try {
      await undo(projectId);
      setCanRedo(true);
    } catch {
      setLastAction("已无可撤销");
    }
    setTimeout(() => setLastAction(""), 1500);
    refresh();
  }
  async function handleRedo() {
    try {
      await redo(projectId);
    } catch {
      setLastAction("已无重做");
    }
    setTimeout(() => setLastAction(""), 1500);
    refresh();
  }
  return (
    <div className="phone">
      <div className="row"><button onClick={onBack}>{"←"} 项目</button><h3>编辑器</h3></div>

      {previewSource && previewSource.status === "ready" && (
        <video key={previewSource.id} src={`/files/proxy/${previewSource.id}.mp4`} controls
          style={{ width: "100%", background: "#000", maxHeight: 240 }} />
      )}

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
      {lastAction && <div style={{ background: "#2e7d32", color: "#fff", padding: "4px 8px", borderRadius: 4, fontSize: 12, marginBottom: 4 }}>{lastAction}</div>}
      <ClipToolbar
        hasClip={!!currentClip}
        onSplit={handleSplit}
        onDelete={handleDelete}
        onMerge={handleMerge}
        onDuplicate={handleDuplicate}
        onUndo={handleUndo}
        onRedo={handleRedo}
        canUndo={canUndo}
        canRedo={canRedo}
      />
      <Timeline
        clips={clips}
        pxPerFrame={pxPerFrame}
        scrollFrame={scrollFrame}
        onSeek={(_frame) => {}}
        onScroll={(frame) => setScrollFrame(Math.max(0, frame))}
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
