import { useEffect, useMemo, useRef, useState } from "react";
import type { ExportParams } from "./api";
import { startExportV2, exportStatus } from "./api";
import { ExportedList } from "./ExportedList";
import { ActionSummaryPanel } from "./ActionSummaryPanel";
import { resolutionOptions, outputDims, RESOLUTION_TIERS } from "./exportDims";
import { fmtDuration } from "./mediaFmt";

const FPS_OPTIONS = [20, 24, 30, 60];
const VCODECS = ["", "libx264", "h264_qsv", "hevc_qsv"];
const VCODEC_LABELS: Record<string, string> = { "": "自动(编码)", "libx264": "libx264(软)", "h264_qsv": "h264_qsv", "hevc_qsv": "hevc_qsv" };

// 导出页：选择参数 → 导出 → 轮询进度 → 结果/重试/降参重试 → 已导出管理。
// aspect 用于按当前输出比例计算各分辨率档位的真实宽高(bug7)。
export function ExportPage({ projectId, canExport, aspect = "16:9", sourceFps, durationSec = 0 }: { projectId: number; canExport: boolean; aspect?: string; sourceFps?: number; durationSec?: number }) {
  const defaultFps = sourceFps && sourceFps >= 1 ? Math.round(sourceFps) : 30;
  const [resolution, setResolution] = useState("1080p");
  const [fps, setFps] = useState(defaultFps);
  const fpsUserTouched = useRef(false);
  const [bitrate, setBitrate] = useState("");
  const [vcodec, setVcodec] = useState("");
  const [status, setStatus] = useState<"idle" | "running" | "done" | "failed">("idle");
  const [file, setFile] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);
  const [showSummary, setShowSummary] = useState(false);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const pollCountRef = useRef(0);
  const resOptions = useMemo(() => resolutionOptions(aspect), [aspect]);
  // 当前所选档位的实际输出宽高（用于导出摘要）
  const outTier = RESOLUTION_TIERS.find((t) => t.label === resolution);
  const [outW, outH] = outTier ? outputDims(aspect, outTier.short) : [0, 0];
  // 输出帧率选项：基础档位 + 源真实 fps(若不在基础档位中则补入)
  // 选项始终包含基础档位 + 源真实 fps + 用户当前选择的 fps，避免切换片段后下拉为空(孤值)
  const fpsOptions = useMemo(() => {
    const set = new Set(FPS_OPTIONS);
    set.add(defaultFps);
    set.add(fps); // 用户已选的值也在选项内
    return [...set].sort((a, b) => a - b);
  }, [defaultFps, fps]);
  // 源 fps 异步加载后同步默认帧率，除非用户已手动选择
  useEffect(() => { if (!fpsUserTouched.current) setFps(defaultFps); }, [defaultFps]);

  useEffect(() => () => { if (pollRef.current) clearInterval(pollRef.current); }, []);

  function params(): ExportParams {
    return { resolution, fps, bitrate, vcodec };
  }

  async function run(downscale?: number) {
    setStatus("running"); setFile("");
    try {
      await startExportV2(projectId, params(), downscale);
    } catch {
      setStatus("failed");
      return;
    }
    if (pollRef.current) clearInterval(pollRef.current);
    pollCountRef.current = 0;
    pollRef.current = setInterval(async () => {
      pollCountRef.current++;
      if (pollCountRef.current > 400) {
        setStatus("failed");
        if (pollRef.current) clearInterval(pollRef.current);
        return;
      }
      try {
        const st = await exportStatus(projectId);
        if (st.status === "done") {
          setStatus("done"); setFile(st.file || "");
          setRefreshKey((k) => k + 1);
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "failed") {
          setStatus("failed");
          if (pollRef.current) clearInterval(pollRef.current);
        }
      } catch { /* 继续轮询 */ }
    }, 1500);
  }

  return (
    <div>
      <h4>导出</h4>
      <div style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: 6, alignItems: "center", fontSize: 13 }}>
        <label htmlFor="exp-res">分辨率</label>
        <select id="exp-res" value={resolution} onChange={(e) => setResolution(e.target.value)}>
          {resOptions.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
        </select>
        <label htmlFor="exp-fps">帧率</label>
        <select id="exp-fps" value={fps} onChange={(e) => { fpsUserTouched.current = true; setFps(Number(e.target.value)); }}>
          {fpsOptions.map((f) => <option key={f} value={f}>{f}</option>)}
        </select>
        <label htmlFor="exp-br">码率</label>
        <select id="exp-br" value={bitrate} onChange={(e) => setBitrate(e.target.value)}>
          <option value="">自动</option>
          <option value="2000k">2 Mbps</option>
          <option value="4000k">4 Mbps</option>
          <option value="8000k">8 Mbps</option>
          <option value="15000k">15 Mbps</option>
          <option value="35000k">35 Mbps</option>
        </select>
        <label htmlFor="exp-vc">编码</label>
        <select id="exp-vc" value={vcodec} onChange={(e) => setVcodec(e.target.value)}>
          {VCODECS.map((v) => <option key={v} value={v}>{VCODEC_LABELS[v] || v}</option>)}
        </select>
      </div>

      <div style={{ fontSize: 12, color: "#aaa", marginTop: 6 }}>
        将导出: {outW}×{outH} · {fps}fps · {bitrate || "自动码率"} · MP4 · 时长 {fmtDuration(durationSec)}
      </div>

      <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
        <button disabled={!canExport || status === "running"} onClick={() => run()}>
          {status === "running" ? "导出中…" : "开始导出"}
        </button>
        <button onClick={() => setShowSummary((v) => !v)}>操作摘要</button>
      </div>

      {status === "running" && <progress style={{ width: "100%", marginTop: 6 }} />}
      {status === "failed" && (
        <div style={{ marginTop: 6 }}>
          <div style={{ color: "#ff453a" }}>导出失败</div>
          <button onClick={() => run()}>重试</button>
          <button onClick={() => run(1080)} style={{ marginLeft: 6 }}>降参重试(1080p)</button>
        </div>
      )}
      {status === "done" && file && (
        <video src={file} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />
      )}

      {showSummary && (
        <ActionSummaryPanel projectId={projectId} onClose={() => setShowSummary(false)} />
      )}

      <ExportedList projectId={projectId} refreshKey={refreshKey} />
    </div>
  );
}
