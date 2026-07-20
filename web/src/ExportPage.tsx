import { useEffect, useMemo, useRef, useState, memo, lazy, Suspense } from "react";
import type { ExportParams, ActionReport } from "./api";
import { startExportV2, exportStatus, cancelExport, getActionReport, exportFileURL, exportCheck } from "./api";
import { ExportedList } from "./ExportedList";
// 懒加载：操作摘要面板仅在用户点击查看时加载，减少初始 bundle 大小
const ActionSummaryPanel = lazy(() => import("./ActionSummaryPanel").then(m => ({ default: m.ActionSummaryPanel })));
import { resolutionOptions, outputDims, RESOLUTION_TIERS } from "./exportDims";
import { fmtDuration } from "./mediaFmt";

const FPS_OPTIONS = [20, 24, 30, 60];
// 导出轮询参数：间隔与无进展告警阈值（v5.15 P-07: 仅展示"无进展"提示，不再直接判失败，允许用户选择继续等待或取消）
const POLL_INTERVAL_MS = 1500;
const POLL_MAX_COUNT = 400;
const DOWNSCALE_RETRY_SHORT = 1080;
const VCODECS = ["", "libx264", "h264_qsv", "hevc_qsv"];
const VCODEC_LABELS: Record<string, string> = { "": "自动(编码)", "libx264": "libx264(软)", "h264_qsv": "h264_qsv", "hevc_qsv": "hevc_qsv" };

