import { useEffect, useState } from "react";
import type { Source, Clip } from "./api";
import { listSources, listClips, importSource, appendClip, startExport, exportStatus,
  splitClip, deleteClip, mergeNext, duplicateClip, undo, redo,
  setTransform as apiSetTransform, setAspect as apiSetAspect, copyAttrs, replaceSource, getProject } from "./api";
import type { Transform } from "./transform";
import { fitScale } from "./transform";
import { PreviewPlayer } from "./PreviewPlayer";
import { ParamPanel } from "./ParamPanel";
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
  const [pxPerFrame, setPxPerFrame] = useState(2);
  const [scrollFrame, setScrollFrame] = useState(0);
  const [canUndo, setCanUndo] = useState(false);
  const [canRedo, setCanRedo] = useState(false);
  const [lastAction, setLastAction] = useState("");

  // Transform state (single source of truth)
  const [transform, setTransformState] = useState<Transform>({ tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false });
  const [fitMode, setFitMode] = useState("custom");
  const [aspect, setAspectState] = useState("16:9");
  const [playing, setPlaying] = useState(false);

  async function refresh() {
    setSources(await listSources(projectId));
    setClips(await listClips(projectId));
  }
  useEffect(() => { refresh(); }, [projectId]);

  // Load project aspect on mount
  useEffect(() => {
    getProject(projectId).then((p) => {
      if (p.aspect) setAspectState(p.aspect);
    }).catch(() => {});
  }, [projectId]);

  // Sync transform from currentClip when it changes
  const centerFrame = Math.round(scrollFrame + 195 / pxPerFrame);
  const currentClip = clipAtFrame(clips, centerFrame);

  // 参数变化后防抖自动保存到后端，确保导出用最新参数
  useEffect(() => {
    if (!currentClip) return;
    const timer = setTimeout(async () => {
      try {
        await apiSetTransform(projectId, currentClip.id, { ...transform, fit_mode: fitMode });
        setCanUndo(true);
      } catch { /* 下次保存重试 */ }
    }, 800);
    return () => clearTimeout(timer);
  }, [transform, fitMode, currentClip?.id, projectId]); // eslint-disable-line react-hooks/exhaustive-deps

  useEffect(() => {
    if (currentClip) {
      const c = currentClip as any;
      setTransformState({
        tx: c.tx ?? 0,
        ty: c.ty ?? 0,
        scale: c.scale ?? 1,
        rotation: c.rotation ?? 0,
        flip_h: !!c.flip_h,
        flip_v: !!c.flip_v,
      });
      setFitMode(c.fit_mode ?? "custom");
    }
  }, [currentClip?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  async function doExport() {
    setExporting(true); setExportFile("");
    await startExport(projectId);
    const poll = setInterval(async () => {
      const st = await exportStatus(projectId);
      if (st.status === "done" && st.file) { setExportFile(st.file); setExporting(false); clearInterval(poll); }
      if (st.status === "failed") { setExporting(false); clearInterval(poll); }
    }, 1500);
  }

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

      {/* PreviewPlayer with transform */}
      <PreviewPlayer
        clips={clips}
        sources={sources}
        currentFrame={centerFrame}
        fps={30}
        aspect={aspect}
        onSeek={(frame) => {
          setScrollFrame(Math.max(0, frame - Math.round(195 / pxPerFrame)));
        }}
        transform={transform}
        playing={playing}
        onPlayingChange={setPlaying}
        onTransformChange={(t) => { setTransformState(t); setFitMode("custom"); }}
      />

      {/* ParamPanel */}
      <ParamPanel
        transform={transform}
        fitMode={fitMode}
        onChange={(t) => {
          setTransformState(t);
          setFitMode("custom");
        }}
        onFitModeChange={(mode) => {
          if ((mode === "contain" || mode === "cover") && currentClip) {
            const src = sources.find((s) => s.id === currentClip.source_id);
            const srcW = src?.width || 1920;
            const srcH = src?.height || 1080;
            const [outW, outH] = aspect.split(":").map(Number);
            const newScale = fitScale(srcW, srcH, outW, outH, mode);
            setTransformState((prev) => ({ ...prev, scale: newScale, tx: 0, ty: 0 }));
          }
          setFitMode(mode);
        }}
        onSave={async () => {
          if (!currentClip) return;
          try {
            await apiSetTransform(projectId, currentClip.id, { ...transform, fit_mode: fitMode });
            setCanUndo(true);
            setLastAction("变换已保存");
          } catch {
            setLastAction("保存变换失败");
          }
          setTimeout(() => setLastAction(""), 2000);
        }}
        aspect={aspect}
        onAspectChange={async (ratio) => {
          setAspectState(ratio);
          try {
            await apiSetAspect(projectId, ratio);
            setLastAction("比例已更新");
          } catch {
            setLastAction("更新比例失败");
          }
          setTimeout(() => setLastAction(""), 2000);
        }}
        onCopyAttrs={async () => {
          if (!currentClip) return;
          try {
            const targetIds = clips
              .filter((c) => c.id !== currentClip.id)
              .map((c) => c.id);
            if (targetIds.length > 0) {
              await copyAttrs(projectId, currentClip.id, targetIds);
              setLastAction("属性已复制到其他片段");
            } else {
              setLastAction("没有其他片段可复制");
            }
          } catch {
            setLastAction("复制属性失败");
          }
          setTimeout(() => setLastAction(""), 2000);
        }}
        onReplaceSource={async () => {
          if (!currentClip) return;
          const readySources = sources.filter((s) => s.status === "ready" && s.id !== currentClip.source_id);
          if (readySources.length === 0) {
            setLastAction("没有可替换的素材");
            setTimeout(() => setLastAction(""), 2000);
            return;
          }
          try {
            await replaceSource(projectId, currentClip.id, readySources[0].id);
            setLastAction("素材已替换");
            refresh();
          } catch {
            setLastAction("替换素材失败");
          }
          setTimeout(() => setLastAction(""), 2000);
        }}
        hasClip={!!currentClip}
      />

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
        projectId={projectId}
        fps={30}
        onSeek={(_frame) => {}}
        onScroll={(frame) => setScrollFrame(frame)}
        onZoom={(px) => setPxPerFrame(px)}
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
