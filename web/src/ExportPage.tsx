import { useEffect, useMemo, useRef, useState, memo, lazy, Suspense } from "react";
import type { ExportParams, ActionReport } from "./api";
import { startExportV2, exportStatus, getActionReport, exportFileURL, exportCheck } from "./api";
import { ExportedList } from "./ExportedList";
// 懒加载：操作摘要面板仅在用户点击查看时加载，减少初始 bundle 大小
const ActionSummaryPanel = lazy(() => import("./ActionSummaryPanel").then(m => ({ default: m.ActionSummaryPanel })));
import { resolutionOptions, outputDims, RESOLUTION_TIERS } from "./exportDims";
import { fmtDuration } from "./mediaFmt";

const FPS_OPTIONS = [20, 24, 30, 60];
// 导出轮询参数：间隔与最大次数（超时后判定失败），降参重试的短边目标
const POLL_INTERVAL_MS = 1500;
const POLL_MAX_COUNT = 400;
const DOWNSCALE_RETRY_SHORT = 1080;
const VCODECS = ["", "libx264", "h264_qsv", "hevc_qsv"];
const VCODEC_LABELS: Record<string, string> = { "": "自动(编码)", "libx264": "libx264(软)", "h264_qsv": "h264_qsv", "hevc_qsv": "hevc_qsv" };

// 操作类型 → 中文标签（导出报告操作分布展示用）
const REPORT_ACTION_LABELS: Record<string, string> = {
  split: "分割", delete: "删除", move: "移动", duplicate: "复制", merge: "合并",
  transform: "变换", speed: "调速", volume: "音量", mute: "静音", freeze: "定格",
  reverse: "倒放", batch_delete: "批量删除",
};

