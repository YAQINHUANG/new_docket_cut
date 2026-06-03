import { useEffect, useRef, useState } from "react";
import type { ExportParams } from "./api";
import { startExportV2, exportStatus } from "./api";
import { ExportedList } from "./ExportedList";

const RESOLUTIONS = ["720p", "1080p", "4k"];
const FPS_OPTIONS = [24, 30, 60];
const VCODECS = ["h264_qsv", "hevc_qsv", "libx264"];

// 导出页：选择参数 → 导出 → 轮询进度 → 结果/重试/降参重试 → 已导出管理。
export function ExportPage({ projectId, canExport }: { projectId: number; canExport: boolean }) {
  const [resolution, setResolution] = useState("1080p");
  const [fps, setFps] = useState(30);
  const [bitrate, setBitrate] = useState("");
  const [vcodec, setVcodec] = useState("h264_qsv");
  const [status, setStatus] = useState<"idle" | "running" | "done" | "failed">("idle");
  const [file, setFile] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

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
    pollRef.current = setInterval(async () => {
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
          {RESOLUTIONS.map((r) => <option key={r} value={r}>{r}</option>)}
        </select>
        <label htmlFor="exp-fps">帧率</label>
        <select id="exp-fps" value={fps} onChange={(e) => setFps(Number(e.target.value))}>
          {FPS_OPTIONS.map((f) => <option key={f} value={f}>{f}</option>)}
        </select>
        <label htmlFor="exp-br">码率</label>
        <input id="exp-br" placeholder="留空自动" value={bitrate} onChange={(e) => setBitrate(e.target.value)} />
        <label htmlFor="exp-vc">编码</label>
        <select id="exp-vc" value={vcodec} onChange={(e) => setVcodec(e.target.value)}>
          {VCODECS.map((v) => <option key={v} value={v}>{v}</option>)}
        </select>
      </div>

      <div style={{ marginTop: 8 }}>
        <button disabled={!canExport || status === "running"} onClick={() => run()}>
          {status === "running" ? "导出中…" : "开始导出"}
        </button>
      </div>

      {status === "running" && <div style={{ color: "#ff9500", marginTop: 6 }}>导出进行中，请稍候…</div>}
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

      <ExportedList projectId={projectId} refreshKey={refreshKey} />
    </div>
  );
}
