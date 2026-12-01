import { useEffect, useEffectEvent, useMemo, useRef, useState, useCallback, memo, lazy, Suspense } from "react";
import type { ExportParams, ActionReport, ExportStatus, ProgressMsg } from "./api";
import { ApiError, startExportV2, exportStatus, cancelExport, getActionReport, exportFileURL, exportCheck, connectProgress } from "./api";
import { ExportedList } from "./ExportedList";
// 懒加载：操作摘要面板仅在用户点击查看时加载，减少初始 bundle 大小
const ActionSummaryPanel = lazy(() => import("./ActionSummaryPanel").then(m => ({ default: m.ActionSummaryPanel })));
import { resolutionOptions, outputDims, RESOLUTION_TIERS } from "./exportDims";
import { fmtDuration } from "./mediaFmt";
import { formatError } from "./utils/formatError";

const FPS_OPTIONS = [20, 24, 25, 30, 50, 60];
// v5.16: 轮询退避 1.5s → 3s → 5s → 10s；有 progress 变化时重置到 1.5s
const POLL_INTERVALS_MS = [1500, 3000, 5000, 10000] as const;
const RECOVERY_POLL_MS = 10000;
// v5.16 P0-4: 自上次进度变化起超过 STALL_MS 弹出可交互 stalled 弹窗（禁止硬失败）
const STALL_MS = 10 * 60 * 1000;
const DOWNSCALE_RETRY_SHORT = 1080;
const PROXY_CONSENT_REQUIRED = "proxy_consent_required";

/** 按已运行时长选择轮询间隔（阶梯退避，上限 10s） */
// eslint-disable-next-line react-refresh/only-export-components -- 纯函数需由导出页回归测试直接验证。
export function pollIntervalForElapsed(elapsedMs: number): number {
  if (elapsedMs < 15_000) return POLL_INTERVALS_MS[0];
  if (elapsedMs < 60_000) return POLL_INTERVALS_MS[1];
  if (elapsedMs < 180_000) return POLL_INTERVALS_MS[2];
  return POLL_INTERVALS_MS[3];
}

/** 解析导出 WS 的 export_id（新字段优先；兼容旧消息 source_id=eid） */
// eslint-disable-next-line react-refresh/only-export-components -- 纯函数需由导出页回归测试直接验证。
export function resolveExportIdFromMsg(m: ProgressMsg): number | undefined {
  if (typeof m.export_id === "number" && m.export_id > 0) return m.export_id;
  if (typeof m.source_id === "number" && m.source_id > 0) return m.source_id;
  return undefined;
}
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
  insufficient_space: "数据盘剩余空间不足，无法准备导出素材。请腾出空间后重试。",
  probe: "源文件损坏或格式不支持",
  panic: "导出异常崩溃",
  interrupted: "程序异常中断，请重新导出",
  registration_pending: "成片尚未登记。可在「已导出」中查看或清理保留的文件。",
  [PROXY_CONSENT_REQUIRED]: "部分原视频已变化或不可用。请先确认是否使用代理视频继续导出。",
  source_changed: "原视频内容已变化，请重新关联原视频后再导出。",
  unknown: "导出失败",
};

function canRecoverExport(code: string | undefined) {
  return code === "interrupted" || code === "registration_pending";
}

// 操作类型 → 中文标签（导出报告操作分布展示用）
const REPORT_ACTION_LABELS: Record<string, string> = {
  split: "分割", delete: "删除", move: "移动", duplicate: "复制", merge: "合并",
  transform: "变换", speed: "调速", volume: "音量", mute: "静音", freeze: "定格",
  reverse: "倒放", batch_delete: "批量删除",
};