// 导出页：选择参数 → 导出 → 轮询进度 → 结果/重试/降参重试 → 已导出管理。
// aspect 用于按当前输出比例计算各分辨率档位的真实宽高(bug7)。
export const ExportPage = memo(function ExportPage({ projectId, canExport, aspect = "16:9", sourceFps, durationSec = 0, onBackToEdit }: { projectId: number; canExport: boolean; aspect?: string; sourceFps?: number; durationSec?: number; onBackToEdit?: (projectId: number) => void }) {
  const defaultFps = sourceFps && sourceFps >= 1 ? Math.round(sourceFps) : 30;
  const [resolution, setResolution] = useState("1080p");
  const [fps, setFps] = useState(defaultFps);
  const fpsUserTouched = useRef(false);
  const [bitrate, setBitrate] = useState("");
  const [vcodec, setVcodec] = useState("");
  const [status, setStatus] = useState<"idle" | "running" | "done" | "failed">("idle");
  const [file, setFile] = useState("");
  // 导出失败原因（status==="failed" 时显示，P1-6）
  const [errorMessage, setErrorMessage] = useState("");
  const [refreshKey, setRefreshKey] = useState(0);
  const [showSummary, setShowSummary] = useState(false);
  // 导出进度（百分比 0-1 + 剩余时间估算），由后端 FFmpeg -progress 解析
  const [progress, setProgress] = useState(0);
  const [eta, setEta] = useState("");
  // 阶段4：导出完成后加载操作报告（采纳率/操作分布/编辑时长）
  const [report, setReport] = useState<ActionReport | null>(null);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);
  const pollCountRef = useRef(0);
  // 卸载保护：防止轮询回调在组件卸载后 setState (P1-11)
  const mountedRef = useRef(true);
  // 防双击触发双导出：setStatus("running") 是异步状态更新，DOM disabled 更新前
  // 第二次 click 仍会触发 onClick → run()，用 ref 同步守卫拦截 (M-4)
  const exportingRef = useRef(false);
  // 导出前检查结果：当 fallbackProxy>0 时弹窗确认是否用 720p proxy 继续
  // P2-FE-1: 类型与后端 exportCheck 返回对齐（含 ok 字段）
  const [exportCheckResult, setExportCheckResult] = useState<{ missing: number; fallback_proxy: number; ok: boolean } | null>(null);
  // 用户确认降级导出后，跳过检查直接执行；downscale 参数透传(降参重试场景)
  const pendingDownscaleRef = useRef<number | undefined>(undefined);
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

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (pollRef.current) clearInterval(pollRef.current);
    };
  }, []);

  // P1-UI-4 (v5.9): 降级弹窗 Esc 键关闭
  useEffect(() => {
    if (!exportCheckResult) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        cancelFallbackExport();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [exportCheckResult]);

  function params(): ExportParams {
    return { resolution, fps, bitrate, vcodec };
  }

  // 导出入口：先调用 exportCheck 检测源文件可用性
  // - missing>0 且无 proxy：直接失败提示
  // - fallback_proxy>0：弹窗询问是否用 720p proxy 继续
  // - ok：直接导出
  async function run(downscale?: number) {
    if (exportingRef.current) return;
    if (exportCheckResult) return;
    exportingRef.current = true;
    try {
      const r = await exportCheck(projectId);
      if (!mountedRef.current) { exportingRef.current = false; return; }
      if (r.missing > 0) {
        setStatus("failed");
        setErrorMessage(`有 ${r.missing} 个片段的源文件缺失且无代理文件可用，无法导出。请重新上传或重链源文件。`);
        exportingRef.current = false;
        return;
      }
      if (r.fallback_proxy > 0) {
        pendingDownscaleRef.current = downscale;
        // P2-FE-1: 直接透传 r（含 ok 字段），避免类型不匹配
        setExportCheckResult(r);
        exportingRef.current = false; // P2: 弹窗等待用户输入时重置，并非正在导出
        return;
      }
    } catch (e) {
      console.warn("exportCheck failed, fallback to direct export:", e instanceof Error ? e.message : e);
      pendingDownscaleRef.current = undefined;
    }
    exportingRef.current = false;
    await doExport(downscale);
  }

  // 用户确认用 proxy 降级导出
  async function confirmFallbackExport() {
    if (exportingRef.current) return; // P2: 防双击（doExport 同步设置 exportingRef=true 阻止二次进入）
    const ds = pendingDownscaleRef.current;
    pendingDownscaleRef.current = undefined;
    setExportCheckResult(null);
    await doExport(ds);
  }

  // 用户取消降级导出
  function cancelFallbackExport() {
    pendingDownscaleRef.current = undefined;
    setExportCheckResult(null);
    exportingRef.current = false;
  }

  // 实际执行导出（已通过检查或用户已确认）。startExportV2 + 启动轮询。
  async function doExport(downscale?: number) {
    // M-4：防双击触发双导出。ref 同步守卫，第二次调用直接返回。
    if (exportingRef.current) return;
    exportingRef.current = true;
    setStatus("running"); setFile("");
    setErrorMessage(""); // 重置错误消息，避免显示上一次的错误(P1-6)
    setReport(null); // 重置报告，避免显示上一次导出的旧数据
    setProgress(0); setEta(""); // 重置进度
    try {
      await startExportV2(projectId, params(), downscale);
    } catch (e) {
      if (!mountedRef.current) { exportingRef.current = false; return; }
      setStatus("failed");
      setErrorMessage(e instanceof Error ? e.message : ""); // 显示具体失败原因(P1-6)
      exportingRef.current = false; // 允许重试
      return;
    }
    if (pollRef.current) clearInterval(pollRef.current);
    pollCountRef.current = 0;
    pollRef.current = setInterval(async () => {
      // 卸载保护：组件卸载后不再 setState(P1-11)
      if (!mountedRef.current) {
        if (pollRef.current) clearInterval(pollRef.current);
        return;
      }
      pollCountRef.current++;
      if (pollCountRef.current > POLL_MAX_COUNT) {
        setStatus("failed");
        setErrorMessage("导出超时");
        exportingRef.current = false; // 允许重试
        if (pollRef.current) clearInterval(pollRef.current);
        return;
      }
      try {
        const st = await exportStatus(projectId);
        // 卸载保护：await 期间组件可能已卸载(P1-11)
        if (!mountedRef.current) {
          if (pollRef.current) clearInterval(pollRef.current);
          return;
        }
        if (st.status === "done") {
          setStatus("done"); setFile(st.file || "");
          setProgress(1); setEta(""); // 导出完成 → 100%
          exportingRef.current = false; // 导出完成，允许下次导出
          setRefreshKey((k) => k + 1);
          if (pollRef.current) clearInterval(pollRef.current);
          // 阶段4：导出完成后加载操作报告（失败不阻塞 UI）
          // v3.8 FE-V38-008: 补 mountedRef 卸载保护，避免 ExportPage 卸载后 setState
          getActionReport(projectId).then((r) => { if (mountedRef.current) setReport(r); }).catch(() => {});
        } else if (st.status === "failed") {
          setStatus("failed");
          setErrorMessage("导出失败");
          setProgress(0); setEta("");
          exportingRef.current = false; // 允许重试
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "running") {
          // 更新进度百分比和剩余时间（后端从 FFmpeg -progress 解析）
          if (typeof st.progress === "number") setProgress(st.progress);
          if (typeof st.eta === "string") setEta(st.eta);
        }
      } catch { /* 继续轮询 */ }
    }, POLL_INTERVAL_MS);
  }

  return (
    <div>
      <h4>导出</h4>
      <div style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: 6, alignItems: "center", fontSize: 13 }}>
        <label htmlFor="exp-res">分辨率</label>
        <select id="exp-res" style={{ fontSize: 16 }} value={resolution} onChange={(e) => setResolution(e.target.value)}>
          {resOptions.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
        </select>
        <label htmlFor="exp-fps">帧率</label>
        <select id="exp-fps" style={{ fontSize: 16 }} value={fps} onChange={(e) => { fpsUserTouched.current = true; setFps(Number(e.target.value)); }}>
          {fpsOptions.map((f) => <option key={f} value={f}>{f}</option>)}
        </select>
        <label htmlFor="exp-br">码率</label>
        <select id="exp-br" style={{ fontSize: 16 }} value={bitrate} onChange={(e) => setBitrate(e.target.value)}>
          <option value="">自动</option>
          <option value="2000k">2 Mbps</option>
          <option value="4000k">4 Mbps</option>
          <option value="8000k">8 Mbps</option>
          <option value="15000k">15 Mbps</option>
          <option value="35000k">35 Mbps</option>
        </select>
        <label htmlFor="exp-vc">编码</label>
        <select id="exp-vc" style={{ fontSize: 16 }} value={vcodec} onChange={(e) => setVcodec(e.target.value)}>
          {VCODECS.map((v) => <option key={v} value={v}>{VCODEC_LABELS[v] || v}</option>)}
        </select>
      </div>

      <div style={{ fontSize: 12, color: "#aaa", marginTop: 6 }}>
        将导出: {outW}×{outH} · {fps}fps · {bitrate || "自动码率"} · MP4 · 时长 {fmtDuration(durationSec)}
      </div>

      <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
        <button disabled={!canExport || status === "running" || !!exportCheckResult} onClick={() => run()} style={{ minHeight: 36, fontSize: 14, padding: "8px 16px" }}>
          {status === "running" ? "导出中…" : "开始导出"}
        </button>
        <button onClick={() => setShowSummary((v) => !v)} style={{ minHeight: 30, fontSize: 12, padding: "6px 8px" }}>操作摘要</button>
      </div>

      {status === "running" && (
        <div style={{ marginTop: 6, width: "100%", boxSizing: "border-box" }}>
          {/* 自定义进度条：与项目其他进度条（上传/采纳率）样式统一，避免原生 <progress> 跨浏览器渲染差异（审核 P0） */}
          <div style={{ background: "#333", height: 8, borderRadius: 4, overflow: "hidden" }}>
            {/* v4.3 FE-4: 用 transform: scaleX 替代 width 动画，GPU 合成层零回流 */}
            <div style={{ background: "#0a84ff", height: "100%", transform: `scaleX(${progress})`, transformOrigin: "left center", transition: "transform 0.3s" }} />
          </div>
          <div style={{ fontSize: 12, color: "#aaa", marginTop: 2, display: "flex", justifyContent: "space-between" }}>
            <span>{progress > 0 ? `${Math.round(progress * 100)}%` : "正在启动 FFmpeg..."}</span>
            {eta && <span>{eta}</span>}
          </div>
        </div>
      )}
      {status === "failed" && (
        <div style={{ marginTop: 6 }}>
          <div style={{ color: "#ff453a" }}>导出失败</div>
          {errorMessage && <div style={{ color: "#ff453a", fontSize: 12, marginTop: 2 }}>{errorMessage}</div>}
          <button disabled={!!exportCheckResult} onClick={() => run()} style={{ minHeight: 30, fontSize: 12, padding: "6px 8px" }}>重试</button>
          <button disabled={!!exportCheckResult} onClick={() => run(DOWNSCALE_RETRY_SHORT)} style={{ marginLeft: 6, minHeight: 30, fontSize: 12, padding: "6px 8px" }}>降参重试(1080p)</button>
        </div>
      )}
      {/* 导出前检查：部分源文件缺失但有 720p proxy 可用，弹窗询问是否降级导出 */}
      {exportCheckResult && (
        <div role="dialog" aria-modal="true" aria-labelledby="export-fallback-title" style={{ marginTop: 8, padding: 10, background: "#3a2a10", border: "1px solid #ff9800", borderRadius: 8, fontSize: 12 }}>
          <div id="export-fallback-title" style={{ color: "#ffb74d", fontWeight: "bold", marginBottom: 6 }}>⚠ 源文件缺失提示</div>
          <div style={{ color: "#ddd", marginBottom: 8 }}>
            有 <b>{exportCheckResult.fallback_proxy}</b> 个片段的源文件缺失，将使用 720p 代理文件导出，画质可能降低。是否继续导出？
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button onClick={confirmFallbackExport} aria-label="继续导出（720p）" style={{ minHeight: 32, fontSize: 13, padding: "6px 14px", background: "#ff9800", color: "#000", border: "none", borderRadius: 4, cursor: "pointer" }}>
              继续导出（720p）
            </button>
            <button onClick={cancelFallbackExport} aria-label="取消导出" style={{ minHeight: 32, fontSize: 13, padding: "6px 14px", background: "#444", color: "#ddd", border: "none", borderRadius: 4, cursor: "pointer" }}>
              取消
            </button>
          </div>
        </div>
      )}
      {status === "done" && file && (
        <video src={exportFileURL(file)} controls style={{ width: "100%", marginTop: 8, background: "#000" }} />
      )}

      {/* 阶段4：导出完成后显示操作报告（采纳率/操作分布/编辑时长） */}
      {status === "done" && report && (() => {
        // 防 NaN：total=0 时后端已兜底 rate=0，但前端再防御避免异常 JSON 渲染 "NaN%"（P2-F3）
        const adoptionRate = Number.isFinite(report.adoption.rate) ? report.adoption.rate : 0;
        const adoptionPct = Math.round(adoptionRate * 100);
        return (
        <div style={{ marginTop: 8, padding: 8, background: "#1c1c1e", borderRadius: 8, border: "1px solid #333", fontSize: 12 }}>
          <div style={{ marginBottom: 6, fontWeight: "bold" }}>导出报告</div>
          {/* 采纳率进度条 */}
          <div style={{ marginBottom: 8 }}>
            <div style={{ color: "#aaa", marginBottom: 4 }}>采纳率: {adoptionPct}%</div>
            <div style={{ background: "#333", height: 8, borderRadius: 4, overflow: "hidden" }}>
              <div style={{ background: "#30d158", height: "100%", width: `${adoptionPct}%` }} />
            </div>
            <div style={{ color: "#888", marginTop: 2 }}>
              已采纳 {report.adoption.accepted ?? 0} / {report.adoption.total ?? 0}
            </div>
          </div>
          {/* 操作分布列表（标签云形式，鼠标悬停 title 显示次数+占比） */}
          {Object.keys(report.action_distribution ?? {}).length > 0 && (
            <div style={{ marginBottom: 8 }}>
              <div style={{ color: "#aaa", marginBottom: 4 }}>操作分布</div>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                {Object.entries(report.action_distribution).map(([type, count]) => {
                  // 占比 = 该类型次数 / 总操作数；total=0 时避免除零
                  const total = report.total_actions ?? 0;
                  const pct = total > 0 ? Math.round((count / total) * 100) : 0;
                  return (
                    <span
                      key={type}
                      title={`${count} 次（${pct}%）`}
                      style={{ background: "#2c2c2e", padding: "2px 8px", borderRadius: 8 }}
                    >
                      {REPORT_ACTION_LABELS[type] ?? type}: {count}次
                    </span>
                  );
                })}
              </div>
            </div>
          )}
          {/* 编辑时长 + 总操作数 */}
          <div style={{ color: "#aaa" }}>
            <span>编辑时长: {fmtDuration(report.edit_duration_sec ?? 0)}</span>
            <span style={{ marginLeft: 12 }}>总操作数: {report.total_actions ?? 0}</span>
          </div>
        </div>
        );
      })()}

      {showSummary && (
        <Suspense fallback={<div style={{ padding: 12, color: "#888" }}>加载操作摘要...</div>}>
          <ActionSummaryPanel projectId={projectId} onClose={() => setShowSummary(false)} />
        </Suspense>
      )}

      <ExportedList projectId={projectId} refreshKey={refreshKey} onBackToEdit={onBackToEdit} />
    </div>
  );
});