// v5.15 P-07: error_code → 中文友好文案映射（与后端 friendlyExportErrMsg 保持一致）。
// 旧客户端无 error_code 时回退到 error_message 原文。
const EXPORT_ERROR_CODE_MSG: Record<string, string> = {
  cancelled: "导出已取消",
  timeout: "导出超时（超过60分钟）",
  oom: "内存不足，请尝试降低分辨率或关闭其他应用",
  codec: "编码参数错误，请尝试更换编码器",
  io: "磁盘空间不足或无写入权限",
  probe: "源文件损坏或格式不支持",
  panic: "导出异常崩溃",
  interrupted: "程序异常中断，请重新导出",
  unknown: "导出失败",
};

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
  // v5.15 P-07: status 扩展 "cancelled"（用户主动取消，与 failed 区分，文案更友好）
  const [status, setStatus] = useState<"idle" | "running" | "done" | "failed" | "cancelled">("idle");
  const [file, setFile] = useState("");
  // 导出失败原因（status==="failed" 时显示，P1-6）
  // v5.15 P-07: 优先使用后端 error_message 友好文案；后端无 error_code 时回退到原 errorMessage
  const [errorMessage, setErrorMessage] = useState("");
  // v5.15 P-07: 错误分类代码（cancelled/timeout/oom/codec/io/probe/panic/interrupted/unknown）
  // 仅用于内部状态追踪，UI 展示使用 errorMessage（已通过 EXPORT_ERROR_CODE_MSG 映射为友好文案）
  const [, setErrorCode] = useState("");
  // v5.15 P-07: 自动重试次数（后端 RunWithRetry 内部计数，"第N次重试中…"展示用）
  const [retryCount, setRetryCount] = useState(0);
  // v5.15 P-07: 取消中状态（按钮 disabled + 显示"取消中…"）
  const [canceling, setCanceling] = useState(false);
  // v5.15 P-07: 取消确认弹窗（与 transferCancelRef/降级弹窗模式一致，避免误触）
  const [confirmCancel, setConfirmCancel] = useState(false);
  // v5.15 P-07: 无进展告警（POLL_MAX_COUNT 超时后仅提示，不再直接判失败，允许用户选择继续等待或取消）
  const [stalled, setStalled] = useState(false);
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
  // v5.15 P-07: 当前运行中的导出 ID（startExportV2 返回值），用于 cancel 端点定位
  const exportIdRef = useRef<number | undefined>(undefined);
  // v5.15 P-07: 防双击取消按钮（与 exportingRef 模式一致，ref 同步守卫避免重复触发 cancel API）
  const exportCancelRef = useRef(false);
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

  // v5.15.1: 取消确认弹窗 Esc → 继续导出（与降级弹窗一致）
  useEffect(() => {
    if (!confirmCancel) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !canceling) {
        abortCancel();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [confirmCancel, canceling]);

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
    setErrorCode(""); // v5.15 P-07: 重置错误代码
    setRetryCount(0); // v5.15 P-07: 重置重试次数
    setCanceling(false); // v5.15 P-07: 重置取消状态
    setStalled(false); // v5.15 P-07: 重置无进展告警
    exportIdRef.current = undefined; // v5.15 P-07: 重置 exportId
    setReport(null); // 重置报告，避免显示上一次导出的旧数据
    setProgress(0); setEta(""); // 重置进度
    try {
      const r = await startExportV2(projectId, params(), downscale);
      // v5.15 P-07: 保存 export_id 供 cancel 端点使用
      exportIdRef.current = r.export_id;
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
      // v5.15 P-07 P1: 移除10分钟硬超时失败，改为仅展示"无进展"提示。
      // 用户可选择继续等待（轮询继续）或点击「取消导出」主动终止，避免误判长时间正常导出为失败。
      if (pollCountRef.current > POLL_MAX_COUNT && !stalled) {
        setStalled(true);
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
          setStalled(false); // v5.15 P-07: 清除无进展告警
          exportingRef.current = false; // 导出完成，允许下次导出
          exportIdRef.current = undefined; // v5.15 P-07: 清除 exportId
          setRefreshKey((k) => k + 1);
          if (pollRef.current) clearInterval(pollRef.current);
          // 阶段4：导出完成后加载操作报告（失败不阻塞 UI）
          // v3.8 FE-V38-008: 补 mountedRef 卸载保护，避免 ExportPage 卸载后 setState
          getActionReport(projectId).then((r) => { if (mountedRef.current) setReport(r); }).catch(() => {});
        } else if (st.status === "cancelled" || (st.status === "failed" && st.error_code === "cancelled")) {
          // v5.15 P-07 / v5.15.1: cancelled 独立展示；兼容旧后端误写 failed+error_code=cancelled
          setStatus("cancelled");
          setErrorCode(st.error_code ?? "cancelled");
          setErrorMessage(st.error_message ?? "导出已取消");
          if (typeof st.progress === "number") setProgress(st.progress);
          setEta("");
          exportingRef.current = false;
          exportIdRef.current = undefined;
          setCanceling(false);
          setStalled(false);
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "failed") {
          // v5.15 P-07: 优先使用 error_code 映射的友好文案；无 error_code 时回退到 error_message 原文
          const code = st.error_code ?? "";
          const friendlyMsg = code ? (EXPORT_ERROR_CODE_MSG[code] ?? st.error_message ?? "导出失败") : (st.error_message ?? "导出失败");
          setStatus("failed");
          setErrorCode(code);
          setErrorMessage(friendlyMsg);
          // 保留最后已知进度（与后端 finalizeExportState 一致，不重置为 0）
          if (typeof st.progress === "number") setProgress(st.progress);
          setEta("");
          if (typeof st.retry_count === "number") setRetryCount(st.retry_count);
          exportingRef.current = false; // 允许重试
          exportIdRef.current = undefined;
          setStalled(false);
          if (pollRef.current) clearInterval(pollRef.current);
        } else if (st.status === "running") {
          // 更新进度百分比和剩余时间（后端从 FFmpeg -progress 解析）
          if (typeof st.progress === "number") setProgress(st.progress);
          if (typeof st.eta === "string") setEta(st.eta);
          // v5.15 P-07 P1: 展示重试状态（后端 RunWithRetry 内部计数）
          if (typeof st.retry_count === "number") setRetryCount(st.retry_count);
        }
      } catch { /* 继续轮询 */ }
    }, POLL_INTERVAL_MS);
  }

  // v5.15 P-07: 用户点击「取消导出」按钮 → 弹出确认弹窗（防误触）
  function onCancelClick() {
    if (exportCancelRef.current) return; // 防双击
    if (!exportIdRef.current) return; // 无活跃导出
    setConfirmCancel(true);
  }

  // v5.15 P-07: 用户确认取消 → 调用 cancelExport API
  async function confirmCancelExport() {
    if (exportCancelRef.current) return;
    const eid = exportIdRef.current;
    if (!eid) {
      setConfirmCancel(false);
      return;
    }
    exportCancelRef.current = true;
    setCanceling(true);
    try {
      await cancelExport(eid);
      // 不立即 setStatus("cancelled")，等待轮询返回 cancelled 终态（避免状态不一致）
      // 后端 goroutine 收到 cancel 信号后通过 finalizeExportState 写入 cancelled 终态
    } catch (e) {
      if (!mountedRef.current) { exportCancelRef.current = false; setCanceling(false); return; }
      // cancel 失败：恢复按钮状态，允许重试
      setCanceling(false);
      console.error("cancelExport failed:", e instanceof Error ? e.message : e);
      // 用户可再次点击按钮重试取消
    } finally {
      exportCancelRef.current = false;
      setConfirmCancel(false);
    }
  }

  // v5.15 P-07: 用户取消「取消导出」操作（关闭确认弹窗）
  function abortCancel() {
    setConfirmCancel(false);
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
        {/* v5.15 P-07: 导出进行中显示红色边框「取消导出」按钮（参考 StoragePanel 转移取消按钮模式） */}
        {status === "running" && (
          <button
            onClick={onCancelClick}
            disabled={canceling || !exportIdRef.current}
            aria-label="取消当前导出任务，当前进度将丢失"
            style={{
              minHeight: 36, fontSize: 14, padding: "8px 16px",
              background: canceling ? "#5a1f1f" : "transparent",
              color: canceling ? "#888" : "#ff453a",
              border: "1px solid #ff453a",
              borderRadius: 4,
              cursor: canceling ? "not-allowed" : "pointer",
              minWidth: 88, // 触摸目标≥44pt
            }}
          >
            {canceling ? "取消中…" : "取消导出"}
          </button>
        )}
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
            <span>
              {progress > 0 ? `${Math.round(progress * 100)}%` : "正在启动 FFmpeg..."}
              {/* v5.15 P-07 P1: 展示重试状态（后端 RunWithRetry 内部计数，首次=0不展示） */}
              {retryCount > 0 && <span style={{ marginLeft: 8, color: "#ffb74d" }}>第 {retryCount} 次重试中…</span>}
            </span>
            {eta && <span>{eta}</span>}
          </div>
          {/* v5.15 P-07 P1: 无进展告警（替代 10 分钟硬超时失败），允许用户选择继续等待或取消 */}
          {stalled && (
            <div style={{ fontSize: 12, color: "#ffb74d", marginTop: 4 }}>
              长时间未进展，建议取消后重试。如确信仍在导出可继续等待。
            </div>
          )}
        </div>
      )}
      {/* v5.15 P-07: 取消确认弹窗（与降级弹窗模式一致，防误触） */}
      {confirmCancel && (
        <div role="dialog" aria-modal="true" aria-labelledby="export-cancel-title" style={{ marginTop: 8, padding: 10, background: "#3a1010", border: "1px solid #ff453a", borderRadius: 8, fontSize: 12 }}>
          <div id="export-cancel-title" style={{ color: "#ff453a", fontWeight: "bold", marginBottom: 6 }}>取消导出确认</div>
          <div style={{ color: "#ddd", marginBottom: 8 }}>
            确定要取消导出吗？当前进度将丢失。
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button
              onClick={confirmCancelExport}
              disabled={canceling}
              aria-label="确认取消导出，当前进度将丢失"
              style={{ minHeight: 32, fontSize: 13, padding: "6px 14px", background: "#ff453a", color: "#fff", border: "none", borderRadius: 4, cursor: canceling ? "not-allowed" : "pointer" }}
            >
              {canceling ? "取消中…" : "确认取消"}
            </button>
            <button
              onClick={abortCancel}
              disabled={canceling}
              aria-label="不取消，继续导出"
              style={{ minHeight: 32, fontSize: 13, padding: "6px 14px", background: "#444", color: "#ddd", border: "none", borderRadius: 4, cursor: canceling ? "not-allowed" : "pointer" }}
            >
              继续导出
            </button>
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
      {/* v5.15 P-07: cancelled 状态展示（与 failed 区分，文案更友好） */}
      {status === "cancelled" && (
        <div style={{ marginTop: 6 }}>
          <div style={{ color: "#ffb74d" }}>导出已取消</div>
          {errorMessage && errorMessage !== "导出已取消" && (
            <div style={{ color: "#aaa", fontSize: 12, marginTop: 2 }}>{errorMessage}</div>
          )}
          <button disabled={!!exportCheckResult} onClick={() => run()} style={{ minHeight: 30, fontSize: 12, padding: "6px 8px", marginTop: 4 }}>重新导出</button>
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