// 导出页：选择参数 → 导出 → 轮询进度 → 结果/重试/降参重试 → 已导出管理。
// aspect 用于按当前输出比例计算各分辨率档位的真实宽高(bug7)。
export const ExportPage = memo(function ExportPage({ projectId, canExport, aspect = "16:9", projectFPS = 30, onProjectFPSChange, durationSec = 0, onBackToEdit }: { projectId: number; canExport: boolean; aspect?: string; projectFPS?: number; onProjectFPSChange?: (fps: number) => Promise<void>; durationSec?: number; onBackToEdit?: (projectId: number) => void }) {
  const [resolution, setResolution] = useState("1080p");
  const [customShortSide, setCustomShortSide] = useState("1080");
  const [savingFPS, setSavingFPS] = useState(false);
  const [bitrate, setBitrate] = useState("");
  const [vcodec, setVcodec] = useState("");
  // v5.15 P-07: status 扩展 "cancelled"（用户主动取消，与 failed 区分，文案更友好）
  const [status, setStatus] = useState<"idle" | "running" | "done" | "failed" | "cancelled">("idle");
  const [file, setFile] = useState("");
  const [unplayableFile, setUnplayableFile] = useState("");
  // 导出失败原因（status==="failed" 时显示，P1-6）
  // v5.15 P-07: 优先使用后端 error_message 友好文案；后端无 error_code 时回退到原 errorMessage
  const [errorMessage, setErrorMessage] = useState("");
  const [errorCode, setErrorCode] = useState("");
  // v5.15 P-07: 自动重试次数（后端 RunWithRetry 内部计数，"第N次重试中…"展示用）
  const [retryCount, setRetryCount] = useState(0);
  // v5.15 P-07: 取消中状态（按钮 disabled + 显示"取消中…"）
  const [canceling, setCanceling] = useState(false);
  // v5.15 P-07: 取消确认弹窗（与 transferCancelRef/降级弹窗模式一致，避免误触）
  const [confirmCancel, setConfirmCancel] = useState<number | null>(null);
  const [checkingStatus, setCheckingStatus] = useState(true);
  // v5.16 P0-4: stalled 可交互弹窗（继续等待 / 取消→二次确认）；禁止 10 分钟硬失败
  const [stalledDialog, setStalledDialog] = useState(false);
  const [refreshKey, setRefreshKey] = useState(0);
  const [showSummary, setShowSummary] = useState(false);
  // 导出进度（百分比 0-1 + 剩余时间估算），由后端 FFmpeg -progress 解析
  const [progress, setProgress] = useState(0);
  const [eta, setEta] = useState("");
  const [preparing, setPreparing] = useState(false);
  // v5.16 P0-2: 失败「查看详情」展开 last_error
  const [lastError, setLastError] = useState("");
  const [showErrorDetail, setShowErrorDetail] = useState(false);
  // 阶段4：导出完成后加载操作报告（采纳率/操作分布/编辑时长）
  const [report, setReport] = useState<ActionReport | null>(null);
  const pollTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pollStartedAtRef = useRef(0);
  const lastProgressChangeAtRef = useRef(0);
  const lastProgressValRef = useRef(-1);
  const stallCheckTimerRef = useRef<ReturnType<typeof setInterval> | null>(null);
  // 卸载保护：防止轮询回调在组件卸载后 setState (P1-11)
  const mountedRef = useRef(true);
  // 防双击触发双导出：setStatus("running") 是异步状态更新，DOM disabled 更新前
  // 第二次 click 仍会触发 onClick → run()，用 ref 同步守卫拦截 (M-4)
  const exportingRef = useRef(false);
  // v5.15 P-07: 当前运行中的导出 ID（startExportV2 返回值），用于 cancel 端点定位
  const exportIdRef = useRef<number | undefined>(undefined);
  const deletedExportsRef = useRef(new Set<number>());
  const lastTaskStatusRef = useRef<string | undefined>(undefined);
  const lastTaskErrorCodeRef = useRef<string | undefined>(undefined);
  const requestEpochRef = useRef(0);
  const startPendingRef = useRef(false);
  // v5.15 P-07: 防双击取消按钮（与 exportingRef 模式一致，ref 同步守卫避免重复触发 cancel API）
  const cancelRequestIdRef = useRef<number | null>(null);
  const [proxyConfirmation, setProxyConfirmation] = useState<{ clipCount?: number; downscale?: number } | null>(null);
  const lastExportRequestRef = useRef<{ id: number; downscale?: number } | undefined>(undefined);
  const resOptions = useMemo(() => resolutionOptions(aspect), [aspect]);
  // 当前所选档位的实际输出宽高（用于导出摘要）
  const outTier = RESOLUTION_TIERS.find((t) => t.label === resolution);
  const customSize = Number(customShortSide);
  const customValid = customSize >= 480 && customSize <= 2160 && customSize % 2 === 0;
  const invalidSize = resolution === "custom" && !customValid;
  const shortSide = resolution === "custom" ? customSize : outTier?.short;
  const [outW, outH] = shortSide && !invalidSize ? outputDims(aspect, shortSide) : [0, 0];
  const fpsOptions = [...new Set([...FPS_OPTIONS, projectFPS])].sort((a, b) => a - b);

  async function changeProjectFPS(fps: number) {
    if (canExport || savingFPS || !onProjectFPSChange || fps === projectFPS) return;
    setSavingFPS(true);
    try {
      await onProjectFPSChange(fps);
    } finally {
      if (mountedRef.current) setSavingFPS(false);
    }
  }

  const stopTracking = useCallback(() => {
    if (pollTimerRef.current) {
      clearTimeout(pollTimerRef.current);
      pollTimerRef.current = null;
    }
    if (stallCheckTimerRef.current) {
      clearInterval(stallCheckTimerRef.current);
      stallCheckTimerRef.current = null;
    }
  }, []);

  // 重入先恢复服务端身份，订阅从挂载到离开持续接收任务变化。
  const restoreTracking = useEffectEvent(() => {
    mountedRef.current = true;
    requestEpochRef.current++;
    let live = true;
    exportIdRef.current = undefined;
    deletedExportsRef.current.clear();
    lastTaskStatusRef.current = undefined;
    lastTaskErrorCodeRef.current = undefined;
    lastExportRequestRef.current = undefined;
    startPendingRef.current = false;
    exportingRef.current = false;
    setCheckingStatus(true);
    setStatus("idle");
    setProxyConfirmation(null);
    setConfirmCancel(null);
    const disconnect = connectProgress(projectId, (msg) => {
      if (live) handleExportWsMsg(msg);
    }, () => { if (live) void syncExportStatus(); }, undefined, true);
    void syncExportStatus().then((loaded) => { if (live && !loaded) schedulePoll(); });
    return () => {
      live = false;
      mountedRef.current = false;
      requestEpochRef.current++;
      stopTracking();
      disconnect?.();
    };
  });
  useEffect(() => restoreTracking(), [projectId]);

  // P1-UI-4 (v5.9): 降级弹窗 Esc 键关闭
  useEffect(() => {
    if (!proxyConfirmation) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        cancelFallbackExport();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [proxyConfirmation]);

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

  // v5.16: stalled 弹窗 Esc = 继续等待
  useEffect(() => {
    if (!stalledDialog) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") {
        setStalledDialog(false);
        lastProgressChangeAtRef.current = Date.now();
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [stalledDialog]);

  function params(): ExportParams {
    return { resolution, fps: projectFPS, bitrate, vcodec, ...(resolution === "custom" ? { short_side: customSize } : {}) };
  }

  // 导出入口：先调用 exportCheck 检测源文件可用性
  // - missing>0 且无 proxy：直接失败提示
  // - fallback_proxy>0：弹窗询问是否用 720p proxy 继续
  // - ok：直接导出
  async function run(downscale?: number) {
    if (exportingRef.current || checkingStatus || (invalidSize && downscale === undefined)) return;
    const epoch = requestEpochRef.current;
    if (proxyConfirmation) return;
    exportingRef.current = true;
    try {
      const r = await exportCheck(projectId);
      if (!mountedRef.current || epoch !== requestEpochRef.current || lastTaskStatusRef.current === "running") return;
      if (r.missing > 0) {
        setStatus("failed");
        setErrorCode("");
        setErrorMessage(`有 ${r.missing} 个片段的原视频已变化或不可用，且没有可用的代理。请重新关联原视频后再导出。`);
        exportingRef.current = false;
        return;
      }
      if (r.fallback_proxy > 0) {
        setProxyConfirmation({ clipCount: r.fallback_proxy, downscale });
        exportingRef.current = false; // P2: 弹窗等待用户输入时重置，并非正在导出
        return;
      }
    } catch {
      // 即使浏览器预检超时，服务端也会检查实际输入并阻止未经确认的代理回退。
    }
    if (!mountedRef.current || epoch !== requestEpochRef.current || lastTaskStatusRef.current === "running") return;
    exportingRef.current = false;
    await doExport(downscale);
  }

  // 用户确认用 proxy 降级导出
  async function confirmFallbackExport() {
    if (exportingRef.current || !proxyConfirmation) return;
    const { downscale } = proxyConfirmation;
    setProxyConfirmation(null);
    await doExport(downscale, true);
  }

  // 用户取消降级导出
  function cancelFallbackExport() {
    setProxyConfirmation(null);
    exportingRef.current = false;
  }

  /** 进度数值变化时重置无进展计时，并重置轮询退避起点 */
  function noteProgressUpdate(p: number | undefined) {
    if (typeof p !== "number" || !Number.isFinite(p)) return;
    if (p < lastProgressValRef.current) return;
    if (p !== lastProgressValRef.current) {
      lastProgressValRef.current = p;
      lastProgressChangeAtRef.current = Date.now();
      // 有 progress 变化时重置退避计时起点 → 下一轮回到 1.5s
      pollStartedAtRef.current = Date.now();
      setStalledDialog(false);
    }
    setProgress(p);
  }

  /** 应用终态/运行态（WS 与轮询共用） */
  function applyExportStatus(st: ExportStatus) {
    const eid = st.export_id;
    const previous = exportIdRef.current;
    if (!mountedRef.current || !eid || deletedExportsRef.current.has(eid) ||
        (st.project_id != null && st.project_id !== projectId) || (previous != null && eid < previous)) return;
    const recovered = st.status === "done" && !!st.file && canRecoverExport(lastTaskErrorCodeRef.current);
    if (eid === previous && lastTaskStatusRef.current && lastTaskStatusRef.current !== "running" && !recovered) return;
    if (eid !== previous) resetTaskDisplay();
    exportIdRef.current = eid;
    lastTaskStatusRef.current = st.status;
    lastTaskErrorCodeRef.current = st.error_code;
    if (st.status !== "running") {
      setCanceling(false);
      setConfirmCancel(null);
    }
    if (st.status === "done") {
      setStatus("done");
      setFile(st.file || "");
      setErrorCode("");
      setErrorMessage("");
      setProgress(1);
      setEta("");
      setStalledDialog(false);
      setLastError("");
      setShowErrorDetail(false);
      exportingRef.current = false;
      setRefreshKey((k) => k + 1);
      stopTracking();
      const epoch = requestEpochRef.current;
      getActionReport(projectId).then((r) => {
        if (mountedRef.current && epoch === requestEpochRef.current && exportIdRef.current === eid) setReport(r);
      }).catch(() => {});
    } else if (st.status === "cancelled" || (st.status === "failed" && st.error_code === "cancelled")) {
      setStatus("cancelled");
      setErrorCode(st.error_code ?? "cancelled");
      setErrorMessage(st.error_message ?? "导出已取消");
      if (typeof st.progress === "number") setProgress(st.progress);
      setEta("");
      setLastError("");
      setShowErrorDetail(false);
      exportingRef.current = false;
      setCanceling(false);
      setStalledDialog(false);
      setRefreshKey((k) => k + 1);
      stopTracking();
    } else if (st.status === "failed") {
      const code = st.error_code ?? "";
      const friendlyMsg = EXPORT_ERROR_CODE_MSG[code] ?? st.error_message ?? "导出失败";
      setStatus("failed");
      setErrorCode(code);
      setErrorMessage(friendlyMsg);
      setLastError(st.last_error ?? "");
      setShowErrorDetail(false);
      if (typeof st.progress === "number") setProgress(st.progress);
      setEta("");
      if (typeof st.retry_count === "number") setRetryCount(st.retry_count);
      exportingRef.current = false;
      setStalledDialog(false);
      setRefreshKey((k) => k + 1);
      stopTracking();
      if (canRecoverExport(code)) schedulePoll();
    } else if (st.status === "running") {
      exportingRef.current = true;
      setStatus("running");
      setPreparing(st.preparing === true);
      if (!stallCheckTimerRef.current) startStallWatcher();
      if (st.progress === undefined || st.progress >= lastProgressValRef.current) {
        noteProgressUpdate(st.progress);
        if (typeof st.eta === "string") setEta(st.eta);
      }
      if (typeof st.retry_count === "number") setRetryCount((previousCount) => Math.max(previousCount, st.retry_count ?? 0));
      schedulePoll();
    }
  }

  async function syncExportStatus() {
    const epoch = requestEpochRef.current;
    try {
      const st = await exportStatus(projectId);
      if (!mountedRef.current || epoch !== requestEpochRef.current || startPendingRef.current) return true;
      if (!st) {
        setCheckingStatus(false);
        return true;
      }
      setCheckingStatus(false);
      applyExportStatus(st);
      return true;
    } catch {
      return false;
    }
  }

  function schedulePoll() {
    if (!mountedRef.current || pollTimerRef.current) return;
    const elapsed = Date.now() - pollStartedAtRef.current;
    const epoch = requestEpochRef.current;
    const waitingForRecovery = () => lastTaskStatusRef.current === "failed" && canRecoverExport(lastTaskErrorCodeRef.current);
    pollTimerRef.current = setTimeout(async () => {
      pollTimerRef.current = null;
      if (!mountedRef.current || epoch !== requestEpochRef.current) return;
      const loaded = await syncExportStatus();
      if (epoch === requestEpochRef.current && (!loaded || lastTaskStatusRef.current === "running" || waitingForRecovery())) schedulePoll();
    }, waitingForRecovery() ? RECOVERY_POLL_MS : pollIntervalForElapsed(elapsed));
  }

  function startStallWatcher() {
    if (stallCheckTimerRef.current) clearInterval(stallCheckTimerRef.current);
    stallCheckTimerRef.current = setInterval(() => {
      if (!mountedRef.current || !exportingRef.current) return;
      if (Date.now() - lastProgressChangeAtRef.current >= STALL_MS) {
        setStalledDialog(true);
      }
    }, 5000);
  }

  function handleExportWsMsg(m: ProgressMsg) {
    if (m.phase !== "export" || (m.project_id != null && m.project_id !== projectId) || startPendingRef.current) return;
    const eid = resolveExportIdFromMsg(m);
    const current = exportIdRef.current;
    if (!eid || deletedExportsRef.current.has(eid) || (current != null && eid < current)) return;
    if (eid === current && lastTaskStatusRef.current === "running" && m.status === "running") {
      applyExportStatus({ ...m, export_id: eid });
    } else if (eid !== current || lastTaskStatusRef.current === "running" || (m.status === "done" && canRecoverExport(lastTaskErrorCodeRef.current))) {
      // GET 提供当前身份、持久终态和文件；WS 终态只触发同步。
      void syncExportStatus().then((loaded) => { if (!loaded) schedulePoll(); });
    }
  }

  function handleDeletedExports(ids: number[]) {
    for (const id of ids) deletedExportsRef.current.add(id);
    const selected = exportIdRef.current;
    if (selected == null || !ids.includes(selected) || startPendingRef.current) return;
    const epoch = ++requestEpochRef.current;
    exportIdRef.current = undefined;
    lastTaskStatusRef.current = undefined;
    lastTaskErrorCodeRef.current = undefined;
    exportingRef.current = false;
    setStatus("idle");
    resetTaskDisplay();
    stopTracking();
    void syncExportStatus().then((loaded) => {
      if (!loaded && epoch === requestEpochRef.current) schedulePoll();
    });
  }

  function resetTaskDisplay() {
    setProxyConfirmation(null);
    setFile("");
    setErrorMessage("");
    setErrorCode("");
    setRetryCount(0);
    setCanceling(false);
    setConfirmCancel(null);
    setStalledDialog(false);
    setLastError("");
    setShowErrorDetail(false);
    setShowSummary(false);
    setReport(null);
    setProgress(0);
    setEta("");
    setPreparing(false);
    lastProgressValRef.current = -1;
    lastProgressChangeAtRef.current = Date.now();
    pollStartedAtRef.current = Date.now();
  }

  async function doExport(downscale?: number, allowProxyFallback = false) {
    if (exportingRef.current) return;
    exportingRef.current = true;
    startPendingRef.current = true;
    const epoch = ++requestEpochRef.current;
    const previous = exportIdRef.current;
    setStatus("running");
    resetTaskDisplay();
    stopTracking();
    try {
      const r = await startExportV2(projectId, {
        ...params(),
        ...(allowProxyFallback ? { allow_proxy_fallback: true } : {}),
      }, downscale);
      if (!mountedRef.current || epoch !== requestEpochRef.current) return;
      startPendingRef.current = false;
      lastExportRequestRef.current = { id: r.export_id, downscale };
      applyExportStatus({ status: "running", export_id: r.export_id });
      void syncExportStatus();
    } catch (e) {
      if (!mountedRef.current || epoch !== requestEpochRef.current) return;
      startPendingRef.current = false;
      const loaded = await syncExportStatus();
      if (!mountedRef.current || epoch !== requestEpochRef.current) return;
      if (exportIdRef.current !== previous || lastTaskStatusRef.current === "running") return;
      setStatus("failed");
      if (e instanceof ApiError && e.code === PROXY_CONSENT_REQUIRED) {
        setErrorCode(PROXY_CONSENT_REQUIRED);
        setErrorMessage(e.message);
        setProxyConfirmation({ downscale });
      } else {
        setErrorMessage(formatError("导出失败", "导出启动失败。建议：检查参数后重试，或刷新页面。", e));
      }
      exportingRef.current = false;
      if (!loaded) schedulePoll();
    }
  }

  // v5.15 P-07: 用户点击「取消导出」按钮 → 弹出确认弹窗（防误触）
  function onCancelClick() {
    if (cancelRequestIdRef.current === exportIdRef.current) return;
    if (!exportIdRef.current || lastTaskStatusRef.current !== "running") return;
    setConfirmCancel(exportIdRef.current ?? null);
  }

  // v5.16 P0-4: stalled 弹窗「取消导出」→ 必须二次确认（打开现有取消确认框，不直接打 API）
  function onStalledCancelClick() {
    setStalledDialog(false);
    setConfirmCancel(exportIdRef.current ?? null);
  }

  function onStalledContinue() {
    setStalledDialog(false);
    lastProgressChangeAtRef.current = Date.now();
  }

  // v5.15 P-07: 用户确认取消 → 调用 cancelExport API
  async function confirmCancelExport() {
    const eid = confirmCancel;
    if (eid != null && cancelRequestIdRef.current === eid) return;
    const epoch = requestEpochRef.current;
    if (!eid || eid !== exportIdRef.current || lastTaskStatusRef.current !== "running") {
      setConfirmCancel(null);
      return;
    }
    cancelRequestIdRef.current = eid;
    setCanceling(true);
    try {
      await cancelExport(eid);
      // 只有持久终态决定取消或成功。
    } catch {
      if (mountedRef.current && epoch === requestEpochRef.current && eid === exportIdRef.current) setCanceling(false);
    } finally {
      if (cancelRequestIdRef.current === eid) cancelRequestIdRef.current = null;
      if (mountedRef.current && epoch === requestEpochRef.current && eid === exportIdRef.current) {
        setConfirmCancel(null);
        void syncExportStatus();
      }
    }
  }

  function abortCancel() {
    setConfirmCancel(null);
  }

  return (
    <div>
      <h4>导出</h4>
      <div style={{ display: "grid", gridTemplateColumns: "auto 1fr", gap: 6, alignItems: "center", fontSize: 13 }}>
        <label htmlFor="exp-res">分辨率</label>
        <select id="exp-res" style={{ fontSize: 16 }} value={resolution} onChange={(e) => setResolution(e.target.value)}>
          {resOptions.map((r) => <option key={r.value} value={r.value}>{r.label}</option>)}
          <option value="custom">自定义</option>
        </select>
        {resolution === "custom" && <>
          <label htmlFor="exp-short-side">短边像素</label>
          <input id="exp-short-side" type="number" min={480} max={2160} step={2} value={customShortSide}
            onChange={(e) => setCustomShortSide(e.target.value)} aria-invalid={invalidSize}
            aria-describedby="exp-short-side-help" />
          <span id="exp-short-side-help" style={{ gridColumn: "2" }}>480–2160 之间的偶数</span>
        </>}
        <label htmlFor="exp-fps">帧率</label>
        <select id="exp-fps" style={{ fontSize: 16 }} value={projectFPS} disabled={canExport || savingFPS || !onProjectFPSChange}
          aria-describedby={canExport ? "exp-fps-lock" : undefined} onChange={(e) => { void changeProjectFPS(Number(e.target.value)); }}>
          {fpsOptions.map((f) => <option key={f} value={f}>{f}</option>)}
        </select>
        {canExport && <span id="exp-fps-lock" style={{ gridColumn: "2" }}>项目已有片段，帧率已锁定</span>}
        <label htmlFor="exp-br">码率</label>
        <select id="exp-br" style={{ fontSize: 16 }} value={bitrate} onChange={(e) => setBitrate(e.target.value)}>
          <option value="">自动</option>
          <option value="2000k">2 Mbps</option>
          <option value="1000k">1 Mbps</option>
          <option value="4000k">4 Mbps</option>
          <option value="8000k">8 Mbps</option>
          <option value="15000k">15 Mbps</option>
          <option value="35000k">35 Mbps</option>
          <option value="50000k">50 Mbps</option>
        </select>
        <label htmlFor="exp-vc">编码</label>
        <select id="exp-vc" style={{ fontSize: 16 }} value={vcodec} onChange={(e) => setVcodec(e.target.value)}>
          {VCODECS.map((v) => <option key={v} value={v}>{VCODEC_LABELS[v] || v}</option>)}
        </select>
      </div>

      <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 6 }}>
        将导出: {outW}×{outH} · {projectFPS}fps · {bitrate || "自动码率"} · MP4 · 时长 {fmtDuration(durationSec)}
      </div>

      <div style={{ marginTop: 8, display: "flex", gap: 8 }}>
        <button disabled={!canExport || checkingStatus || invalidSize || status === "running" || !!proxyConfirmation} onClick={() => run()} style={{ minHeight: "var(--toolbar-min-h)", fontSize: 14, padding: "8px 16px" }}>
          {status === "running" ? "导出中…" : "开始导出"}
        </button>
        {checkingStatus && <span role="status">正在确认导出状态…</span>}
        {/* v5.15 P-07: 导出进行中显示红色边框「取消导出」按钮（参考 StoragePanel 转移取消按钮模式） */}
        {status === "running" && (
          <button
            onClick={onCancelClick}
            disabled={canceling || lastTaskStatusRef.current !== "running"}
            aria-label="取消当前导出任务，当前进度将丢失"
            style={{
              minHeight: "var(--toolbar-min-h)", fontSize: 14, padding: "8px 16px",
              background: canceling ? "#5a1f1f" : "transparent",
              color: canceling ? "var(--color-viz-fallback)" : "var(--color-viz-delete)",
              border: "1px solid var(--color-error)",
              borderRadius: 4,
              cursor: canceling ? "not-allowed" : "pointer",
              minWidth: 88, // 触摸目标≥44pt
            }}
          >
            {canceling ? "取消中…" : "取消导出"}
          </button>
        )}
        <button onClick={() => setShowSummary((v) => !v)} style={{ minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "6px 8px" }}>操作摘要</button>
      </div>

      {status === "running" && (
        <div style={{ marginTop: 6, width: "100%", boxSizing: "border-box" }}>
          {/* 自定义进度条：与项目其他进度条（上传/采纳率）样式统一，避免原生 <progress> 跨浏览器渲染差异（审核 P0） */}
          <div style={{ background: "var(--color-border)", height: 8, borderRadius: 4, overflow: "hidden" }}>
            {/* v4.3 FE-4: 用 transform: scaleX 替代 width 动画，GPU 合成层零回流 */}
            <div style={{ background: "var(--color-accent-blue)", height: "100%", transform: `scaleX(${progress})`, transformOrigin: "left center", transition: "transform 0.3s" }} />
          </div>
          <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 2, display: "flex", justifyContent: "space-between" }}>
            <span>
              {preparing ? "正在准备素材" : progress > 0 ? `${Math.round(progress * 100)}%` : "正在启动 FFmpeg..."}
              {/* v5.15 P-07 P1: 展示重试状态（后端 RunWithRetry 内部计数，首次=0不展示） */}
              {retryCount > 0 && <span style={{ marginLeft: 8, color: "var(--color-warning)" }}>第 {retryCount} 次重试中…</span>}
            </span>
            {eta && <span>{eta}</span>}
          </div>
          {/* v5.16 P0-4: stalled 可交互弹窗（禁止硬失败） */}
          {stalledDialog && (
            <div
              role="dialog"
              aria-modal="true"
              aria-labelledby="export-stalled-title"
              style={{ marginTop: 8, padding: 10, background: "#3a2a10", border: "1px solid var(--color-warning)", borderRadius: 8, fontSize: 12 }}
            >
              <div id="export-stalled-title" style={{ color: "var(--color-warning)", fontWeight: "bold", marginBottom: 6 }}>导出进度停滞</div>
              <div style={{ color: "var(--color-text)", marginBottom: 8 }}>
                导出仍在进行中，长时间未检测到进度。是否继续等待？
              </div>
              <div style={{ display: "flex", gap: 8 }}>
                <button
                  onClick={onStalledContinue}
                  aria-label="继续等待导出"
                  style={{ minHeight: 44, fontSize: 13, padding: "6px 14px", background: "var(--color-warning)", color: "var(--color-bg)", border: "none", borderRadius: 4, cursor: "pointer" }}
                >
                  继续等待
                </button>
                <button
                  onClick={onStalledCancelClick}
                  aria-label="取消导出，将二次确认"
                  style={{ minHeight: 44, fontSize: 13, padding: "6px 14px", background: "transparent", color: "var(--color-error)", border: "1px solid var(--color-error)", borderRadius: 4, cursor: "pointer" }}
                >
                  取消导出
                </button>
              </div>
            </div>
          )}
        </div>
      )}
      {/* v5.15 P-07: 取消确认弹窗（与降级弹窗模式一致，防误触） */}
      {confirmCancel && (
        <div role="dialog" aria-modal="true" aria-labelledby="export-cancel-title" style={{ marginTop: 8, padding: 10, background: "#3a1010", border: "1px solid var(--color-error)", borderRadius: 8, fontSize: 12 }}>
          <div id="export-cancel-title" style={{ color: "var(--color-error)", fontWeight: "bold", marginBottom: 6 }}>取消导出确认</div>
          <div style={{ color: "var(--color-text)", marginBottom: 8 }}>
            确定要取消导出吗？当前进度将丢失。
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button
              onClick={confirmCancelExport}
              disabled={canceling}
              aria-label="确认取消导出，当前进度将丢失"
              style={{ minHeight: "var(--toolbar-min-h)", fontSize: 13, padding: "6px 14px", background: "var(--color-error)", color: "var(--color-accent-text)", border: "none", borderRadius: 4, cursor: canceling ? "not-allowed" : "pointer" }}
            >
              {canceling ? "取消中…" : "确认取消"}
            </button>
            <button
              onClick={abortCancel}
              disabled={canceling}
              aria-label="不取消，继续导出"
              style={{ minHeight: "var(--toolbar-min-h)", fontSize: 13, padding: "6px 14px", background: "var(--color-border-2)", color: "var(--color-text)", border: "none", borderRadius: 4, cursor: canceling ? "not-allowed" : "pointer" }}
            >
              继续导出
            </button>
          </div>
        </div>
      )}
      {status === "failed" && (
        <div style={{ marginTop: 6 }}>
          <div style={{ color: "var(--color-error)" }}>导出失败</div>
          {errorMessage && <div style={{ color: "var(--color-error)", fontSize: 12, marginTop: 2 }}>{errorMessage}</div>}
          {/* v5.16 P0-2: 失败「查看详情」展开 last_error */}
          {lastError && (
            <div style={{ marginTop: 6 }}>
              <button
                type="button"
                aria-expanded={showErrorDetail}
                aria-controls="export-error-detail"
                onClick={() => setShowErrorDetail((v) => !v)}
                style={{ minHeight: 44, fontSize: 13, padding: "6px 12px", background: "var(--color-border)", color: "var(--color-text)", border: "1px solid var(--color-border-2)", borderRadius: 4, cursor: "pointer" }}
              >
                {showErrorDetail ? "收起详情" : "查看详情"}
              </button>
              {showErrorDetail && (
                <div
                  id="export-error-detail"
                  role="region"
                  aria-label="技术错误详情"
                  style={{
                    marginTop: 6, padding: 8, background: "var(--color-surface)", border: "1px solid var(--color-border-2)", borderRadius: 4,
                    fontSize: 11, color: "var(--color-text-muted)",
                  }}
                >
                  <p style={{ margin: "0 0 6px 0", color: "var(--color-text-muted)", fontSize: 10 }}>以下为技术错误详情，供调试参考：</p>
                  <pre
                    style={{
                      margin: 0, whiteSpace: "pre-wrap", wordBreak: "break-all", maxHeight: 160, overflow: "auto",
                    }}
                  >
{lastError}
                  </pre>
                </div>
              )}
            </div>
          )}
          <button disabled={!!proxyConfirmation} onClick={() => run()} style={{ minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "6px 8px", marginTop: 6 }}>重试</button>
          <button disabled={!!proxyConfirmation} onClick={() => run(DOWNSCALE_RETRY_SHORT)} style={{ marginLeft: 6, minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "6px 8px" }}>降参重试(1080p)</button>
          {errorCode === PROXY_CONSENT_REQUIRED && (
            <button
              disabled={!canExport || invalidSize || !!proxyConfirmation}
              onClick={() => {
                const lastRequest = lastExportRequestRef.current;
                const downscale = lastRequest?.id === exportIdRef.current ? lastRequest?.downscale : undefined;
                setProxyConfirmation({ downscale });
              }}
            >
              使用代理重新导出…
            </button>
          )}
        </div>
      )}
      {/* v5.15 P-07: cancelled 状态展示（与 failed 区分，文案更友好） */}
      {status === "cancelled" && (
        <div style={{ marginTop: 6 }}>
          <div style={{ color: "var(--color-warning)" }}>导出已取消</div>
          {errorMessage && errorMessage !== "导出已取消" && (
            <div style={{ color: "var(--color-text-muted)", fontSize: 12, marginTop: 2 }}>{errorMessage}</div>
          )}
          <button disabled={!!proxyConfirmation} onClick={() => run()} style={{ minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "6px 8px", marginTop: 4 }}>重新导出</button>
        </div>
      )}
      {/* 导出前检查：部分源文件缺失但有 720p proxy 可用，弹窗询问是否降级导出 */}
      {proxyConfirmation && (
        <div role="dialog" aria-modal="true" aria-labelledby="export-fallback-title" style={{ marginTop: 8, padding: 10, background: "#3a2a10", border: "1px solid var(--color-warning)", borderRadius: 8, fontSize: 12 }}>
          <div id="export-fallback-title" style={{ color: "var(--color-warning)", fontWeight: "bold", marginBottom: 6 }}>⚠ 源文件缺失提示</div>
          <div style={{ color: "var(--color-text)", marginBottom: 8 }}>
            {proxyConfirmation.clipCount ? `有 ${proxyConfirmation.clipCount} 个片段的原视频已变化或不可用。` : "部分原视频已变化或不可用。"}
            本次导出可使用 720p 代理，画质可能降低，成片尺寸仍按导出设置。是否继续？
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button onClick={confirmFallbackExport} aria-label="继续导出（720p）" style={{ minHeight: "var(--toolbar-min-h)", fontSize: 13, padding: "6px 14px", background: "var(--color-warning)", color: "var(--color-bg)", border: "none", borderRadius: 4, cursor: "pointer" }}>
              继续导出（720p）
            </button>
            <button onClick={cancelFallbackExport} aria-label="取消导出" style={{ minHeight: "var(--toolbar-min-h)", fontSize: 13, padding: "6px 14px", background: "var(--color-border-2)", color: "var(--color-text)", border: "none", borderRadius: 4, cursor: "pointer" }}>
              取消
            </button>
          </div>
        </div>
      )}
      {status === "done" && file && (
        <>
          <video key={file} src={exportFileURL(file)} controls onError={() => setUnplayableFile(file)} onCanPlay={() => setUnplayableFile("")}
            style={{ width: "100%", marginTop: 8, background: "var(--color-bg)" }} />
          {unplayableFile === file && <p role="status">无法播放成片。请检查文件是否已移走或更换。</p>}
        </>
      )}

      {/* 阶段4：导出完成后显示操作报告（采纳率/操作分布/编辑时长） */}
      {status === "done" && report && (() => {
        // 防 NaN：total=0 时后端已兜底 rate=0，但前端再防御避免异常 JSON 渲染 "NaN%"（P2-F3）
        const adoptionRate = Number.isFinite(report.adoption.rate) ? report.adoption.rate : 0;
        const adoptionPct = Math.round(adoptionRate * 100);
        return (
        <div style={{ marginTop: 8, padding: 8, background: "var(--color-surface)", borderRadius: 8, border: "1px solid var(--color-border)", fontSize: 12 }}>
          <div style={{ marginBottom: 6, fontWeight: "bold" }}>导出报告</div>
          {/* 采纳率进度条 */}
          <div style={{ marginBottom: 8 }}>
            <div style={{ color: "var(--color-text-muted)", marginBottom: 4 }}>采纳率: {adoptionPct}%</div>
            <div style={{ background: "var(--color-border)", height: 8, borderRadius: 4, overflow: "hidden" }}>
              <div style={{ background: "var(--color-success)", height: "100%", width: `${adoptionPct}%` }} />
            </div>
            <div style={{ color: "var(--color-text-muted)", marginTop: 2 }}>
              已采纳 {report.adoption.accepted ?? 0} / {report.adoption.total ?? 0}
            </div>
          </div>
          {/* 操作分布列表（标签云形式，鼠标悬停 title 显示次数+占比） */}
          {Object.keys(report.action_distribution ?? {}).length > 0 && (
            <div style={{ marginBottom: 8 }}>
              <div style={{ color: "var(--color-text-muted)", marginBottom: 4 }}>操作分布</div>
              <div style={{ display: "flex", flexWrap: "wrap", gap: 6 }}>
                {Object.entries(report.action_distribution).map(([type, count]) => {
                  // 占比 = 该类型次数 / 总操作数；total=0 时避免除零
                  const total = report.total_actions ?? 0;
                  const pct = total > 0 ? Math.round((count / total) * 100) : 0;
                  return (
                    <span
                      key={type}
                      title={`${count} 次（${pct}%）`}
                      style={{ background: "var(--color-surface-3)", padding: "2px 8px", borderRadius: 8 }}
                    >
                      {REPORT_ACTION_LABELS[type] ?? type}: {count}次
                    </span>
                  );
                })}
              </div>
            </div>
          )}
          {/* 编辑时长 + 总操作数 */}
          <div style={{ color: "var(--color-text-muted)" }}>
            <span>编辑时长: {fmtDuration(report.edit_duration_sec ?? 0)}</span>
            <span style={{ marginLeft: 12 }}>总操作数: {report.total_actions ?? 0}</span>
          </div>
        </div>
        );
      })()}

      {showSummary && (
        <Suspense fallback={<div style={{ padding: 12, color: "var(--color-text-muted)" }}>加载操作摘要...</div>}>
          <ActionSummaryPanel projectId={projectId} onClose={() => setShowSummary(false)} />
        </Suspense>
      )}

      <ExportedList projectId={projectId} refreshKey={refreshKey} onBackToEdit={onBackToEdit} onDeleted={handleDeletedExports} />
    </div>
  );
});
