import { useEffect, useState, useRef, useCallback, useMemo, lazy, Suspense } from "react";
import type { Source, Clip, Keyframe, AIPlan, AIPlanItem, AISuggestionResult, Marker, HistoryList, HistoryMeta, HistoryState, HistoryIntent } from "./api";

// 模块级常量定义
const DEBOUNCE_TRANSFORM_MS = 800;
const DEBOUNCE_VOLUME_MS = 500;
const HEALTH_CHECK_INTERVAL_MS = 30000;
import { listSources, listClips, importSource, appendClip, pasteClip,
  splitClip, deleteClip, mergeNext, duplicateClip, moveClipDir, reorderClip, undo, redo,
  newGroup, joinGroup, leaveGroup, deleteGroup, duplicateGroup, moveGroup, dissolveGroup,
  setTransform as apiSetTransform, setAspect as apiSetAspect, setProjectFPS as apiSetProjectFPS, copyAttrs, replaceSource, getProject,
  setSpeed as apiSetSpeed, setVolume as apiSetVolume, batchDeleteClips,
  freezeClip, setReverse as apiSetReverse,
  listKeyframes, addKeyframe, updateKeyframe, deleteKeyframe,
  listMarkers, addMarker as apiAddMarker, deleteMarker as apiDeleteMarker,
  generateAIPlan, applyAIPlan, rejectAIPlan, parsePlanItems, getAIPlanStatus, getAIPlanLightweightStatus,
  getAISuggestion, acceptAISuggestion, rejectAISuggestion,
  cutClip, pasteClipCrossProject, listProjects,
  openProject, closeProject, relinkSource, type OpenProjectResult, withEditEpoch, apiUrl, requestDeadline, ApiError } from "./api";
import { OfflineBanner } from "./OfflineBanner";
import { StatusToasts } from "./StatusToasts";
import { health, getStorage } from "./api";
import type { Transform } from "./transform";
import { PreviewPlayer } from "./PreviewPlayer";
import { DiskAlertBanner } from "./DiskAlertBanner"; // v5.11 P-06 磁盘空间告警 banner
import { ParamPanel } from "./ParamPanel";
import { formatError } from "./utils/formatError";
// 懒加载：导出/素材浏览/素材库体积较大，按需加载减少初始 bundle 大小
const ExportedList = lazy(() => import("./ExportedList").then(m => ({ default: m.ExportedList })));
const ExportPage = lazy(() => import("./ExportPage").then(m => ({ default: m.ExportPage })));
const SourceBrowser = lazy(() => import("./SourceBrowser").then(m => ({ default: m.SourceBrowser })));
const SourceLibrary = lazy(() => import("./SourceLibrary").then(m => ({ default: m.SourceLibrary })));
import { Timeline } from "./Timeline";
import { useLowBandwidth } from "./useLowBandwidth";
import { PreviewQualitySetting } from "./PreviewQualitySetting";
import { EncoderStatus } from "./SettingsPanel";
import { ClipToolbar } from "./ClipToolbar";
import { GroupToolbar } from "./GroupToolbar";
import { AISuggestionBubble } from "./AISuggestionBubble";
import { StoragePanel } from "./StoragePanel"; // 切片42 存储管理面板
import { clipAtSec, clipStartsSec, scrollSecForOffset, rulerLabelSec, totalSec, fpsOfClip, clipDurSec, sourceFrameAt, splitFrameOffset } from "./timelineMath";

// AI 建议类型 → 简短中文标签（用于应用成功后的 toast 反馈，M2）
function suggestionActionLabel(t: string): string {
  switch (t) {
    case "suggest_split": return "分割";
    case "suggest_delete": return "删除";
    case "suggest_rotate": return "旋转";
    case "suggest_zoom": return "放大";
    default: return "调整";
  }
}

// 在提交后的 effect 中同步最新值，避免渲染阶段直接写入 ref。
function useLatest<T>(value: T) {
  const ref = useRef(value);
  useEffect(() => {
    ref.current = value;
  }, [value]);
  return ref;
}

type TransformValues = Transform & { fit_mode: string };
type TransformDraft = { value: TransformValues; epoch?: string; saved: boolean };
type TransformEdit = {
  persisted: TransformValues;
  draft?: TransformDraft;
  inFlight?: { draft: TransformDraft; result: Promise<boolean> };
  uncertain?: boolean;
};

function savedTransform(clip: Clip): TransformValues {
  return { tx: clip.tx ?? 0, ty: clip.ty ?? 0, scale: clip.scale || 1, rotation: clip.rotation ?? 0,
    flip_h: !!clip.flip_h, flip_v: !!clip.flip_v, fit_mode: clip.fit_mode ?? "custom" };
}

function sameGeometry(a: Transform, b: Transform) {
  return a.tx === b.tx && a.ty === b.ty && a.scale === b.scale && a.rotation === b.rotation &&
    a.flip_h === b.flip_h && a.flip_v === b.flip_v;
}

function sameTransform(a: TransformValues, b: TransformValues) {
  return a.fit_mode === b.fit_mode && sameGeometry(a, b);
}

type AttributeScope = {
  token: object;
  active: boolean;
  inFlight: number;
  dirty: Map<string, { saved: boolean }>;
  transforms: Map<number, TransformEdit>;
  writes: Set<Promise<unknown>>;
  writeRevision: number;
  markerReadSequence: number;
  markerReadPublished: number;
  markerMeta?: HistoryMeta;
  aspectFallbackRequested?: boolean;
  writeTail: Promise<unknown>;
  meta?: HistoryMeta;
  historyBusy: boolean;
  syncing: boolean;
  recovering: boolean;
  conflicted: boolean;
  intents: HistoryIntent[];
  appliedIntent?: HistoryIntent;
  confirmedKeyframes?: Keyframe[];
  abort: AbortController;
};

const MAX_HISTORY_COUNTER = 9223372036854775807n;
function validCounter(value: unknown): value is string {
  return typeof value === "string" && /^(0|[1-9][0-9]{0,18})$/.test(value) && BigInt(value) <= MAX_HISTORY_COUNTER;
}

function historyMeta(value: Partial<HistoryMeta>): HistoryMeta | undefined {
  if (value?.protocol !== 1 || !validCounter(value.edit_version) || !validCounter(value.history_epoch)) return undefined;
  return { protocol: 1, edit_version: value.edit_version, history_epoch: value.history_epoch };
}

function readMatchesEpoch(value: Partial<HistoryMeta> | undefined, meta: HistoryMeta | undefined) {
  if (!meta || !value) return true;
  const read = historyMeta(value);
  return !!read && read.history_epoch === meta.history_epoch && BigInt(read.edit_version) >= BigInt(meta.edit_version);
}

function historyOperationId(): string {
  if (typeof crypto.randomUUID === "function") return crypto.randomUUID();
  // randomUUID 需要安全连接，局域网 HTTP 仍可使用 getRandomValues。
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

function intentPrefix(projectId: number) {
  return `new-cut-history-v1:${apiUrl("/api/projects/")}:${projectId}:`;
}

function storedIntents(projectId: number): HistoryIntent[] {
  const prefix = intentPrefix(projectId);
  const keys: string[] = [];
  for (let index = 0; index < localStorage.length; index++) {
    const key = localStorage.key(index);
    if (key?.startsWith(prefix)) keys.push(key);
  }
  return keys.sort().flatMap((key) => {
    const raw = localStorage.getItem(key);
    if (raw === null) return [];
    const intent = JSON.parse(raw) as HistoryIntent;
    if (intent?.protocol !== 1 || intent.project_id !== projectId ||
        (intent.action !== "undo" && intent.action !== "redo") ||
        !/^[A-Za-z0-9_-]{16,128}$/.test(intent.operation_id) ||
        key !== prefix + intent.operation_id ||
        !validCounter(intent.expected_version) || !validCounter(intent.expected_history_epoch)) {
      throw new Error("无法读取已保存的历史命令");
    }
    return [intent];
  });
}

function confirmedHistory(result: HistoryState, intent: HistoryIntent): boolean {
  const meta = historyMeta(result);
  const r = result?.receipt;
  return !!meta && !!r && !!historyMeta(r) &&
    r.operation_id === intent.operation_id && r.project_id === intent.project_id &&
    r.action === intent.action && r.expected_version === intent.expected_version &&
    r.expected_history_epoch === intent.expected_history_epoch &&
    ["applied", "conflict", "nothing_to_undo", "nothing_to_redo", "project_deleted"].includes(r.outcome) &&
    (result.project_exists === false || (result.project_exists === true &&
      Array.isArray(result.clips) && Array.isArray(result.markers) && Array.isArray(result.keyframes) &&
      BigInt(meta.edit_version) >= BigInt(r.edit_version) && BigInt(meta.history_epoch) >= BigInt(r.history_epoch)));
}

export function EditorPage({ projectId, onBack }: { projectId: number; onBack: () => void }) {
  const [sources, setSources] = useState<Source[]>([]);
  const [clips, setClips] = useState<Clip[]>([]);
  const [pxPerSecond, setPxPerSecond] = useState(60); // 时间线缩放：像素/秒(≈旧 pxPerFrame 2 × 30fps)
  const [scrollSec, setScrollSec] = useState(0);
  const [playing, setPlaying] = useState(false);
  const [timelineScrubbing, setTimelineScrubbing] = useState(false);
  const [previewSettingsOpen, setPreviewSettingsOpen] = useState(false);
  const [timelineScrubCancelled, setTimelineScrubCancelled] = useState(false);
  const [previewProgressStartedWeak, setPreviewProgressStartedWeak] = useState<boolean | null>(null);
  const lowBandwidth = useLowBandwidth(true, playing || timelineScrubbing || previewProgressStartedWeak !== null);
  const [previewReadyProject, setPreviewReadyProject] = useState<number>();
  const previewReadyProjectRef = useRef<number>(undefined);
  const deferredPreviewReads = useRef<{ projectId: number; read: () => void } | null>(null);
  const lowBandwidthRef = useLatest(lowBandwidth);
  const [canUndo, setCanUndo] = useState(false);
  const [canRedo, setCanRedo] = useState(false);
  const [lastAction, setLastAction] = useState("");
  // 错误消息独立通道（红色背景），避免错误消息显示在绿色的 lastAction 提示条上造成语义混淆
  const [lastError, setLastError] = useState("");
  // 错误消息自动清除定时器：所有 setLastError 复用同一 timer，避免 30+ 处 setTimeout 重叠(P1-12)
  const errorTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clearErrorSoon = useCallback(() => {
    if (errorTimerRef.current) clearTimeout(errorTimerRef.current);
    errorTimerRef.current = setTimeout(() => { setLastError(""); }, 2000);
  }, []);
  // lastAction 消息自动清除定时器：与 errorTimerRef 同款单 timer 复用模式（K-4）
  // 替代 30+ 处匿名 `setTimeout(() => setLastAction(""), 2000)`，确保卸载时可清理
  const lastActionTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const clearLastActionSoon = useCallback(() => {
    if (lastActionTimerRef.current) clearTimeout(lastActionTimerRef.current);
    lastActionTimerRef.current = setTimeout(() => { setLastAction(""); }, 2000);
  }, []);
  const [transformVersion, setTransformVersion] = useState(0); // 最新历史刷新落地后同步属性
  const [historyBusy, setHistoryBusy] = useState(false);
  const [historyRefreshFailed, setHistoryRefreshFailed] = useState(false);
  const [connected, setOnline] = useState(() => navigator.onLine);
  const [conflict, setConflict] = useState<{ projectId: number; info: OpenProjectResult } | null>(null);
  const sessionConflict = conflict?.projectId === projectId ? conflict.info : null;
  const online = connected && !sessionConflict;
  const onlineRef = useLatest(online);
  const sessionReadOnlyRef = useLatest(!!sessionConflict);
  const sessionCheckVersion = useRef(0);
  const takeoverInProgress = useRef<number | null>(null);
  const [storageLow, setStorageLow] = useState(false);
  // v5.11 P-06: 磁盘剩余空间告警 banner 状态（与 storageLow 解耦，独立字段便于扩展）
  const [diskAlert, setDiskAlert] = useState<{ low: boolean; freePercent: number; thresholdGB: number }>({ low: false, freePercent: 0, thresholdGB: 0 });
  const [keyframes, setKeyframes] = useState<Keyframe[]>([]);
  const [markers, setMarkers] = useState<Marker[]>([]); // L-16 标记点（切片40 重新启用）
  // AI 计划状态 (L-06)：aiPlans 保存历史计划(最新的在前)，planItems 是当前要展示的覆盖层条目
  const [aiPlans, setAIPlans] = useState<AIPlan[]>([]);
  const [generatingPlan, setGeneratingPlan] = useState(false);
  const [applyingPlan, setApplyingPlan] = useState(false); // apply/reject loading 态，防止重复点击
  const [planItems, setPlanItems] = useState<AIPlanItem[]>([]);
  // AI 学习剪辑策略建议气泡 (L-05)：根据用户历史操作模式生成个性化建议
  const [aiSuggestion, setAISuggestion] = useState<AISuggestionResult | null>(null);
  const [suggestionLoading, setSuggestionLoading] = useState(false);
  const aiMountedRef = useRef(true); // 卸载保护，防止 setState on unmounted
  const attributeScopeToken = useMemo(() => ({ projectId }), [projectId]);
  const [previewDataScope, setPreviewDataScope] = useState<AttributeScope["token"]>();
  const attributeScopeRef = useRef<AttributeScope | null>(null);
  const historySyncPendingRef = useRef(false);
  useEffect(() => {
    const scope: AttributeScope = {
      token: attributeScopeToken, active: true, inFlight: 0, dirty: new Map(), transforms: new Map(), writes: new Set(), writeRevision: 0, markerReadSequence: 0, markerReadPublished: 0,
      writeTail: Promise.resolve(), historyBusy: false, syncing: false, recovering: false, conflicted: false,
      intents: [], abort: new AbortController(),
    };
    attributeScopeRef.current = scope;
    let unavailable = false;
    try {
      scope.intents = storedIntents(projectId);
    } catch {
      unavailable = true;
    }
    scope.historyBusy = unavailable || scope.intents.length > 0;
    historySyncPendingRef.current = scope.historyBusy;
    /* eslint-disable react-hooks/set-state-in-effect -- 项目切换时立即恢复已保存的历史保护。 */
    setHistoryBusy(scope.historyBusy);
    setHistoryRefreshFailed(unavailable);
    /* eslint-enable react-hooks/set-state-in-effect */
    return () => { scope.active = false; scope.abort.abort(); };
  }, [attributeScopeToken, projectId]);
  const getAttributeScope = useCallback(() => {
    const scope = attributeScopeRef.current;
    return scope?.active && scope.token === attributeScopeToken ? scope : null;
  }, [attributeScopeToken]);
  const runEdit = useCallback(function runEdit<T>(scope: AttributeScope | null, epoch: string | undefined, send: () => Promise<T>) {
    if (sessionReadOnlyRef.current) return Promise.reject(new Error("另一台设备正在编辑，这台设备只能查看。"));
    if (!scope || scope.historyBusy || scope.conflicted || getAttributeScope() !== scope) {
      return Promise.reject(new Error("编辑已暂停，请确认项目状态"));
    }
    const create = () => {
      if (sessionReadOnlyRef.current || getAttributeScope() !== scope || scope.conflicted || scope.meta?.history_epoch !== epoch) {
        return Promise.reject(new Error("编辑版本已变化，请重新编辑"));
      }
      try {
        return withEditEpoch(epoch, send);
      } catch (error) {
        return Promise.reject(error);
      }
    };
    const started = scope.writes.size ? scope.writeTail.then(create) : create();
    const pending = started.then((value) => {
      if (getAttributeScope() !== scope || scope.meta?.history_epoch !== epoch) {
        throw new Error("编辑版本已变化，请重新编辑");
      }
      return value;
    }).catch((error: unknown) => {
      if (getAttributeScope() === scope && error && typeof error === "object" &&
          "code" in error && error.code === "history_epoch_conflict") {
        scope.conflicted = true;
        setLastError("项目编辑历史已变化。已保留未保存的输入，请重新编辑或放弃。");
        setHistoryRefreshFailed(true);
      }
      throw error;
    }).finally(() => {
      scope.writes.delete(pending);
      scope.writeRevision++;
    });
    scope.writeRevision++;
    scope.writes.add(pending);
    scope.writeTail = pending.then(() => undefined, () => undefined);
    return pending;
  }, [getAttributeScope, sessionReadOnlyRef]);
  const aiReqId = useRef(0); // AI 建议请求序号，防快速切换片段时旧响应覆盖新结果（竞态保护，H1）
  // v5.20 P2-Perf-1: AI 计划异步轮询序号，防止多次点击「生成」时旧轮询覆盖新结果
  const aiPlanPollId = useRef(0);
  // v5.21 PERF-7: AbortController 引用，unmount 或重新点击「生成」时立即 abort 当前 sleep + fetch
  const aiPlanAbortRef = useRef<AbortController | null>(null);

  // 健康检查 + 磁盘空间轮询
  useEffect(() => {
    // v4.2 F1: cancelled 标志防止 unmount/projectId 切换后旧 fetch 回调 setState 到已卸载组件
    let cancelled = false;
    let healthGeneration = 0;
    const check = () => {
      const generation = ++healthGeneration;
      if (!navigator.onLine) {
        setOnline(false);
        return;
      }
      const setHealth = (ok: boolean) => {
        if (!cancelled && generation === healthGeneration) setOnline(ok && navigator.onLine);
      };
      health().then((h) => setHealth(h.ok)).catch(() => setHealth(false));
      // v5.11 P-06: 复用现有 30s 健康检查轮询，避免新增 60s 轮询；
      // 同一次 getStorage 请求既覆盖 storageLow 又覆盖 disk_alert_threshold_bytes/disk_free_low/disk_free_percent
      getStorage(projectId).then((s) => {
        if (cancelled) return;
        setStorageLow(s.low);
        // v5.11: 仅当后端配置了 disk_alert_threshold_bytes > 0 时才更新告警状态
        const thresholdBytes = s.disk_alert_threshold_bytes ?? 0;
        if (thresholdBytes > 0) {
          setDiskAlert({
            low: s.disk_free_low === true,
            // 剩余百分比（0-100）：后端已保留 2 位小数，前端直接展示
            freePercent: s.disk_free_percent ?? 0,
            thresholdGB: thresholdBytes / (1024 * 1024 * 1024),
          });
        } else {
          // 阈值禁用时强制清除告警状态（避免上次配置残留）
          setDiskAlert({ low: false, freePercent: 0, thresholdGB: 0 });
        }
      }).catch(() => {});
    };
    check();
    const id = setInterval(check, HEALTH_CHECK_INTERVAL_MS); // 每 30 秒检查
    // 监听浏览器 online/offline 事件，实现秒级离线感知（P1-C）
    // 30s 轮询间隔下，网络断开后用户最长等待 30s 才看到「断网只读」提示；
    // 浏览器事件可在网络变化的瞬间触发，弥补轮询延迟。
    const onOffline = () => {
      healthGeneration++;
      setOnline(false);
    };
    window.addEventListener('offline', onOffline);
    window.addEventListener('online', check);
    return () => {
      cancelled = true;
      clearInterval(id);
      window.removeEventListener('offline', onOffline);
      window.removeEventListener('online', check);
    };
  }, [projectId]);

  // Transform state (single source of truth)
  const [transform, setTransformState] = useState<Transform>({ tx: 0, ty: 0, scale: 1, rotation: 0, flip_h: false, flip_v: false });
  const [fitMode, setFitMode] = useState("custom");
  // v2.8 切片95 O-11: 变换模式开关（双指旋转/缩放/平移手势门控）
  const [transformMode, setTransformMode] = useState<'off'|'scale'|'rotate'>('off');
  const [aspect, setAspectState] = useState("16:9");
  const [projectFPS, setProjectFPS] = useState<number>();

  const handleTimelineScrubbing = useCallback((active: boolean, cancelled = false) => {
    setTimelineScrubbing(active);
    setTimelineScrubCancelled(cancelled);
    if (active) setPlaying(false);
  }, []);
  const handlePreviewProgressDragging = useCallback((active: boolean) => {
    setPreviewProgressStartedWeak(active ? lowBandwidth : null);
  }, [lowBandwidth]);
  const flushDeferredPreviewReads = useCallback(() => {
    if (deferredPreviewReads.current?.projectId === projectId) {
      const { read } = deferredPreviewReads.current;
      deferredPreviewReads.current = null;
      read();
    }
  }, [projectId]);
  const handlePreviewReady = useCallback(() => {
    previewReadyProjectRef.current = projectId;
    setPreviewReadyProject(projectId);
    flushDeferredPreviewReads();
  }, [projectId, flushDeferredPreviewReads]);
  const [activeGroupId, setActiveGroupId] = useState(0);
  const [clipboardAttrs, setClipboardAttrs] = useState<{tx:number;ty:number;scale:number;rotation:number;fit_mode:string;flip_h:boolean;flip_v:boolean} | null>(null);

  // 调速/音量/静音状态（与当前片段绑定，切换片段时从 clip 加载）
  const [speed, setSpeedState] = useState(1);
  const [volume, setVolumeState] = useState(1.0);
  const [muted, setMutedState] = useState(false);
  const [reverse, setReverseState] = useState(false);
  const volumeDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const pendingVolumeRef = useRef<{ clipId: number; volume: number } | null>(null); // 待保存的音量变更

  // 调色/淡入淡出状态（与当前片段绑定，切换片段时从 clip 加载）(L-02/L-10)
  const [color, setColorState] = useState({ brightness: 0, contrast: 1, saturation: 1, temperature: 0, tint: 0 });
  const [fadeInSec, setFadeInSec] = useState(0);
  const [fadeOutSec, setFadeOutSec] = useState(0);
  const colorDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // 淡入淡出独立防抖 ref，避免与调色共用导致 timer 互相覆盖(P1-2)
  const fadeDebounceRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  // refs 用于防抖回调中读取最新值，避免闭包捕获陈旧值
  const colorRef = useLatest(color);
  const fadeInRef = useLatest(fadeInSec);
  const fadeOutRef = useLatest(fadeOutSec);
  const transformRef = useLatest(transform);
  const fitModeRef = useLatest(fitMode);

  // 多选模式 + 批量删除
  const [multiSelectMode, setMultiSelectMode] = useState(false);
  const [selectedClipIds, setSelectedClipIds] = useState<Set<number>>(new Set());

  // O-06 磁吸对齐开关（默认开启，传给 Timeline 控制是否吸附到剪辑点/标记点）
  const [snapEnabled, setSnapEnabled] = useState(true);

  // O-08 剪切板：存储被剪切的片段信息（source_id + in/out_frame + quick_hash），供跨项目粘贴使用
  const [cutClipboard, setCutClipboard] = useState<{ sourceId: number; inFrame: number; outFrame: number; quickHash: string; freezeDuration?: number; reverse?: boolean } | null>(null);

  // Task 5: Tab 模式（剪辑/移动/属性/AI/素材/导出），默认剪辑 Tab
  type TabKey = 'cut' | 'move' | 'props' | 'ai' | 'src' | 'export';
  const [activeTab, setActiveTab] = useState<TabKey>('cut');

  const publishMarkers = useCallback((scope: AttributeScope, sequence: number, updated: HistoryList<Marker>) => {
    if (sequence < scope.markerReadPublished || !readMatchesEpoch(updated.historyMeta, scope.meta)) return false;
    const meta = updated.historyMeta && historyMeta(updated.historyMeta);
    if (meta && scope.markerMeta?.history_epoch === meta.history_epoch &&
        BigInt(meta.edit_version) < BigInt(scope.markerMeta.edit_version)) return false;
    scope.markerReadPublished = sequence;
    if (meta) scope.markerMeta = meta;
    setMarkers(updated);
    return true;
  }, []);

  // refresh 包 useCallback 以稳定引用，避免下游 useCallback/handler 把 refresh 作为依赖时每次 render 重建(L-3)
  // refreshReqId: 竞态保护，快速切换项目时旧响应不覆盖新响应（P2-10）
  const refreshReqId = useRef(0);
  const refresh = useCallback(async function refresh() {
    const scope = getAttributeScope();
    if (!scope) return; // 旧项目回调不得抢占新项目的刷新序号。
    const reqId = ++refreshReqId.current;
    const writeRevision = scope.writeRevision;
    const markerSequence = ++scope.markerReadSequence;
    try {
      const [sources, clipsResult] = await Promise.all([listSources(projectId), listClips(projectId)]);
      if (getAttributeScope() !== scope || reqId !== refreshReqId.current) return;
      setSources(sources);
      if (scope.historyBusy || scope.conflicted || scope.writes.size || scope.writeRevision !== writeRevision) return;
      const nextMeta = historyMeta(clipsResult);
      const previous = scope.meta;
      if (previous && (!nextMeta || BigInt(nextMeta.edit_version) < BigInt(previous.edit_version) ||
          BigInt(nextMeta.history_epoch) < BigInt(previous.history_epoch))) return;
      const liveClipIds = new Set((clipsResult.clips ?? []).map((clip) => clip.id));
      for (const key of scope.dirty.keys()) {
        if (!liveClipIds.has(Number(key.split(":")[0]))) scope.dirty.delete(key);
      }
      for (const id of scope.transforms.keys()) {
        if (!liveClipIds.has(id)) scope.transforms.delete(id);
      }
      if (scope.dirty.size) {
        if (nextMeta && previous && nextMeta.history_epoch !== previous.history_epoch) {
          scope.conflicted = true;
          setLastError("项目编辑历史已变化。已保留未保存的输入，请重新编辑或放弃。");
          setHistoryRefreshFailed(true);
        }
        return;
      }
      scope.meta = nextMeta;
      scope.transforms.clear();
      if (previous && nextMeta && previous.history_epoch !== nextMeta.history_epoch) {
        scope.historyBusy = true;
        scope.syncing = true;
        historySyncPendingRef.current = true;
        setHistoryBusy(true);
        setTransformVersion((v) => v + 1);
      }
      const current = clipsResult.clips ?? [];
      setClips(current);
      if (clipsResult.aspect_ratio) setAspectState(clipsResult.aspect_ratio);
      if (clipsResult.project_fps) setProjectFPS(clipsResult.project_fps);
      setCanUndo(clipsResult.can_undo ?? false);
      setCanRedo(clipsResult.can_redo ?? false);
      const isCurrentRead = () => getAttributeScope() === scope && reqId === refreshReqId.current;
      const readSupportingData = () => {
        if (!isCurrentRead()) return;
        void listMarkers(projectId).then((markers) => {
          if (isCurrentRead() && scope.writeRevision === writeRevision && !scope.conflicted) {
            publishMarkers(scope, markerSequence, markers);
          }
        }).catch((error) => {
          if (!isCurrentRead() || scope.historyBusy) return;
          setLastError(formatError("刷新标记失败", "刷新标记失败。建议：稍后重试，或检查网络连接。", error));
          clearErrorSoon();
        });
        // Current history replies already carry the aspect. Only a legacy
        // reply with no authoritative aspect needs an additional request.
        if (!clipsResult.aspect_ratio && !scope.meta && !scope.aspectFallbackRequested) {
          scope.aspectFallbackRequested = true;
          void getProject(projectId).then((project) => {
            if (getAttributeScope() === scope && !scope.meta && project.aspect_ratio) {
              setAspectState(project.aspect_ratio);
            }
          }).catch(() => {});
        }
      };
      if (lowBandwidthRef.current && previewReadyProjectRef.current !== projectId && totalSec(current, sources) > 0) {
        deferredPreviewReads.current = { projectId, read: readSupportingData };
      } else {
        deferredPreviewReads.current = null;
        readSupportingData();
      }
      return current;
    } catch (e) {
      if (getAttributeScope() !== scope || reqId !== refreshReqId.current || scope.historyBusy) return;
      setLastError(formatError("刷新失败", "刷新失败。建议：稍后重试，或检查网络连接。", e));
      clearErrorSoon();
    } finally {
      if (getAttributeScope() === scope && reqId === refreshReqId.current) {
        setPreviewDataScope(scope.token);
      }
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps -- useLatest returns a stable ref for this editor mount.
  }, [clearErrorSoon, projectId, getAttributeScope, publishMarkers]);
  // 切换项目时先清空 sources/clips/markers 再 refresh，防旧数据残留闪烁（P2-9）
  // 清空放在 useEffect 回调开头而非 refresh 内部，避免每次编辑后 refresh 都清空导致闪烁
  // 用 prevPidRef 跳过首次 mount 的清空（初始 state 已是空数组，无需再清），
  // 避免首次 mount 时 no-op setState 导致 refresh 推迟，影响依赖 clips 的回调测试时序
  const prevPidRef = useRef(projectId);
  useEffect(() => {
    if (prevPidRef.current !== projectId) {
      setSources([]);
      setClips([]);
      setMarkers([]);
      setProjectFPS(undefined);
      setPreviewReadyProject(undefined);
      previewReadyProjectRef.current = undefined;
      deferredPreviewReads.current = null;
      prevPidRef.current = projectId;
    }
    // eslint-disable-next-line react-hooks/set-state-in-effect -- 项目切换后必须拉取远端编辑状态。
    refresh();
  }, [projectId, refresh]);

  // 前台设备检查编辑权，接管后旧设备可继续播放和浏览。
  useEffect(() => {
    const controller = new AbortController();
    let checking = false;
    function check() {
      if (checking || takeoverInProgress.current === projectId ||
          !navigator.onLine || document.visibilityState === "hidden") return;
      checking = true;
      const version = ++sessionCheckVersion.current;
      openProject(projectId, undefined, controller.signal).then((info) => {
        if (controller.signal.aborted || version !== sessionCheckVersion.current) return;
        setConflict((previous) => {
          if (info.ok) return null;
          if (previous?.projectId === projectId && previous.info.started_at === info.started_at) return previous;
          return { projectId, info };
        });
      }).catch(() => {}).finally(() => { checking = false; });
    }
    check();
    const timer = setInterval(check, 2500);
    window.addEventListener("online", check);
    document.addEventListener("visibilitychange", check);
    return () => {
      controller.abort();
      clearInterval(timer);
      window.removeEventListener("online", check);
      document.removeEventListener("visibilitychange", check);
      closeProject(projectId).catch(() => {});
    };
  }, [projectId]);

  const handleForceAcquire = useCallback(async () => {
    if (!connected) { setLastError("离线模式：只读"); clearErrorSoon(); return; }
    const scope = getAttributeScope();
    if (!scope || takeoverInProgress.current === projectId) return;
    takeoverInProgress.current = projectId;
    ++sessionCheckVersion.current;
    try {
      const result = await openProject(projectId, true, scope.abort.signal);
      if (getAttributeScope() !== scope) return;
      if (result.ok) {
        setConflict(null);
        setLastAction("已接管编辑");
        void refresh();
      } else {
        setLastError("项目仍由另一台设备编辑，请稍后再试。");
      }
    } catch (error) {
      if (getAttributeScope() !== scope) return;
      setLastError(formatError("接管失败", "请检查网络并稍后重试。", error));
    } finally {
      if (takeoverInProgress.current === projectId) takeoverInProgress.current = null;
    }
    clearLastActionSoon();
    clearErrorSoon();
  }, [connected, getAttributeScope, clearLastActionSoon, clearErrorSoon, projectId, refresh]);

  // F-07 源重链：用户输入新路径后调用 relinkSource API，成功后刷新素材列表
  const handleRelink = useCallback(async (sourceId: number, newPath: string) => {
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    try {
      await relinkSource(projectId, sourceId, newPath);
      setLastAction("已重链源");
      refresh();
    } catch (e) {
      const message = e instanceof ApiError && e.code === "staging_busy"
        ? "数据目录繁忙，请稍后重试"
        : "源重链失败。建议：检查路径是否正确，或稍后重试。";
      setLastError(formatError("重链失败", message, e));
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, clearLastActionSoon, clearErrorSoon, projectId, refresh]);

  // SourceBrowser 上传失败等错误回调：走红色 lastError 通道（与绿色 lastAction 成功提示区分）
  // 包 useCallback 稳定引用，避免破坏 SourceBrowser 的 React.memo（P1 性能修复）
  const handleSourceBrowserError = useCallback((msg: string) => {
    setLastError(msg);
    clearErrorSoon();
  }, [clearErrorSoon]);

  // v5.12.2 P1-3 修复：StoragePanel 成功 toast 走绿色 lastAction 通道（与 onError 红色通道区分）
  const handleStorageSuccess = useCallback((msg: string) => {
    setLastAction(msg);
    clearLastActionSoon();
  }, [clearLastActionSoon]);

  // Timeline 实际宽度（由 ResizeObserver 通过 onWidthChange 回传），用于精确计算中线偏移
  // 修复：原先硬编码 195，手机屏幕宽度≠390 时 split 偏移、起点按钮中线移出开头
  const [timelineW, setTimelineW] = useState(390);
  // Sync transform from currentClip when it changes
  const centerOffsetSec = (timelineW / 2) / pxPerSecond; // 中线相对 scrollSec 的秒偏移
  const centerSec = scrollSec + centerOffsetSec; // 中线对应的时间线秒
  // 允许 scrollSec 负到 -centerOffsetSec(让播放头贴到 sec0)，但不更左(否则中线落到 sec<0)(issue1)
  // D6 v3.4: 增加上限 totalSec-centerOffsetSec，防止滚动到末尾后继续拖拽导致 centerSec 超出片段时长
  // （handleAddKeyframe 计算 timeInClip = centerSec - clipStartSec 时会超出片段时长 → 无效关键帧）
  // 包 useCallback 稳定引用，避免下游 inline 回调每次 render 重建(L-3)
  // timelineEndSec=0(空项目/初始化中)时不加上限，避免 scrollSec 被锁死在 -centerOffsetSec
  // P1-7 v3.5: 当 timelineEndSec < centerOffsetSec（时间线短于半屏宽度）时 upper 为负，
  // 会导致 scrollSec 被锁到负值无法滚动。此时不加上限，仅保留下限。
  const timelineEndSec = useMemo(() => totalSec(clips, sources), [clips, sources]);
  const waitingForInitialPreview = lowBandwidth && previewReadyProject !== projectId && timelineEndSec > 0;
  useEffect(() => {
    if (!lowBandwidth) {
      flushDeferredPreviewReads();
      return;
    }
    if (!waitingForInitialPreview) return;
    // Supporting reads yield to the first proxy load on a constrained link.
    // A failed decoder must not starve the timeline.
    const timer = window.setTimeout(handlePreviewReady, 1800);
    return () => window.clearTimeout(timer);
  }, [lowBandwidth, waitingForInitialPreview, handlePreviewReady, flushDeferredPreviewReads]);
  // v4.2 1.1: 稳定 onBackToEdit 引用，避免 ExportPage memo 被 inline 闭包击穿
  const handleBackToEdit = useCallback(() => { setActiveTab("cut"); }, []);
  // v5.11 P1-1: 稳定 DiskAlertBanner onCleanup 引用，避免 inline 闭包击穿 React.memo
  const handleDiskAlertCleanup = useCallback(() => { setActiveTab("export"); }, []);
  const clampScrollSec = useCallback(
    (s: number, offset = centerOffsetSec) => {
      const lower = -offset;
      const upper = timelineEndSec > offset ? timelineEndSec - offset : Number.MAX_SAFE_INTEGER;
      return Math.min(upper, Math.max(lower, s));
    },
    [centerOffsetSec, timelineEndSec]
  );
  // 派生数据用 useMemo 稳定引用，避免每次 EditorPage 重渲染时子组件（React.memo 包裹）因新引用而重渲染
  const clipStarts = useMemo(() => clipStartsSec(clips, sources), [clips, sources]);
  const currentClip = useMemo(() => clipAtSec(clips, sources, centerSec), [clips, sources, centerSec]);
  // 跟踪当前 clipId 的 ref，用于异步回滚时检查是否仍在原片段(P0-1)
  const currentClipIdRef = useLatest(currentClip?.id ?? null);
  const currentGroupId = currentClip?.group_id ?? 0;
  // 时间线/预览使用源真实 fps(四舍五入)，优先 clip.frame_fps(relink 安全)，回退 source.fps/30。
  const currentFps = useMemo(() => currentClip ? fpsOfClip(currentClip, sources) : 30, [currentClip, sources]);
  // 当前片段在源内的真实帧（播放头读数显示，贴合按真实帧编辑）
  // 调速片段时间线时长 = 源时长/speed，故时间线偏移需乘 speed 才能得到源内帧偏移
  // v4.3 FE-1: currentIdx 提升到 useMemo，播放时每帧不再重复 O(N) findIndex
  const currentIdx = useMemo(() => currentClip ? clips.findIndex((c) => c.id === currentClip.id) : -1, [currentClip, clips]);
  const currentClipStartSec = currentIdx >= 0 ? clipStarts[currentIdx] : 0;
  const currentSrcFrame = useMemo(
    () => currentClip ? sourceFrameAt(currentClip, centerSec - currentClipStartSec, currentFps) : 0,
    [currentClip, centerSec, currentClipStartSec, currentFps],
  );

  const [transformEditRevision, setTransformEditRevision] = useState(0);
  const transformTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const loadedClipId = useRef<number | null>(null); // transform 当前对应的片段，避免切换瞬间把旧值写到新片段
  const prevClipId = useRef<number | null>(null);

  const stageTransform = useCallback((clip: Clip, geometry: Transform, mode?: string) => {
    const scope = getAttributeScope();
    if (!online || !scope || scope.historyBusy || scope.conflicted ||
        previewDataScope !== scope.token || loadedClipId.current !== clip.id) return false;
    let edit = scope.transforms.get(clip.id);
    if (!edit) {
      edit = { persisted: savedTransform(clip) };
      scope.transforms.set(clip.id, edit);
    }
    const fit = mode ?? (sameGeometry(geometry, edit.persisted) ? edit.persisted.fit_mode : "custom");
    const value = { ...geometry, fit_mode: fit };
    setTransformState(geometry);
    setFitMode(fit);
    const key = `${clip.id}:transform`;
    if (!edit.inFlight && !edit.uncertain && sameTransform(value, edit.persisted)) {
      if (scope.dirty.get(key) === edit.draft) scope.dirty.delete(key);
      edit.draft = undefined;
    } else if (!edit.draft || !sameTransform(value, edit.draft.value)) {
      const draft = { value, epoch: scope.meta?.history_epoch, saved: false };
      edit.draft = draft;
      scope.dirty.set(key, draft);
    }
    setTransformEditRevision((revision) => revision + 1);
    return !!edit.draft;
  }, [online, getAttributeScope, previewDataScope]);

  const flushTransform = useCallback(async (onlyClipId?: number): Promise<boolean> => {
    const scope = getAttributeScope();
    if (!scope || !onlineRef.current || scope.historyBusy || scope.conflicted) return false;
    if (transformTimerRef.current && (onlyClipId === undefined || scope.transforms.get(onlyClipId)?.draft)) {
      clearTimeout(transformTimerRef.current);
      transformTimerRef.current = null;
    }
    const owns = (id: number, edit: TransformEdit, epoch: string | undefined) =>
      getAttributeScope() === scope && scope.transforms.get(id) === edit && scope.meta?.history_epoch === epoch && !scope.conflicted;
    let saved = false;
    for (const [id, edit] of scope.transforms) {
      if (onlyClipId !== undefined && id !== onlyClipId) continue;
      if (edit.inFlight) {
        const running = edit.inFlight;
        saved = await running.result || saved;
        if (!edit.draft || edit.draft === running.draft || edit.inFlight) continue;
      }
      const draft = edit.draft;
      const key = `${id}:transform`;
      if (!draft || scope.dirty.get(key) !== draft || !owns(id, edit, draft.epoch) || !onlineRef.current || scope.historyBusy) continue;
      const publish = (value: TransformValues) => {
        edit.persisted = value;
        setClips(prev => prev.map(clip => clip.id === id ? { ...clip, ...value } : clip));
        const latest = edit.draft;
        if (latest && sameTransform(latest.value, value) && scope.dirty.get(key) === latest) {
          latest.saved = true;
          edit.draft = undefined;
          scope.dirty.delete(key);
        }
      };
      const result = (async () => {
        let sent = false;
        scope.inFlight++;
        try {
          const reconcile = async () => {
            const state = await listClips(projectId);
            if (!owns(id, edit, draft.epoch)) return false;
            const meta = historyMeta(state);
            if (meta && draft.epoch !== undefined && meta.history_epoch !== draft.epoch) {
              scope.conflicted = true;
              setLastError("项目编辑历史已变化。已保留未保存的输入，请重新编辑或放弃。");
              setHistoryRefreshFailed(true);
              return false;
            }
            if (!readMatchesEpoch(state, scope.meta)) return false;
            const clip = state.clips.find(clip => clip.id === id);
            if (!clip) return false;
            if (meta) scope.meta = meta;
            edit.uncertain = false;
            publish(savedTransform(clip));
            if (!scope.historyBusy) {
              setCanUndo(state.can_undo ?? false);
              setCanRedo(state.can_redo ?? false);
            }
            return true;
          };
          // 响应丢失时先查实际保存值。已落库的值不再发送 PATCH。
          if (edit.uncertain && !await reconcile()) return false;
          if (edit.draft !== draft) return !edit.draft;
          if (sameTransform(draft.value, edit.persisted)) {
            publish(edit.persisted);
            return false;
          }
          const receipt = await runEdit(scope, draft.epoch, () => {
            if (!onlineRef.current || edit.draft !== draft || !owns(id, edit, draft.epoch)) {
              throw new Error("变换编辑已变化");
            }
            sent = true;
            return apiSetTransform(projectId, id, draft.value);
          });
          if (!owns(id, edit, draft.epoch)) return false;
          const clip = receipt.clips?.find(clip => clip.id === id);
          if (!clip || receipt.changed === undefined) {
            edit.uncertain = true;
            return await reconcile() && !edit.draft;
          }
          edit.uncertain = false;
          publish(savedTransform(clip));
          if (scope.dirty.get(key) === draft) {
            // 服务端可能归一化输入。有效回执确认的是该次命令的持久化结果。
            draft.saved = true;
            scope.dirty.delete(key);
            edit.draft = undefined;
          }
          if (receipt.changed && !scope.historyBusy) {
            setCanUndo(true);
            setCanRedo(false);
          }
          return receipt.changed;
        } catch (error) {
          if (owns(id, edit, draft.epoch) && sent) {
            edit.uncertain = true;
            setLastError(formatError("保存变换失败", "已保留变换输入，可在重连后确认或再次保存。", error));
            clearErrorSoon();
          }
          return false;
        } finally { scope.inFlight--; }
      })();
      edit.inFlight = { draft, result };
      try {
        saved = await result || saved;
      } finally {
        edit.inFlight = undefined;
        if (owns(id, edit, draft.epoch) && edit.draft && edit.draft !== draft) {
          setTransformEditRevision(revision => revision + 1);
        }
      }
    }
    return saved;
    // eslint-disable-next-line react-hooks/exhaustive-deps -- useLatest returns a stable ref for this editor mount.
  }, [projectId, getAttributeScope, runEdit, clearErrorSoon]);

  // flush 调色/淡入淡出待保存数据（切换片段或卸载时调用）
  const flushColor = useCallback(async (clipId: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy) return;
    if (!colorDebounceRef.current && !fadeDebounceRef.current) return; // 无待保存的调色/淡入淡出变更
    // 离线时保留 timer，待在线时重试(P1-B)
    if (!online) return;
    // 对抗性审查 B1：跨项目污染防护
    if (!clips.some(c => c.id === clipId)) return;
    if (colorDebounceRef.current) { clearTimeout(colorDebounceRef.current); colorDebounceRef.current = null; }
    if (fadeDebounceRef.current) { clearTimeout(fadeDebounceRef.current); fadeDebounceRef.current = null; }
    const colorEdit = scope.dirty.get(`${clipId}:color`), fadeEdit = scope.dirty.get(`${clipId}:fade`);
    scope.inFlight++;
    try {
      await runEdit(writeScope, writeEpoch, () => apiSetTransform(projectId, clipId, {
        brightness: colorRef.current.brightness,
        contrast: colorRef.current.contrast,
        saturation: colorRef.current.saturation,
        temperature: colorRef.current.temperature,
        tint: colorRef.current.tint,
        fade_in_sec: fadeInRef.current,
        fade_out_sec: fadeOutRef.current,
      }));
      if (colorEdit) colorEdit.saved = true;
      if (fadeEdit) fadeEdit.saved = true;
      if (getAttributeScope() !== scope) return;
      if (scope.dirty.get(`${clipId}:color`) === colorEdit) scope.dirty.delete(`${clipId}:color`);
      if (scope.dirty.get(`${clipId}:fade`) === fadeEdit) scope.dirty.delete(`${clipId}:fade`);
      setCanUndo(true);
    } catch { /* 保留真实 dirty，历史操作不能覆盖尚未保存的输入。 */ }
    finally { scope.inFlight--; }
  }, [online, clips, projectId, colorRef, fadeInRef, fadeOutRef, getAttributeScope, runEdit]);

  // flush 音量待保存数据（切换片段或卸载时调用）
  const flushVolume = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy) return;
    if (!volumeDebounceRef.current) return; // 无待保存的音量变更
    // 离线时保留待保存数据，待在线时重试(P1-B)
    if (!online) return;
    clearTimeout(volumeDebounceRef.current);
    volumeDebounceRef.current = null;
    const p = pendingVolumeRef.current;
    pendingVolumeRef.current = null;
    if (!p) return;
    // 对抗性审查 B1：跨项目污染防护
    if (!clips.some(c => c.id === p.clipId)) return;
    const edit = scope.dirty.get(`${p.clipId}:volume`);
    scope.inFlight++;
    try {
      await runEdit(writeScope, writeEpoch, () => apiSetVolume(projectId, p.clipId, p.volume, false));
      if (edit) edit.saved = true;
      if (getAttributeScope() !== scope) return;
      if (scope.dirty.get(`${p.clipId}:volume`) === edit) scope.dirty.delete(`${p.clipId}:volume`);
      setCanUndo(true);
    } catch { /* 保留真实 dirty，历史操作不能覆盖尚未保存的输入。 */ }
    finally { scope.inFlight--; }
  }, [projectId, online, clips, getAttributeScope, runEdit]);

  // 切换片段时保存上一片段真实留下的编辑。
  useEffect(() => {
    const cur = currentClip?.id ?? null;
    if (prevClipId.current !== null && prevClipId.current !== cur) {
      void flushTransform(prevClipId.current);
      // flush 调色/淡入淡出（离线时由 flushColor 内部守卫保留 timer）
      flushColor(prevClipId.current);
      // flush 音量（离线时由 flushVolume 内部守卫保留待保存数据）
      flushVolume();
    }
    prevClipId.current = cur;
  }, [currentClip?.id, flushTransform, flushColor, flushVolume]);

  // v2.8 切片95 O-11: 切换片段时退出变换模式，避免变换手势跨片段污染
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect -- 片段切换必须关闭上一片段的手势模式。
    setTransformMode('off');
  }, [currentClip?.id]);

  // 用户编辑和重连只调度实际存在的草稿，载入的持久化参数不会启动定时器。
  useEffect(() => {
    const scope = getAttributeScope();
    if (!online || !scope || scope.historyBusy || scope.conflicted ||
        ![...scope.transforms.values()].some(edit => !!edit.draft)) return;
    const timer = setTimeout(() => {
      transformTimerRef.current = null;
      void flushTransform();
    }, DEBOUNCE_TRANSFORM_MS);
    transformTimerRef.current = timer;
    return () => {
      clearTimeout(timer);
      if (transformTimerRef.current === timer) transformTimerRef.current = null;
    };
  }, [online, transformEditRevision, flushTransform, getAttributeScope]);

  // 组件卸载时 flush 未保存的 transform/调色/音量并清理防抖定时器，防止丢失和泄漏
  useEffect(() => {
    const scope = getAttributeScope();
    return () => {
      // F2_UNMOUNT_STALE_WRITE_20261024：撤销/重做已发出且列表未同步（含撤销在途、刷新未决或失败）期间，
      // 三处待保存数据均为历史操作前的旧同步值，回写会被后端当成新的真实变换历史，必须跳过；
      // 该窗口内 dirty 必为空，跳过不会丢失真实未保存编辑。
      if (scope && !scope.conflicted && !historySyncPendingRef.current) {
        // eslint-disable-next-line react-hooks/exhaustive-deps -- 离开时必须读取最新联网状态。
        if (onlineRef.current && navigator.onLine) {
          for (const [id, edit] of scope.transforms) {
            const draft = edit.draft;
            if (draft && !edit.inFlight && !edit.uncertain && draft.epoch === scope.meta?.history_epoch &&
                scope.dirty.get(`${id}:transform`) === draft && !sameTransform(draft.value, edit.persisted)) {
              withEditEpoch(draft.epoch, () => apiSetTransform(projectId, id, draft.value)).catch(() => {});
            }
          }
        }
        // flush 调色/淡入淡出（fire-and-forget）
        const loadedId = loadedClipId.current;
        if (loadedId != null && (scope.dirty.has(`${loadedId}:color`) || scope.dirty.has(`${loadedId}:fade`))) {
          /* eslint-disable react-hooks/exhaustive-deps -- 卸载清理必须读取 useLatest 保存的最后一次编辑值。 */
          withEditEpoch(scope.meta?.history_epoch, () => apiSetTransform(projectId, loadedId, {
            brightness: colorRef.current.brightness,
            contrast: colorRef.current.contrast,
            saturation: colorRef.current.saturation,
            temperature: colorRef.current.temperature,
            tint: colorRef.current.tint,
            fade_in_sec: fadeInRef.current,
            fade_out_sec: fadeOutRef.current,
          })).catch(() => {});
          /* eslint-enable react-hooks/exhaustive-deps */
        }
        // flush 音量（fire-and-forget）
        const vp = pendingVolumeRef.current;
        if (vp && scope.dirty.has(`${vp.clipId}:volume`)) {
          pendingVolumeRef.current = null;
          withEditEpoch(scope.meta?.history_epoch, () => apiSetVolume(projectId, vp.clipId, vp.volume, false)).catch(() => {});
        }
      }
      // 清理可能残留的防抖定时器
      if (volumeDebounceRef.current) {
        clearTimeout(volumeDebounceRef.current);
        volumeDebounceRef.current = null;
      }
      if (colorDebounceRef.current) {
        clearTimeout(colorDebounceRef.current);
        colorDebounceRef.current = null;
      }
      if (fadeDebounceRef.current) {
        clearTimeout(fadeDebounceRef.current);
        fadeDebounceRef.current = null;
      }
      // 清理错误/操作提示定时器，防止卸载后 setState（K-2/K-4）
      // 同时清空消息文本：projectId 切换时旧提示不再相关，避免 UX 残留（P2-4）
      if (errorTimerRef.current) {
        clearTimeout(errorTimerRef.current);
        errorTimerRef.current = null;
      }
      if (lastActionTimerRef.current) {
        clearTimeout(lastActionTimerRef.current);
        lastActionTimerRef.current = null;
      }
      setLastError("");
      setLastAction("");
    };
  }, [projectId, getAttributeScope]); // eslint-disable-line react-hooks/exhaustive-deps

  // 同片段的回执更新持久化值。若还有新草稿，编辑界面继续显示该草稿。
  useEffect(() => {
    if (currentClip) {
      const edit = getAttributeScope()?.transforms.get(currentClip.id);
      const { fit_mode, ...geometry } = edit?.draft?.value ?? edit?.persisted ?? savedTransform(currentClip);
      /* eslint-disable react-hooks/set-state-in-effect -- 当前片段切换时需同步服务端持久化参数到本地编辑状态。 */
      setTransformState(geometry);
      setFitMode(fit_mode);
      loadedClipId.current = currentClip.id;
      /* eslint-enable react-hooks/set-state-in-effect */
    } else {
      loadedClipId.current = null;
    }
  }, [currentClip, transformVersion, getAttributeScope]);

  // 切换片段时同步 speed/volume/muted/reverse/color/fade 到本地状态（transformVersion 覆盖 undo/redo 场景）
  useEffect(() => {
    if (currentClip) {
      /* eslint-disable react-hooks/set-state-in-effect -- 当前片段切换时需同步服务端持久化参数到本地编辑状态。 */
      setSpeedState(currentClip.speed ?? 1);
      setVolumeState(currentClip.volume ?? 1.0);
      setMutedState(currentClip.muted ?? false);
      setReverseState(currentClip.reverse ?? false);
      setColorState({
        brightness: currentClip.brightness ?? 0,
        contrast: currentClip.contrast ?? 1,
        saturation: currentClip.saturation ?? 1,
        temperature: currentClip.temperature ?? 0,
        tint: currentClip.tint ?? 0,
      });
      setFadeInSec(currentClip.fade_in_sec ?? 0);
      setFadeOutSec(currentClip.fade_out_sec ?? 0);
      /* eslint-enable react-hooks/set-state-in-effect */
    }
  }, [currentClip?.id, transformVersion]); // eslint-disable-line react-hooks/exhaustive-deps

  // 本地属性落地后再删除持久 intent。卸载发生在此之前时，重开继续确认原命令。
  useEffect(() => {
    const scope = getAttributeScope();
    if (!scope?.syncing) return;
    queueMicrotask(() => {
      if (getAttributeScope() !== scope || !scope.syncing) return;
      scope.syncing = false;
      const settled = scope.appliedIntent;
      scope.appliedIntent = undefined;
      try {
        if (settled) localStorage.removeItem(intentPrefix(projectId) + settled.operation_id);
        scope.intents = storedIntents(projectId);
        if (settled && scope.intents.some((intent) => intent.operation_id === settled.operation_id)) throw new Error("历史命令仍待确认");
        scope.historyBusy = scope.intents.length > 0 || (scope.conflicted && scope.dirty.size === 0);
        historySyncPendingRef.current = scope.historyBusy || scope.conflicted;
        setHistoryBusy(scope.historyBusy);
        setHistoryRefreshFailed(scope.intents.length > 0 || (scope.conflicted && scope.dirty.size > 0));
      } catch {
        setHistoryRefreshFailed(true);
        setLastError("历史结果已同步，命令记录仍待确认。");
      }
    });
  }, [transformVersion, getAttributeScope, projectId]);

  // 关键帧加载请求序号，防止快速切换片段时旧请求后返回覆盖新结果（竞态保护）
  const kfReqId = useRef(0);
  // 切换片段或历史同步后加载该片段的关键帧。
  useEffect(() => {
    const scope = getAttributeScope();
    const reqId = ++kfReqId.current;
    queueMicrotask(() => {
      if (reqId !== kfReqId.current || getAttributeScope() !== scope) return;
      if (!currentClip || !scope) { setKeyframes([]); return; }
      if (scope.confirmedKeyframes) {
        setKeyframes(scope.confirmedKeyframes.filter((frame) => frame.clip_id === currentClip.id));
        scope.confirmedKeyframes = undefined;
      }
    });
    if (!currentClip || !scope) return;
    const epoch = scope.meta?.history_epoch;
    listKeyframes(projectId, currentClip.id)
      .then((kfs) => {
        if (reqId === kfReqId.current && getAttributeScope() === scope && scope.meta?.history_epoch === epoch &&
            !scope.historyBusy && readMatchesEpoch(kfs.historyMeta, scope.meta)) setKeyframes(kfs);
      })
      .catch(() => {});
  }, [currentClip?.id, projectId, transformVersion, getAttributeScope]); // eslint-disable-line react-hooks/exhaustive-deps

  // 项目中所有已存在的组 ID（从 clips 派生，按 id 升序保证顺序稳定），用于"加入本组"选择目标组
  const existingGroupIds = useMemo(
    () => [...new Set(clips.filter(c => c.group_id).map(c => c.group_id as number))].sort((a, b) => a - b),
    [clips],
  );
  // GroupToolbar 下拉框选项：组 #ID 格式
  const groupOptions = useMemo(
    () => existingGroupIds.map((id) => ({ id, label: `组 #${id}` })),
    [existingGroupIds],
  );
  // 用户主动解散/清空活动组时标记，避免 useEffect 自动跳到其他组（审核 P1 修复）
  const userClearedGroupRef = useRef(false);
  // D5 v3.4: 批量删除防双击 ref。第一次点击 await 期间 selectedClipIds 未清空，
  // 第二次点击会复用闭包内相同 selectedClipIds 发起第二次 API → 状态不一致。
  const deletingRef = useRef(false);
  // P1-FE-2 (v5.9): 粘贴防双击 ref，与 deletingRef 模式一致。
  // 第一次点击 await 期间 cutClipboard 未清空，第二次点击会用相同 after_clip_id 插入重复片段。
  const pastingRef = useRef(false);
  useEffect(() => {
    if (currentGroupId !== 0) {
      // 当前片段已分组 → 活动组 = 当前片段所在组
      userClearedGroupRef.current = false;
      /* eslint-disable react-hooks/set-state-in-effect -- 活动组由当前片段和项目组数据派生。 */
      setActiveGroupId(currentGroupId);
    } else if (!userClearedGroupRef.current && existingGroupIds.length > 0 && !existingGroupIds.includes(activeGroupId)) {
      // 当前片段未分组但项目中有组，且 activeGroupId 无效（未设置或组已被删除）→ 自动选第一个
      const gid = existingGroupIds[0];
      if (gid !== undefined) setActiveGroupId(gid);
      /* eslint-enable react-hooks/set-state-in-effect */
    }
  }, [currentGroupId, existingGroupIds, activeGroupId]);

  // 包 useCallback 稳定引用，避免破坏 ClipToolbar 的 React.memo(L-3)
  const handleSplit = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const clipIdx = clips.findIndex((c) => c.id === currentClip.id);
    if (clipIdx < 0) { setLastError("找不到片段"); clearErrorSoon(); return; }
    const offsetSec = centerSec - clipStarts[clipIdx]; // 中线在片段内的偏移(秒)
    const offsetWithin = splitFrameOffset(currentClip, currentFps, offsetSec);
    if (offsetWithin === null) {
      setLastError("分割位置无效（中线在片段边界上）");
      clearErrorSoon();
      return;
    }
    await flushTransform();
    try {
      const res = await runEdit(writeScope, writeEpoch, () => splitClip(projectId, currentClip.id, offsetWithin));
      setCanUndo(true); setCanRedo(false);
      setLastAction(res?.warning ? `分割完成（${res.warning}）` : "分割完成");
    } catch (e) {
      setLastError(formatError("分割失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, clips, centerSec, clipStarts, currentFps, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const handleDelete = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    try {
      await runEdit(writeScope, writeEpoch, () => deleteClip(projectId, currentClip.id));
      setCanUndo(true); setCanRedo(false); setLastAction("已删除");
    } catch (e) {
      setLastError(formatError("删除失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const handleMerge = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    await flushTransform();
    try {
      await runEdit(writeScope, writeEpoch, () => mergeNext(projectId, currentClip.id));
      setCanUndo(true); setCanRedo(false); setLastAction("合并完成");
    } catch (e) {
      setLastError(formatError("合并失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const handleDuplicate = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    await flushTransform();
    try {
      const res = await runEdit(writeScope, writeEpoch, () => duplicateClip(projectId, currentClip.id));
      setCanUndo(true); setCanRedo(false);
      setLastAction(res?.warning ? `已复制（${res.warning}）` : "已复制");
    } catch (e) {
      setLastError(formatError("复制失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  // 整个拖动只提交一个结构操作，锚点使用目标块首片段的持久 ID。
  const handleReorder = useCallback(async (fromClipId: number, toIndex: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; }
    const fromIdx = clips.findIndex((c) => c.id === fromClipId);
    if (fromIdx < 0 || toIndex < 0 || toIndex > clips.length) return;
    if (toIndex === fromIdx || (toIndex === fromIdx + 1 && !clips[fromIdx].group_id)) return;
    const beforeClipId = clips[toIndex]?.id ?? 0;
    await flushTransform();
    try {
      await runEdit(writeScope, writeEpoch, () => reorderClip(projectId, fromClipId, beforeClipId));
      setLastAction("已重排序");
    } catch (e) {
      setLastError(formatError("重排序失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    await refresh();
  }, [online, clips, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const handleMove = useCallback(async (dir: -1 | 1) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const idx = clips.findIndex((c) => c.id === currentClip.id);
    if (idx < 0) return;
    if ((dir < 0 && idx === 0) || (dir > 0 && idx === clips.length - 1)) {
      setLastAction(dir < 0 ? "已在最左" : "已在最右");
      clearLastActionSoon();
      return;
    }
    // 记录移动前播放头在该片段内的相对偏移(秒)，移动后保持不变(bug2)
    const starts = clipStartsSec(clips, sources);
    const offsetWithinSec = centerSec - starts[idx];
    await flushTransform(); // 先保存未提交的变换，避免被结构编辑覆盖
    try {
      // 按方向移动后从权威顺序计算播放头位置。
      await runEdit(writeScope, writeEpoch, () => moveClipDir(projectId, currentClip.id, dir));
      setCanUndo(true); setCanRedo(false); setLastAction(dir < 0 ? "已左移" : "已右移");
      const newClips = await refresh();
      if (newClips?.length && getAttributeScope() === writeScope) {
        setScrollSec(clampScrollSec(scrollSecForOffset(newClips, sources, currentClip.id, offsetWithinSec, centerOffsetSec)));
      }
    } catch (e) {
      if (getAttributeScope() !== writeScope || writeScope?.meta?.history_epoch !== writeEpoch) return;
      setLastError(formatError("移动失败", "操作未能完成。建议：稍后重试，或刷新页面后再次尝试。", e));
      void refresh();
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, currentClip, clips, sources, centerSec, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, clampScrollSec, centerOffsetSec, getAttributeScope, runEdit]);
  const gNew = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    await flushTransform();
    try { await runEdit(writeScope, writeEpoch, () => newGroup(projectId, currentClip.id)); setCanUndo(true); setLastAction("已新建分组"); }
    catch (e) { setLastError(formatError("新建分组失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentClip, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const gJoin = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip || !activeGroupId) return;
    await flushTransform();
    try { await runEdit(writeScope, writeEpoch, () => joinGroup(projectId, currentClip.id, activeGroupId)); setCanUndo(true); setLastAction("已加入本组"); }
    catch (e) { setLastError(formatError("加入失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentClip, activeGroupId, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const gLeave = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    try { await runEdit(writeScope, writeEpoch, () => leaveGroup(projectId, currentClip.id)); setCanUndo(true); setLastAction("已移出分组"); }
    catch (e) { setLastError(formatError("移出失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentClip, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const gDelete = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentGroupId) return;
    try { await runEdit(writeScope, writeEpoch, () => deleteGroup(projectId, currentGroupId)); setCanUndo(true); setLastAction("已删除整组"); }
    catch (e) { setLastError(formatError("删除组失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentGroupId, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const gDuplicate = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentGroupId) return;
    try { await runEdit(writeScope, writeEpoch, () => duplicateGroup(projectId, currentGroupId)); setCanUndo(true); setLastAction("已复制整组"); }
    catch (e) { setLastError(formatError("复制组失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentGroupId, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  const gMove = useCallback(async (dir: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentGroupId || !currentClip) return;
    // 记录选中片段内的相对偏移(秒)，整组移动后让播放头跟随该片段(issue2)
    const idx = clips.findIndex((c) => c.id === currentClip.id);
    const offsetWithinSec = idx >= 0 ? centerSec - clipStarts[idx] : 0;
    try {
      await runEdit(writeScope, writeEpoch, () => moveGroup(projectId, currentGroupId, dir));
      setCanUndo(true); setLastAction(dir < 0 ? "整组左移" : "整组右移");
      const newClips = await refresh();
      if (newClips?.length && getAttributeScope() === writeScope) {
        setScrollSec(clampScrollSec(scrollSecForOffset(newClips, sources, currentClip.id, offsetWithinSec, centerOffsetSec)));
      }
    } catch (e) {
      if (getAttributeScope() !== writeScope || writeScope?.meta?.history_epoch !== writeEpoch) return;
      setLastError(formatError("移动组失败", "操作未能完成。建议：稍后重试。", e));
      void refresh();
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, currentGroupId, currentClip, clips, centerSec, clipStarts, clearLastActionSoon, clearErrorSoon, refresh, projectId, clampScrollSec, sources, centerOffsetSec, getAttributeScope, runEdit]);
  const gDissolve = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentGroupId) return;
    try { await runEdit(writeScope, writeEpoch, () => dissolveGroup(projectId, currentGroupId)); setLastAction("已解散分组"); setActiveGroupId(0); userClearedGroupRef.current = true; }
    catch (e) { setLastError(formatError("解散失败", "操作未能完成。建议：稍后重试。", e)); }
    clearLastActionSoon(); clearErrorSoon(); refresh();
  }, [online, currentGroupId, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);
  // 整组左/右移稳定引用，避免 inline 箭头破坏 GroupToolbar 的 React.memo(L-3)
  const handleGMoveLeft = useCallback(() => { gMove(-1); }, [gMove]);
  const handleGMoveRight = useCallback(() => { gMove(1); }, [gMove]);
  // 用户在 GroupToolbar 下拉框切换目标组（审核 P0 修复：多组场景可选目标组）
  const handleSelectGroup = useCallback((id: number) => {
    setActiveGroupId(id);
    userClearedGroupRef.current = false;
  }, []);
  const recoverHistory = useCallback(async (scope: AttributeScope, fresh?: HistoryIntent, deadline?: AbortSignal) => {
    if (scope.recovering || getAttributeScope() !== scope || !online) return;
    scope.recovering = true;
    setHistoryRefreshFailed(false);
    try {
      scope.intents = storedIntents(projectId);
      const intent = fresh ?? scope.intents[0];
      if (!intent) {
        scope.historyBusy = false;
        historySyncPendingRef.current = false;
        setHistoryBusy(false);
        void refresh();
        return;
      }
      if (!scope.intents.some((stored) => stored.operation_id === intent.operation_id &&
          stored.action === intent.action && stored.expected_version === intent.expected_version &&
          stored.expected_history_epoch === intent.expected_history_epoch)) {
        throw new Error("历史命令尚未安全保存");
      }
      const stop = deadline ?? requestDeadline(30000, scope.abort.signal);
      const submit = () => (intent.action === "undo" ? undo : redo)(projectId, intent, stop);
      let result: HistoryState | undefined;
      if (fresh) {
        try { result = await submit(); } catch { /* GET 仍可确认已提交的命令。 */ }
      }
      if (getAttributeScope() !== scope) return;
      if (stop.aborted) throw new Error("历史确认已超时");
      if (!result || !confirmedHistory(result, intent)) {
        result = await listClips(projectId, stop, intent.operation_id);
        if (historyMeta(result) && result.project_exists !== undefined && result.operation_status === "unknown" && !result.receipt &&
            !stop.aborted && getAttributeScope() === scope) {
          try { result = await submit(); } catch { /* 保留 intent，继续以原 ID 查询。 */ }
          if (getAttributeScope() !== scope) return;
          if (!confirmedHistory(result, intent)) result = await listClips(projectId, stop, intent.operation_id);
        }
      }
      if (getAttributeScope() !== scope) return;
      if (!confirmedHistory(result, intent)) throw new Error("服务端尚未确认历史操作");
      ++refreshReqId.current;
      ++kfReqId.current;
      if (scope.dirty.size) {
        scope.conflicted = true;
        setLastError("项目编辑历史已变化。已保留未保存的输入，请重新编辑或放弃。");
      } else {
        scope.transforms.clear();
        pendingVolumeRef.current = null;
      }
      scope.meta = historyMeta(result);
      scope.appliedIntent = intent;
      scope.confirmedKeyframes = result.keyframes ?? [];
      scope.syncing = true;
      if (!scope.dirty.size) setClips(result.clips ?? []);
      if (result.aspect_ratio) setAspectState(result.aspect_ratio);
      if (result.project_fps) setProjectFPS(result.project_fps);
      scope.markerMeta = scope.meta;
      scope.markerReadPublished = ++scope.markerReadSequence;
      setMarkers(result.markers ?? []);
      setCanUndo(result.can_undo ?? false);
      setCanRedo(result.can_redo ?? false);
      setTransformVersion((v) => v + 1);
      void listSources(projectId).then((updated) => {
        if (getAttributeScope() === scope) setSources(updated);
      }).catch(() => {});
      const outcome = result.receipt?.outcome;
      if (!result.project_exists) {
        scope.conflicted = true;
        setLastError("项目已删除，编辑已停止");
      } else {
        if (outcome === "conflict") setLastError("项目已被更新，请查看当前状态后再试");
        if (outcome === "nothing_to_undo") setLastAction("已无可撤销");
        if (outcome === "nothing_to_redo") setLastAction("已无重做");
        clearLastActionSoon();
      }
    } catch {
      if (getAttributeScope() !== scope) return;
      setHistoryRefreshFailed(true);
      setLastError("历史操作尚未确认，编辑已暂停。请继续确认。");
    } finally {
      scope.recovering = false;
    }
  }, [clearLastActionSoon, getAttributeScope, online, projectId, refresh]);

  const startHistory = useCallback(async (action: HistoryIntent["action"]) => {
    if (!online) { setLastError("离线模式：只读"); return; }
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || scope.conflicted) return;
    if (scope.dirty.size && !scope.writes.size) {
      setLastError("还有未保存的输入，请完成保存后再试");
      return;
    }
    scope.historyBusy = true;
    historySyncPendingRef.current = true;
    setHistoryBusy(true);
    try {
      scope.intents = storedIntents(projectId);
    } catch {
      setHistoryRefreshFailed(true);
      setLastError("无法读取历史命令，编辑已暂停。");
      return;
    }
    if (scope.intents.length > 0) {
      await recoverHistory(scope);
      return;
    }
    try {
      const stop = requestDeadline(30000, scope.abort.signal);
      if (scope.writes.size) {
        await Promise.race([
          Promise.allSettled(scope.writes),
          new Promise<void>((resolve) => stop.addEventListener("abort", () => resolve(), { once: true })),
        ]);
      }
      if (getAttributeScope() !== scope || stop.aborted) throw new Error("项目已切换");
      if (scope.dirty.size || scope.conflicted) throw new Error("还有未保存的输入，请完成保存后再试");
      const state = await listClips(projectId, stop);
      const meta = historyMeta(state);
      if (!meta || state.project_exists !== true) throw new Error("编辑历史协议不可用，请更新应用并重试");
      // 等权威读取时，另一标签页可能已经发布并处理共享命令。
      if (getAttributeScope() !== scope || scope.recovering || scope.syncing || !scope.historyBusy) return;
      try {
        scope.intents = storedIntents(projectId);
      } catch {
        setHistoryRefreshFailed(true);
        setLastError("无法读取历史命令，编辑已暂停。");
        return;
      }
      if (scope.intents.length > 0) {
        await recoverHistory(scope, undefined, stop);
        return;
      }
      const intent: HistoryIntent = {
        protocol: 1, operation_id: historyOperationId(), project_id: projectId, action,
        expected_version: meta.edit_version, expected_history_epoch: meta.history_epoch,
      };
      const key = intentPrefix(projectId) + intent.operation_id;
      const raw = JSON.stringify(intent);
      try {
        localStorage.setItem(key, raw);
        if (localStorage.getItem(key) !== raw) throw new Error("未读回已保存命令");
      } catch {
        setHistoryRefreshFailed(true);
        setLastError("无法保存历史命令，编辑已暂停。");
        return;
      }
      await recoverHistory(scope, intent, stop);
    } catch (error) {
      if (getAttributeScope() !== scope) return;
      scope.historyBusy = false;
      historySyncPendingRef.current = false;
      setHistoryBusy(false);
      setLastError(error instanceof Error ? error.message : "无法读取项目编辑历史");
    }
  }, [getAttributeScope, online, projectId, recoverHistory]);

  const handleUndo = useCallback(() => startHistory("undo"), [startHistory]);
  const handleRedo = useCallback(() => startHistory("redo"), [startHistory]);

  useEffect(() => {
    const scope = getAttributeScope();
    queueMicrotask(() => {
      if (getAttributeScope() === scope && scope?.historyBusy && scope.intents.length && !scope.syncing) void recoverHistory(scope);
    });
    function onStorage(event: StorageEvent) {
      if (!scope || (event.key !== null && !event.key.startsWith(intentPrefix(projectId)))) return;
      try {
        if (storedIntents(projectId).length === 0) return;
      } catch {
        // 存储错误也需要进入保护。
      }
      scope.historyBusy = true;
      historySyncPendingRef.current = true;
      setHistoryBusy(true);
      void recoverHistory(scope);
    }
    window.addEventListener("storage", onStorage);
    return () => window.removeEventListener("storage", onStorage);
  }, [getAttributeScope, projectId, recoverHistory]);

  // ---- 调速持久化 ----
  const handleSpeedChange = useCallback(async (newSpeed: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || !currentClip) return;
    const clipId = currentClip.id;
    const oldSpeed = currentClip.speed ?? 1; // 记录旧值用于失败回滚 (H2)
    setSpeedState(newSpeed);
    // 乐观更新本地 clips，让时间线宽度立即反映新速度
    setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, speed: newSpeed } : c));
    const previousEdit = scope.dirty.get(`${clipId}:speed`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:speed`, edit);
    scope.inFlight++;
    try {
      const res = await runEdit(writeScope, writeEpoch, () => apiSetSpeed(projectId, clipId, newSpeed));
      edit.saved = true;
      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:speed`) !== edit) return;
      scope.dirty.delete(`${clipId}:speed`);
      // 只合并本片段的响应字段，保留其他片段和属性的未保存输入。
      const updated = res?.clips?.find((c) => c.id === clipId);
      if (updated) setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, speed: updated.speed } : c));
      setCanUndo(true);
    } catch (e) {
      if (writeScope?.conflicted) return;      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:speed`) !== edit) return;
      if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:speed`, previousEdit); else scope.dirty.delete(`${clipId}:speed`);
      // 回滚 clips（用 clipId 过滤，安全）；仅当仍在原片段时回滚本地 state(P0-1)
      setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, speed: oldSpeed } : c));
      if (currentClipIdRef.current === clipId) setSpeedState(oldSpeed);
      setLastError(formatError("调速失败", "参数保存失败。建议：稍后重试。", e));
      clearErrorSoon();
    } finally { scope.inFlight--; }
  }, [online, currentClip, projectId, currentClipIdRef, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- 音量控制（防抖 500ms 持久化）----
  const handleVolumeChange = useCallback((newVolume: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || scope.conflicted || !currentClip) return;
    const clipId = currentClip.id;
    // 记录旧值用于失败回滚 (H3)
    const oldVolume = currentClip.volume ?? 1.0;
    const oldMuted = currentClip.muted ?? false;
    setVolumeState(newVolume);
    setMutedState(false); // 音量变化时自动取消静音
    setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, volume: newVolume, muted: false } : c));
    const previousEdit = scope.dirty.get(`${clipId}:volume`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:volume`, edit);
    if (volumeDebounceRef.current) clearTimeout(volumeDebounceRef.current);
    pendingVolumeRef.current = { clipId, volume: newVolume }; // 记录待保存，供 flushVolume 使用
    volumeDebounceRef.current = setTimeout(async () => {
      if (getAttributeScope() !== scope || scope.historyBusy) return;
      volumeDebounceRef.current = null;
      pendingVolumeRef.current = null; // 本次保存持有输入，较新的输入另记token
      scope.inFlight++;
      try {
        await runEdit(writeScope, writeEpoch, () => apiSetVolume(projectId, clipId, newVolume, false));
        edit.saved = true;
        if (getAttributeScope() !== scope) return;
        if (scope.dirty.get(`${clipId}:volume`) === edit) scope.dirty.delete(`${clipId}:volume`);
        setCanUndo(true);
        // 不调用 setClips(res.clips)，避免覆盖切换片段后其他片段的乐观更新
      } catch (e) {
      if (writeScope?.conflicted) return;        if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:volume`) !== edit) return;
        if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:volume`, previousEdit); else scope.dirty.delete(`${clipId}:volume`);
        // 回滚 clips（用 clipId 过滤，安全）；仅当仍在原片段时回滚本地 state(P0-1)
        setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, volume: oldVolume, muted: oldMuted } : c));
        if (currentClipIdRef.current === clipId) { setVolumeState(oldVolume); setMutedState(oldMuted); }
        setLastError(formatError("音量保存失败", "参数保存失败。建议：稍后重试。", e));
        clearErrorSoon();
      } finally { scope.inFlight--; }
    }, DEBOUNCE_VOLUME_MS);
  }, [online, currentClip, projectId, currentClipIdRef, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- 静音切换（立即持久化，清除待处理音量防抖）----
  const handleMuteToggle = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || !currentClip) return;
    const clipId = currentClip.id;
    const newMuted = !muted;
    // 清除待处理的音量防抖，防止其回调覆盖静音状态
    if (volumeDebounceRef.current) {
      clearTimeout(volumeDebounceRef.current);
      volumeDebounceRef.current = null;
    }
    pendingVolumeRef.current = null;
    setMutedState(newMuted);
    setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, muted: newMuted } : c));
    const previousEdit = scope.dirty.get(`${clipId}:volume`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:volume`, edit);
    scope.inFlight++;
    try {
      const res = await runEdit(writeScope, writeEpoch, () => apiSetVolume(projectId, clipId, volume, newMuted));
      edit.saved = true;
      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:volume`) !== edit) return;
      scope.dirty.delete(`${clipId}:volume`);
      // 只合并本片段的响应字段，保留其他片段和属性的未保存输入。
      const updated = res?.clips?.find((c) => c.id === clipId);
      if (updated) setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, volume: updated.volume, muted: updated.muted } : c));
      setCanUndo(true);
    } catch (e) {
      if (writeScope?.conflicted) return;      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:volume`) !== edit) return;
      if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:volume`, previousEdit); else scope.dirty.delete(`${clipId}:volume`);
      setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, muted: !newMuted } : c)); // 回滚 clips
      if (currentClipIdRef.current === clipId) setMutedState(!newMuted); // 仅当仍在原片段时回滚(P0-1)
      setLastError(formatError("静音切换失败", "参数保存失败。建议：稍后重试。", e));
      clearErrorSoon();
    } finally { scope.inFlight--; }
  }, [online, currentClip, muted, projectId, volume, currentClipIdRef, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- 调色控制（防抖 500ms 持久化）(L-02) ----
  const handleColorChange = useCallback((field: string, value: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || scope.conflicted || !currentClip) return;
    const clipId = currentClip.id;
    // 记录旧值用于失败回滚 (H3)
    const oldColor = { ...colorRef.current };
    const oldVal = (colorRef.current as Record<string, unknown>)[field] as number;
    setColorState((prev) => ({ ...prev, [field]: value }));
    // 乐观更新本地 clips，避免切走再切回时从陈旧 clips 读回原始值
    setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, [field]: value } : c));
    const previousEdit = scope.dirty.get(`${clipId}:color`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:color`, edit);
    if (colorDebounceRef.current) clearTimeout(colorDebounceRef.current);
    colorDebounceRef.current = setTimeout(async () => {
      if (getAttributeScope() !== scope || scope.historyBusy) return;
      colorDebounceRef.current = null;
      scope.inFlight++;
      try {
        await runEdit(writeScope, writeEpoch, () => apiSetTransform(projectId, clipId, {
          brightness: colorRef.current.brightness,
          contrast: colorRef.current.contrast,
          saturation: colorRef.current.saturation,
          temperature: colorRef.current.temperature,
          tint: colorRef.current.tint,
          fade_in_sec: fadeInRef.current,
          fade_out_sec: fadeOutRef.current,
        }));
        edit.saved = true;
        if (getAttributeScope() !== scope) return;
        if (scope.dirty.get(`${clipId}:color`) === edit) scope.dirty.delete(`${clipId}:color`);
        setCanUndo(true);
      } catch (e) {
      if (writeScope?.conflicted) return;        if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:color`) !== edit) return;
        if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:color`, previousEdit); else scope.dirty.delete(`${clipId}:color`);
        // 回滚 clips（用 clipId 过滤，安全）；仅当仍在原片段时回滚本地 state(P0-1)
        setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, [field]: oldVal } : c));
        if (currentClipIdRef.current === clipId) setColorState(oldColor);
        setLastError(formatError("调色保存失败", "参数保存失败。建议：稍后重试。", e));
        clearErrorSoon();
      } finally { scope.inFlight--; }
    }, DEBOUNCE_VOLUME_MS);
  }, [online, currentClip, colorRef, projectId, fadeInRef, fadeOutRef, currentClipIdRef, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- 淡入淡出控制（防抖 500ms 持久化）(L-10) ----
  const handleFadeChange = useCallback((field: "fade_in_sec" | "fade_out_sec", value: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || scope.conflicted || !currentClip) return;
    const clipId = currentClip.id;
    // 记录旧值用于失败回滚 (H3)
    const oldVal = field === "fade_in_sec" ? fadeInRef.current : fadeOutRef.current;
    if (field === "fade_in_sec") setFadeInSec(value);
    else setFadeOutSec(value);
    // 乐观更新本地 clips
    setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, [field]: value } : c));
    const previousEdit = scope.dirty.get(`${clipId}:fade`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:fade`, edit);
    if (fadeDebounceRef.current) clearTimeout(fadeDebounceRef.current);
    fadeDebounceRef.current = setTimeout(async () => {
      if (getAttributeScope() !== scope || scope.historyBusy) return;
      fadeDebounceRef.current = null;
      scope.inFlight++;
      try {
        await runEdit(writeScope, writeEpoch, () => apiSetTransform(projectId, clipId, {
          brightness: colorRef.current.brightness,
          contrast: colorRef.current.contrast,
          saturation: colorRef.current.saturation,
          temperature: colorRef.current.temperature,
          tint: colorRef.current.tint,
          fade_in_sec: fadeInRef.current,
          fade_out_sec: fadeOutRef.current,
        }));
        edit.saved = true;
        if (getAttributeScope() !== scope) return;
        if (scope.dirty.get(`${clipId}:fade`) === edit) scope.dirty.delete(`${clipId}:fade`);
        setCanUndo(true);
      } catch (e) {
      if (writeScope?.conflicted) return;        if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:fade`) !== edit) return;
        if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:fade`, previousEdit); else scope.dirty.delete(`${clipId}:fade`);
        // 回滚 clips（用 clipId 过滤，安全）；仅当仍在原片段时回滚本地 state(P0-1)
        setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, [field]: oldVal } : c));
        if (currentClipIdRef.current === clipId) {
          if (field === "fade_in_sec") setFadeInSec(oldVal);
          else setFadeOutSec(oldVal);
        }
        setLastError(formatError("淡入淡出保存失败", "参数保存失败。建议：稍后重试。", e));
        clearErrorSoon();
      } finally { scope.inFlight--; }
    }, DEBOUNCE_VOLUME_MS);
  }, [online, currentClip, fadeInRef, fadeOutRef, projectId, colorRef, currentClipIdRef, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- 冻结帧：在当前帧处插入冻结帧片段(P1 第三批) ----
  const handleFreeze = useCallback(async (durationSec: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const clipId = currentClip.id;
    await flushTransform(); // 先保存未提交的变换，避免被结构编辑覆盖
    try {
      const res = await runEdit(writeScope, writeEpoch, () => freezeClip(projectId, clipId, currentSrcFrame, durationSec));
      setCanUndo(true); setCanRedo(false);
      setLastAction(res?.warning ? `已冻结帧（${res.warning}）` : "已冻结帧");
    } catch (e) {
      setLastError(formatError("冻结帧失败", "操作未能完成。建议：稍后重试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, flushTransform, clearLastActionSoon, clearErrorSoon, refresh, projectId, currentSrcFrame, getAttributeScope, runEdit]);

  // ---- 反向播放切换(P1 第三批) ----
  const handleReverseToggle = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || !currentClip) return;
    const clipId = currentClip.id;
    const newReverse = !reverse;
    const previousEdit = scope.dirty.get(`${clipId}:reverse`);
    const edit = { saved: false }; scope.dirty.set(`${clipId}:reverse`, edit);
    scope.inFlight++;
    try {
      await flushTransform(); // 先保存未提交的变换，避免被结构编辑覆盖
      if (getAttributeScope() !== scope) return;
      setReverseState(newReverse);
      // 乐观更新本地 clips
      setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, reverse: newReverse } : c));
      const res = await runEdit(writeScope, writeEpoch, () => apiSetReverse(projectId, clipId, newReverse));
      edit.saved = true;
      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:reverse`) !== edit) return;
      scope.dirty.delete(`${clipId}:reverse`);
      // 只合并本片段的响应字段，保留其他片段和属性的未保存输入。
      const updated = res?.clips?.find((c) => c.id === clipId);
      if (updated) setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, reverse: updated.reverse } : c));
      setCanUndo(true); setCanRedo(false);
      setLastAction(newReverse ? "已开启反向" : "已关闭反向");
    } catch (e) {
      if (writeScope?.conflicted) return;      if (getAttributeScope() !== scope || scope.dirty.get(`${clipId}:reverse`) !== edit) return;
      if (previousEdit && !previousEdit.saved) scope.dirty.set(`${clipId}:reverse`, previousEdit); else scope.dirty.delete(`${clipId}:reverse`);
      setClips((prev) => prev.map((c) => c.id === clipId ? { ...c, reverse: !newReverse } : c)); // 回滚 clips
      if (currentClipIdRef.current === clipId) setReverseState(!newReverse); // 仅当仍在原片段时回滚(P0-1)
      setLastError(formatError("反向切换失败", "参数保存失败。建议：稍后重试。", e));
    } finally { scope.inFlight--; }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, currentClip, reverse, flushTransform, clearLastActionSoon, clearErrorSoon, projectId, currentClipIdRef, getAttributeScope, runEdit]);

  // ---- 替换素材(O-23 上下文工具条复用) ----
  const handleReplace = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || !currentClip) return;
    const readySources = sources.filter((s) => s.status === "ready" && s.id !== currentClip.source_id);
    if (readySources.length === 0) {
      setLastError("没有可替换的素材");
      clearErrorSoon();
      return;
    }
    scope.inFlight++;
    try {
      await runEdit(writeScope, writeEpoch, () => replaceSource(projectId, currentClip.id, readySources[0].id));
      if (getAttributeScope() !== scope) return;
      setLastAction("素材已替换");
      refresh();
    } catch (e) {
      if (getAttributeScope() !== scope) return;
      setLastError(formatError("替换素材失败", "操作未能完成。建议：稍后重试，或检查素材状态。", e));
    } finally { scope.inFlight--; }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, currentClip, sources, clearLastActionSoon, clearErrorSoon, projectId, refresh, getAttributeScope, runEdit]);

  // ---- 添加关键帧：在当前播放时间(片段内)为指定属性添加关键帧 ----
  // transform/color 通过 ref 读取最新值，避免高频变化导致 useCallback 重建(L-3)
  const handleAddKeyframe = useCallback(async (property: string) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const clipId = currentClip.id; // 捕获开始时的 clipId，防止 await 期间切换片段
    const reqId = ++kfReqId.current; // 复用加载 effect 的 kfReqId 序号防竞态(H5)
    // D4 v3.4: 钳制 timeInClip 到 [0, clipDurSec]，防止滚动到末尾后 centerSec 超出片段时长
    // 导致无效关键帧（即使 clampScrollSec 上限已加，仍保留兜底防御）
    const clipDur = clipDurSec(currentClip, sources);
    // v4.0 P2-KF-1: 防NaN——若clipDur无效（source未加载），丢弃本次关键帧添加
    if (!isFinite(clipDur) || clipDur <= 0) return;
    const timeInClip = Math.min(clipDur, Math.max(0, centerSec - currentClipStartSec));
    // 获取当前属性值（通过 ref 读取，避免 transform/color 进入依赖列表）
    let value = 0;
    if (property === "scale") value = transformRef.current.scale;
    else if (property === "rotation") value = transformRef.current.rotation;
    else if (property === "tx") value = transformRef.current.tx;
    else if (property === "ty") value = transformRef.current.ty;
    else if (property === "brightness") value = colorRef.current.brightness;
    else if (property === "contrast") value = colorRef.current.contrast;
    else if (property === "saturation") value = colorRef.current.saturation;
    try {
      await runEdit(writeScope, writeEpoch, () => addKeyframe(projectId, clipId, property, timeInClip, value));
      const kfs = await listKeyframes(projectId, clipId);
      // 防竞态：await 期间若已切换到其他片段(reqId 不匹配)，丢弃旧片段的关键帧结果(H5)
      if (reqId === kfReqId.current && writeScope && getAttributeScope() === writeScope &&
          !writeScope.historyBusy && writeScope.meta?.history_epoch === writeEpoch &&
          readMatchesEpoch(kfs.historyMeta, writeScope.meta)) setKeyframes(kfs);
    } catch (e) {
      setLastError(formatError("添加关键帧失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    }
  }, [online, currentClip, sources, centerSec, currentClipStartSec, transformRef, colorRef, projectId, clearErrorSoon, getAttributeScope, runEdit]);

  const handleUpdateKeyframe = useCallback(async (kid: number, timeSec?: number, easing?: string) => {
    const scope = getAttributeScope();
    const clipId = currentClip?.id;
    if (!online || !scope || !clipId || !keyframes.some((key) => key.id === kid && key.clip_id === clipId)) return;
    const requestId = ++kfReqId.current;
    const epoch = scope.meta?.history_epoch;
    try {
      await runEdit(scope, epoch, () => updateKeyframe(projectId, kid, undefined, easing, timeSec));
      const latest = await listKeyframes(projectId, clipId);
      if (requestId === kfReqId.current && getAttributeScope() === scope && !scope.historyBusy &&
          readMatchesEpoch(latest.historyMeta, scope.meta)) setKeyframes(latest);
    } catch (error) {
      if (getAttributeScope() === scope && !scope.conflicted) {
        setLastError(formatError("关键帧保存失败", "请重试。", error));
        clearErrorSoon();
      }
    }
  }, [currentClip, clearErrorSoon, getAttributeScope, keyframes, online, projectId, runEdit]);
  const handleMoveKeyframe = useCallback((kid: number, timeSec: number) => {
    void handleUpdateKeyframe(kid, timeSec);
  }, [handleUpdateKeyframe]);
  const handleKeyframeEasing = useCallback((kid: number, easing: string) => {
    void handleUpdateKeyframe(kid, undefined, easing);
  }, [handleUpdateKeyframe]);

  // ---- 删除关键帧 ----
  const handleDeleteKeyframe = useCallback(async (kid: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const clipId = currentClip.id; // 捕获开始时的 clipId，防止 await 期间切换片段
    const reqId = ++kfReqId.current; // 复用加载 effect 的 kfReqId 序号防竞态(H5)
    try {
      await runEdit(writeScope, writeEpoch, () => deleteKeyframe(projectId, kid));
      const kfs = await listKeyframes(projectId, clipId);
      // 防竞态：await 期间若已切换到其他片段(reqId 不匹配)，丢弃旧片段的关键帧结果(H5)
      if (reqId === kfReqId.current && writeScope && getAttributeScope() === writeScope &&
          !writeScope.historyBusy && writeScope.meta?.history_epoch === writeEpoch &&
          readMatchesEpoch(kfs.historyMeta, writeScope.meta)) setKeyframes(kfs);
    } catch (e) {
      setLastError(formatError("删除关键帧失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    }
  }, [online, currentClip, projectId, clearErrorSoon, getAttributeScope, runEdit]);

  // ---- L-16 标记点：添加 / 删除（切片40 重新启用，含 undo 支持） ----
  const handleAddMarker = useCallback(async (sec: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    try {
      await runEdit(writeScope, writeEpoch, () => apiAddMarker(projectId, sec, "", "#ff9500"));
      if (!writeScope || getAttributeScope() !== writeScope || writeScope.historyBusy) return;
      const markerSequence = ++writeScope.markerReadSequence;
      const updated = await listMarkers(projectId);
      if (getAttributeScope() !== writeScope || writeScope.historyBusy || writeScope.meta?.history_epoch !== writeEpoch ||
          !publishMarkers(writeScope, markerSequence, updated)) return;
      setCanUndo(true);
      setCanRedo(false);
      setLastAction("已添加标记");
    } catch (e) {
      setLastError(formatError("添加标记失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    }
    clearLastActionSoon();
  }, [clearErrorSoon, clearLastActionSoon, online, projectId, getAttributeScope, runEdit, publishMarkers]);

  const handleDeleteMarker = useCallback(async (mid: number) => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    try {
      await runEdit(writeScope, writeEpoch, () => apiDeleteMarker(projectId, mid));
      if (!writeScope || getAttributeScope() !== writeScope || writeScope.historyBusy) return;
      const markerSequence = ++writeScope.markerReadSequence;
      const updated = await listMarkers(projectId);
      if (getAttributeScope() !== writeScope || writeScope.historyBusy || writeScope.meta?.history_epoch !== writeEpoch ||
          !publishMarkers(writeScope, markerSequence, updated)) return;
      setCanUndo(true);
      setCanRedo(false);
      setLastAction("已删除标记");
    } catch (e) {
      setLastError(formatError("删除标记失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    }
    clearLastActionSoon();
  }, [clearErrorSoon, clearLastActionSoon, online, projectId, getAttributeScope, runEdit, publishMarkers]);

  // ---- AI 计划：生成 / 应用 / 拒绝 (L-06) ----
  // v5.20 P2-Perf-1: 生成改为异步任务化——POST 立即返回 {id, status:'generating'}，
  // 前端每 2s 轮询轻量 status 端点直到 status != 'generating'（最多 2min）。
  // v5.21 PERF-4: 改用轻量 /status 端点（仅 status + last_error，< 100 字节），完成时再调原端点获取 plan_json 一次。
  // v5.21 PERF-7: setTimeout 改用 AbortController + signal.aborted 检查，unmount 立即 abort 而非等 2s sleep 完成。
  // 使用 aiMountedRef 防止 unmount 后 setState；aiPlanPollId 防止多次点击时旧 poll 覆盖新结果。
  const handleGenerateAIPlan = useCallback(async () => {
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    setGeneratingPlan(true);
    // 取消任何正在进行的轮询（用户重新点击「生成」时旧轮询失效）
    aiPlanPollId.current += 1;
    const pollId = aiPlanPollId.current;
    // v5.21 PERF-7: 先 abort 旧轮询（若有），再创建新 AbortController
    if (aiPlanAbortRef.current) {
      aiPlanAbortRef.current.abort();
    }
    const abortCtrl = new AbortController();
    aiPlanAbortRef.current = abortCtrl;
    try {
      const handle = await generateAIPlan(projectId);
      if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
      // 启动轮询循环（不 await，让 UI 立即响应）
      const deadline = Date.now() + 120000; // 2min 整体超时
      const poll = async () => {
        while (Date.now() < deadline) {
          if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
          // v5.21 PERF-7: 用 AbortController 包装 setTimeout，unmount 立即 abort 而非等 2s 完成
          await new Promise<void>((r) => {
            const t = setTimeout(r, 2000);
            abortCtrl.signal.addEventListener("abort", () => { clearTimeout(t); r(); }, { once: true });
          });
          if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
          if (abortCtrl.signal.aborted) return; // unmount 或重新点击后立即退出
          try {
            // v5.21 PERF-4: 轻量端点仅返回 {status, last_error?}，不含 plan_json
            const status = await getAIPlanLightweightStatus(projectId, handle.id, abortCtrl.signal);
            if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
            if (status.status === "generating") continue; // 继续轮询
            if (status.status === "pending") {
              // v5.21 PERF-4: 完成时调原端点获取完整 plan_json 一次
              const plan = await getAIPlanStatus(projectId, handle.id);
              if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
              setAIPlans((prev) => [plan, ...prev]);
              setPlanItems(parsePlanItems(plan.plan_json));
              setLastAction("AI 计划已生成");
            } else if (status.status === "failed") {
              setLastError(formatError("AI 计划生成失败", "服务暂时不可用。建议：稍后重试，或手动创建编辑计划。", status.last_error));
            } else {
              // applied / rejected 等终态（理论上轮询期不应出现，做幂等处理）
              const plan = await getAIPlanStatus(projectId, handle.id);
              if (!aiMountedRef.current || pollId !== aiPlanPollId.current) return;
              setAIPlans((prev) => [plan, ...prev]);
              setPlanItems(parsePlanItems(plan.plan_json));
              setLastAction("AI 计划已就绪");
            }
            if (aiMountedRef.current && pollId === aiPlanPollId.current) {
              setGeneratingPlan(false);
            }
            clearLastActionSoon(); clearErrorSoon();
            return;
          } catch {
            // 单次轮询失败不致命（网络抖动），继续重试直到超时；
            // 若是 abort 引发的 AbortError，signal.aborted 会 true，下一轮 while 检查会退出
            if (abortCtrl.signal.aborted) return;
            continue;
          }
        }
        // 超时
        if (aiMountedRef.current && pollId === aiPlanPollId.current) {
          setLastError(formatError("AI 计划生成超时", "服务暂时不可用。建议：稍后重试，或手动创建编辑计划。"));
          setGeneratingPlan(false);
          clearErrorSoon();
        }
      };
      void poll();
    } catch (e) {
      if (aiMountedRef.current && pollId === aiPlanPollId.current) {
        setLastError(formatError("AI 计划生成失败", "服务暂时不可用。建议：稍后重试，或手动创建编辑计划。", e));
        setGeneratingPlan(false);
        clearErrorSoon();
      }
    }
    // 注意：不在此处 setGeneratingPlan(false)，因为轮询异步进行；统一在 poll 完成或超时时重置
  }, [online, currentClip, projectId, clearLastActionSoon, clearErrorSoon]);

  // 应用：把最新计划提交给后端执行(实际编辑动作)，后端可能因冲突跳过部分条目
  const handleApplyAIPlanItem = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const latestPlan = aiPlans[0];
    if (!latestPlan) return;
    setApplyingPlan(true);
    try {
      const result = await runEdit(writeScope, writeEpoch, () => applyAIPlan(projectId, latestPlan.id));
      if (result?.skipped && result.skipped.length > 0) {
        setLastAction(`应用完成，${result.skipped.length} 项因冲突跳过`);
      } else {
        setLastAction("AI 计划已应用");
      }
      setAIPlans(prev => prev.map(p => p.id === latestPlan.id ? { ...p, status: 'applied' } : p));
      setPlanItems([]);
      setCanUndo(true); setCanRedo(false);
      await refresh();
    } catch (e) {
      setLastError(formatError("应用失败", "AI 计划应用失败。建议：稍后重试，或手动应用条目。", e));
    } finally {
      setApplyingPlan(false);
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, aiPlans, clearLastActionSoon, clearErrorSoon, projectId, refresh, getAttributeScope, runEdit]);

  // 拒绝：丢弃当前计划，通知后端标记为 rejected
  const handleRejectAIPlanItem = useCallback(async () => {
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const latestPlan = aiPlans[0];
    if (!latestPlan) return;
    setApplyingPlan(true);
    try {
      await rejectAIPlan(projectId, latestPlan.id);
      setAIPlans(prev => prev.map(p => p.id === latestPlan.id ? { ...p, status: 'rejected' } : p));
      setPlanItems([]);
      setLastAction("AI 计划已拒绝");
    } catch (e) {
      setLastError(formatError("操作失败", "AI 计划拒绝失败。建议：稍后重试。", e));
    } finally {
      setApplyingPlan(false);
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, aiPlans, clearLastActionSoon, clearErrorSoon, projectId]);

  // ---- AI 学习剪辑策略建议 (L-05) ----
  // 卸载保护：mountedRef 防止异步回调在卸载后 setState
  // v5.21 PERF-7: unmount 时 abort 当前 AI 计划轮询的 sleep + fetch，立即释放资源
  useEffect(() => {
    aiMountedRef.current = true;
    return () => {
      aiMountedRef.current = false;
      if (aiPlanAbortRef.current) {
        aiPlanAbortRef.current.abort();
        aiPlanAbortRef.current = null;
      }
    };
  }, []);

  // AI 建议改为手动触发（用户反馈"太烦了，不要主动出来"）：切换片段时不再自动加载建议。
  // 用户点击"获取AI建议"按钮时手动触发查询。切换片段时仅清空旧建议。
  const handleFetchAISuggestion = useCallback(async () => {
    if (!online || !currentClip) return;
    const clipId = currentClip.id;
    const reqId = ++aiReqId.current;
    setSuggestionLoading(true);
    try {
      const r = await getAISuggestion(projectId, clipId);
      if (aiMountedRef.current && reqId === aiReqId.current) setAISuggestion(r);
    } catch (e) {
      if (aiMountedRef.current && reqId === aiReqId.current) {
        setLastError(formatError("AI 建议暂不可用", "服务暂时不可用。建议：稍后重试，或手动操作。", e));
        clearErrorSoon();
      }
    } finally {
      if (aiMountedRef.current && reqId === aiReqId.current) setSuggestionLoading(false);
    }
  }, [online, currentClip, projectId, clearErrorSoon]);

  useEffect(() => {
    // 切换片段时作废未完成的手动 AI 请求，避免旧片段响应污染当前片段。
    aiReqId.current += 1;
    /* eslint-disable react-hooks/set-state-in-effect -- 切换片段必须清理旧请求的加载态和建议内容。 */
    setSuggestionLoading(false);
    if (!currentClip) { setAISuggestion(null); return; }
    // 不再自动查询，仅清空旧建议（用户反馈自动弹出太烦）。
    setAISuggestion(null);
    /* eslint-enable react-hooks/set-state-in-effect */
  }, [currentClip?.id]); // eslint-disable-line react-hooks/exhaustive-deps

  // 应用建议：根据类型执行实际编辑动作 (split/delete/rotate/zoom)
  // 顺序调换：先执行编辑操作，成功后才标记 accepted；失败则不标记，避免采纳率虚高（M-3）
  // transform/fitMode 通过 ref 读取最新值，避免高频变化导致 useCallback 重建(L-3)
  const handleAcceptSuggestion = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online || !aiSuggestion || !currentClip) return; // 离线守卫
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy) return;
    setSuggestionLoading(true);
    const sid = aiSuggestion.suggestion_id;
    const type = aiSuggestion.type;
    const atSec = aiSuggestion.at_sec;
    const clipId = currentClip.id;
    scope.inFlight++;
    try {
      // 1. 先执行编辑操作
      // v3.8 R2: 消费 splitClip 返回的 warning 字段，与 handleSplit 路径一致
      let editWarning: string | undefined;
      if (type === "suggest_split" && atSec != null) {
        const offsetFrame = splitFrameOffset(currentClip, currentFps, atSec);
        if (offsetFrame === null) {
          setLastError("分割位置无效");
          clearErrorSoon();
          return;
        }
        const res = await runEdit(writeScope, writeEpoch, () => splitClip(projectId, clipId, offsetFrame));
        editWarning = res?.warning;
      } else if (type === "suggest_delete") {
        await runEdit(writeScope, writeEpoch, () => deleteClip(projectId, clipId));
      } else if (type === "suggest_rotate") {
        // 应用 90° 旋转并对 360 取模，避免多次应用后 rotation 持续增长超过 360（P2-F1）
        const newRotation = (((transformRef.current.rotation ?? 0) + 90) % 360 + 360) % 360;
        await runEdit(writeScope, writeEpoch, () => apiSetTransform(projectId, clipId, { ...transformRef.current, fit_mode: fitModeRef.current, rotation: newRotation }));
      } else if (type === "suggest_zoom") {
        // v3.8 FE-V38-011: 钳制 scale 上限到 10，与手势路径 applyScale 一致，防多次采纳后过度放大
        await runEdit(writeScope, writeEpoch, () => apiSetTransform(projectId, clipId, { ...transformRef.current, fit_mode: fitModeRef.current, scale: Math.min(10, (transformRef.current.scale ?? 1) * 1.2) }));
      }
      if (getAttributeScope() !== scope) return;
      // 2. 编辑已成功，标记 accepted（失败仅记录日志，不影响 UI）
      // v3.8 FE-V38-006: suggestion_id 可选（suggest_keep 类型无 DB 记录），仅当有 id 时调用 accept
      if (sid !== undefined) {
        try {
          await acceptAISuggestion(projectId, sid);
        } catch (acceptErr) {
          // 编辑已生效但 accept 失败（如网络中断），清空 suggestion 避免用户重复点击导致编辑叠加 (低危 N2)
          console.warn("acceptAISuggestion failed:", acceptErr);
        }
      }
      // 无论 accept 是否成功，编辑已生效，清空 suggestion 防止重复触发
      if (aiMountedRef.current && getAttributeScope() === scope) {
        setAISuggestion(null);
        setCanUndo(true); setCanRedo(false);
        await refresh();
        if (getAttributeScope() !== scope) return;
        setLastAction(editWarning ? `已应用 AI 建议：${suggestionActionLabel(type)}（${editWarning}）` : `已应用 AI 建议：${suggestionActionLabel(type)}`); // 成功 toast，M2
        clearLastActionSoon();
      }
    } catch (e) {
      if (getAttributeScope() !== scope) return;
      setLastError(formatError("应用建议失败", "AI 建议应用失败。建议：稍后重试，或手动操作。", e));
      clearErrorSoon();
      // 编辑失败，suggestion 保持 pending 供重试
    } finally {
      scope.inFlight--;
      if (aiMountedRef.current && getAttributeScope() === scope) setSuggestionLoading(false);
    }
  }, [online, aiSuggestion, currentClip, projectId, currentFps, getAttributeScope, refresh, runEdit]); // eslint-disable-line react-hooks/exhaustive-deps

  // 拒绝建议：仅记录到后端，不执行编辑动作（静默失败）
  const handleRejectSuggestion = useCallback(async () => {
    if (!online || !aiSuggestion) return; // 离线守卫
    const sid = aiSuggestion.suggestion_id;
    // v3.8 FE-V38-006: suggestion_id 可选（suggest_keep 无 DB 记录），直接关闭气泡
    if (sid === undefined) {
      setAISuggestion(null);
      return;
    }
    try {
      await rejectAISuggestion(projectId, sid);
      setAISuggestion(null);
    } catch (e) {
      // 失败提示，避免静默(P1-10)
      setLastError(formatError("拒绝失败", "AI 建议拒绝失败。建议：稍后重试。", e));
      clearErrorSoon();
    }
  }, [online, aiSuggestion, projectId, clearErrorSoon]);

  // 关闭气泡：仅隐藏当前建议，不改变后端 status（M4，useCallback 保证 memo 有效）
  const handleCloseSuggestion = useCallback(() => { setAISuggestion(null); }, []);

  // ---- 多选模式 + 批量删除 ----
  const toggleMultiSelect = useCallback(() => {
    setMultiSelectMode((prev) => {
      if (prev) setSelectedClipIds(new Set()); // 退出多选时清空选择
      return !prev;
    });
  }, []);

  const handleClipClick = useCallback((clipId: number) => {
    if (!multiSelectMode) return;
    setSelectedClipIds((prev) => {
      const next = new Set(prev);
      if (next.has(clipId)) next.delete(clipId);
      else next.add(clipId);
      return next;
    });
  }, [multiSelectMode]);

  // ---- inline 回调 useCallback 化，避免破坏子组件 React.memo 浅比较(L-3) ----
  // 高频组件(Timeline onScroll/onZoom、PreviewPlayer onSeekSec)优先；
  // gMove/handleMove 依赖过多变量，保留 inline（不影响性能关键路径）
  const handleStatusRetry = useCallback(() => {
    const scope = getAttributeScope();
    if (scope?.historyBusy) { void recoverHistory(scope); return; }
    void refresh();
  }, [getAttributeScope, recoverHistory, refresh]);

  const discardConflictedEdits = useCallback(() => {
    const scope = getAttributeScope();
    if (!scope?.conflicted || scope.historyBusy) return;
    scope.conflicted = false;
    scope.dirty.clear();
    historySyncPendingRef.current = false;
    scope.transforms.clear();
    pendingVolumeRef.current = null;
    for (const ref of [colorDebounceRef, fadeDebounceRef, volumeDebounceRef]) {
      if (ref.current) clearTimeout(ref.current);
      ref.current = null;
    }
    setHistoryRefreshFailed(false);
    setLastError("");
    void refresh();
  }, [getAttributeScope, refresh]);
  const handlePreviewSeekSec = useCallback((sec: number) => {
    setScrollSec(clampScrollSec(sec - centerOffsetSec));
  }, [clampScrollSec, centerOffsetSec]);
  const handlePreviewTransformChange = useCallback((t: Transform) => {
    if (currentClip) stageTransform(currentClip, t);
  }, [currentClip, stageTransform]);
  // v2.8 切片95 O-11: 切换变换模式（ClipToolbar ✋ 按钮 / PreviewPlayer 30s 自动退出）
  const handleSetTransformMode = useCallback((mode: 'off'|'scale'|'rotate') => {
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || (!online && mode !== 'off')) return;
    setTransformMode(mode);
  }, [getAttributeScope, online]);
  const handleTimelineScroll = useCallback((sec: number) => {
    setScrollSec(clampScrollSec(sec));
  }, [clampScrollSec]);
  const handleTimelineZoom = useCallback((px: number, anchoredScroll: number) => {
    setPxPerSecond(px);
    setScrollSec(clampScrollSec(anchoredScroll, timelineW / 2 / px));
  }, [clampScrollSec, timelineW]);
  const handleSourceBrowserImport = useCallback(async (paths: string[]) => {
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    let lastErr: string | null = null;
    for (const p of paths) {
      try {
        await importSource(projectId, p);
      } catch (e) {
        lastErr = e instanceof Error ? e.message : String(e);
      }
    }
    if (lastErr) setLastError(formatError("部分导入失败", `部分素材导入失败（${lastErr}）。建议：检查文件路径后重试。`));
    refresh();
  }, [online, projectId, refresh]);
  const handleSourceLibraryAdd = useCallback(async (sourceId: number, mode: "insert" | "append") => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    try {
      if (mode === "insert" && currentClip) {
        // 插入到当前选中片段后面；out_frame=0 让后端按源全时长统一计算，避免前端硬编码 fps 偏差(bug5)
        await runEdit(writeScope, writeEpoch, () => pasteClip(projectId, { source_id: sourceId, in_frame: 0, out_frame: 0, after_clip_id: currentClip.id }));
      } else {
        // 追加到末尾
        await runEdit(writeScope, writeEpoch, () => appendClip(projectId, sourceId));
      }
    } catch (e) {
      setLastError(formatError("添加片段失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    }
    refresh();
  }, [online, refresh, currentClip, projectId, clearErrorSoon, getAttributeScope, runEdit]);

  const handleBatchDelete = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (selectedClipIds.size === 0) return;
    // D5 v3.4: 防双击。第一次 await 期间 selectedClipIds 未清空，第二次点击会复用闭包内
    // 相同 selectedClipIds 发起第二次 API → setClips 覆盖第一次 → 片段状态不一致。
    if (deletingRef.current) return;
    deletingRef.current = true;
    try {
      const res = await runEdit(writeScope, writeEpoch, () => batchDeleteClips(projectId, [...selectedClipIds]));
      setCanUndo(true); setCanRedo(false);
      setLastAction(`已删除 ${res?.deleted ?? selectedClipIds.size} 个片段`);
    } catch (e) {
      setLastError(formatError("批量删除失败", "操作未能完成。建议：稍后重试。", e));
    } finally {
      setSelectedClipIds(new Set());
      setMultiSelectMode(false);
      clearLastActionSoon(); clearErrorSoon();
      deletingRef.current = false;
      refresh();
    }
  }, [online, selectedClipIds, projectId, clearLastActionSoon, clearErrorSoon, refresh, getAttributeScope, runEdit]);

  // ---- O-08 剪切：成功后写入剪贴板，失败时清空避免污染(issue9) ----
  const handleCut = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    const src = sources.find((s) => s.id === currentClip.source_id);
    try {
      await runEdit(writeScope, writeEpoch, () => cutClip(projectId, currentClip.id));
      // API 成功后才写入剪贴板，避免失败时污染(issue9)
      setCutClipboard({
        sourceId: currentClip.source_id,
        inFrame: currentClip.in_frame,
        outFrame: currentClip.out_frame,
        freezeDuration: currentClip.freeze_duration_sec,
        reverse: currentClip.reverse,
        quickHash: src?.quick_hash ?? "",
      });
      setCanUndo(true); setCanRedo(false); setLastAction("已剪切");
    } catch (e) {
      // 失败时清空剪贴板，避免跨项目粘贴使用过期数据(issue9)
      setCutClipboard(null);
      setLastError(formatError("剪切失败", "操作未能完成。建议：稍后重试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, sources, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);

  // ---- O-08 跨项目粘贴：从其他项目通过 quick_hash 匹配源后插入到当前项目 ----
  const handlePasteCrossProject = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    if (!currentClip) return;
    // 剪贴板数据优先，否则用当前片段作为复制源
    const cb = cutClipboard ?? {
      sourceId: currentClip.source_id,
      inFrame: currentClip.in_frame,
      outFrame: currentClip.out_frame,
        freezeDuration: currentClip.freeze_duration_sec,
        reverse: currentClip.reverse,
      quickHash: sources.find((s) => s.id === currentClip.source_id)?.quick_hash ?? "",
    };
    // v5.18: 剪切时 sources 可能尚未就绪导致 quickHash=""；粘贴时按 sourceId 回退解析
    const resolvedHash =
      cb.quickHash ||
      sources.find((s) => s.id === cb.sourceId)?.quick_hash ||
      "";
    // v3.8 FE-V38-012: 校验 quickHash 非空，避免后端用空字符串查找必然失败返回不友好的 404
    if (!resolvedHash) {
      setLastError("源文件缺少快速哈希，无法跨项目粘贴");
      clearErrorSoon();
      return;
    }
    try {
      const projects = await listProjects();
      const target = projects.find((p) => p.id !== projectId);
      if (!target) {
        setLastError("没有其他项目可粘贴");
        clearErrorSoon();
        return;
      }
      await runEdit(writeScope, writeEpoch, () => pasteClipCrossProject(projectId, {
        target_project_id: target.id,
        quick_hash: resolvedHash,
        in_frame: cb.inFrame,
        out_frame: cb.outFrame,
        ...(cb.freezeDuration ? { freeze_duration_sec: cb.freezeDuration } : {}),
        ...(cb.reverse ? { reverse: true } : {}),
        after_clip_id: currentClip.id,
      }));
      setCanUndo(true); setCanRedo(false); setLastAction("已跨项目粘贴");
    } catch (e) {
      setLastError(formatError("跨项目粘贴失败", "操作未能完成。建议：稍后重试，或检查源文件是否可访问。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
    refresh();
  }, [online, currentClip, cutClipboard, sources, clearLastActionSoon, clearErrorSoon, refresh, projectId, getAttributeScope, runEdit]);

  const handleCopy = useCallback(() => {
    if (!online) { setLastError("离线模式：只读"); return; }
    if (!currentClip) return;
    const src = sources.find((s) => s.id === currentClip.source_id);
    setCutClipboard({
      sourceId: currentClip.source_id,
      inFrame: currentClip.in_frame,
      outFrame: currentClip.out_frame,
        freezeDuration: currentClip.freeze_duration_sec,
        reverse: currentClip.reverse,
      quickHash: src?.quick_hash ?? "",
    });
    setLastAction("已复制到剪贴板");
    clearLastActionSoon();
  }, [online, currentClip, sources, clearLastActionSoon]);

  const handlePaste = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; }
    if (!cutClipboard) return;
    // P1-FE-2 (v5.9): 防双击守卫，与 handleDelete deletingRef 模式一致
    if (pastingRef.current) return;
    pastingRef.current = true;
    const afterId = currentClip ? currentClip.id : 0;
    try {
      await runEdit(writeScope, writeEpoch, () => pasteClip(projectId, {
        source_id: cutClipboard.sourceId,
        in_frame: cutClipboard.inFrame,
        out_frame: cutClipboard.outFrame,
        ...(cutClipboard.freezeDuration ? { freeze_duration_sec: cutClipboard.freezeDuration } : {}),
        ...(cutClipboard.reverse ? { reverse: true } : {}),
        after_clip_id: afterId,
      }));
      setCanUndo(true); setCanRedo(false); setLastAction("已粘贴");
    } catch (e) {
      setLastError(formatError("粘贴失败", "操作未能完成。建议：稍后重试。", e));
      clearErrorSoon();
    } finally {
      pastingRef.current = false;
    }
    clearLastActionSoon();
    refresh();
  }, [online, cutClipboard, currentClip, projectId, clearErrorSoon, clearLastActionSoon, refresh, getAttributeScope, runEdit]);

  // ---- O-18 跳到上一剪辑点：跳到当前片段的起始剪辑点 ----
  const handleJumpPrevCut = useCallback(() => {
    if (!connected) return; // 离线只读禁用导航(issue8b)
    if (currentIdx < 0) return;
    setScrollSec(clampScrollSec(clipStarts[currentIdx] - centerOffsetSec));
  }, [connected, currentIdx, clipStarts, centerOffsetSec, clampScrollSec]);

  // ---- O-18 跳到下一剪辑点：跳到下一片段的起始剪辑点 ----
  const handleJumpNextCut = useCallback(() => {
    if (!connected) return; // 离线只读禁用导航(issue8b)
    if (currentIdx < 0) return;
    const nextStart = currentIdx + 1 < clipStarts.length ? clipStarts[currentIdx + 1] : totalSec(clips, sources);
    setScrollSec(clampScrollSec(nextStart - centerOffsetSec));
  }, [connected, currentIdx, clipStarts, clips, sources, centerOffsetSec, clampScrollSec]);

  // ---- O-22 跳到起点：中线对齐到时间线起始(0s) ----
  const handleJumpStart = useCallback(() => {
    if (!connected) return; // 离线只读禁用导航(issue8b)
    setScrollSec(clampScrollSec(-centerOffsetSec));
  }, [connected, centerOffsetSec, clampScrollSec]);

  // ---- O-22 跳到末尾：中线对齐到时间线末尾(totalSec) ----
  const handleJumpEnd = useCallback(() => {
    if (!connected) return; // 离线只读禁用导航(issue8b)
    setScrollSec(clampScrollSec(totalSec(clips, sources) - centerOffsetSec));
  }, [connected, clips, sources, centerOffsetSec, clampScrollSec]);

  // ---- O-06 磁吸开关切换 ----
  const toggleSnap = useCallback(() => {
    if (!online) return; // 离线只读禁用切换(issue10)
    setSnapEnabled((v) => !v);
  }, [online]);

  // ---- ParamPanel inline 回调 useCallback 化，避免破坏 ParamPanel 的 React.memo(L-3) ----
  const handleParamChange = useCallback((t: Transform, mode?: string) => {
    if (currentClip) stageTransform(currentClip, t, mode);
  }, [currentClip, stageTransform]);
  const handleFitModeChange = useCallback((mode: string) => {
    const scope = getAttributeScope();
    if (!online || !scope || scope.historyBusy || scope.conflicted || !currentClip || transformMode !== 'off') return;
    if (mode === "contain" || mode === "cover" || mode === "blur") {
      const isDefault = transform.scale === 1 && transform.rotation === 0 && transform.tx === 0 && transform.ty === 0;
      if (!isDefault && !window.confirm("切换适配模式将重置画面变换，确定？")) return;
      stageTransform(currentClip, { ...transform, scale: 1, tx: 0, ty: 0, rotation: 0 }, mode);
    } else {
      stageTransform(currentClip, transform, mode);
    }
  }, [online, currentClip, transformMode, transform, getAttributeScope, stageTransform]);
  const handleParamSave = useCallback(async () => {
    const scope = getAttributeScope();
    if (scope && currentClip && await flushTransform(currentClip.id) && getAttributeScope() === scope && !scope.historyBusy) {
      setLastAction("变换已保存");
      clearLastActionSoon();
    }
  }, [currentClip, clearLastActionSoon, getAttributeScope, flushTransform]);
  const handleAspectChange = useCallback(async (ratio: string) => {
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy) return;
    if (ratio === aspect || scope.writes.size) return;
    try {
      await runEdit(scope, scope.meta?.history_epoch, () => apiSetAspect(projectId, ratio));
      if (getAttributeScope() !== scope) return;
      setAspectState(ratio);
      setLastAction("比例已更新");
      await refresh();
    } catch (e) {
      if (getAttributeScope() !== scope) return;
      setLastError(formatError("更新比例失败", "参数保存失败。建议：稍后重试。", e));
    }
    clearLastActionSoon(); clearErrorSoon();
  }, [aspect, clearErrorSoon, clearLastActionSoon, online, projectId, getAttributeScope, runEdit, refresh]);
  const handleProjectFPSChange = useCallback(async (fps: number) => {
    const scope = getAttributeScope();
    if (!online || !projectFPS || clips.length || !scope || scope.historyBusy || scope.writes.size) return;
    try {
      await runEdit(scope, scope.meta?.history_epoch, () => apiSetProjectFPS(projectId, fps));
      if (getAttributeScope() === scope) setLastAction("项目帧率已更新");
    } catch (e) {
      if (getAttributeScope() === scope && !scope.conflicted) {
        setLastError(formatError("更新项目帧率失败", "请确认项目时间线为空后再试。", e));
      }
    }
    await refresh();
    clearLastActionSoon(); clearErrorSoon();
  }, [getAttributeScope, online, projectFPS, clips.length, runEdit, projectId, refresh, clearLastActionSoon, clearErrorSoon]);

  const handleCopyAttrs = useCallback(async () => {
    const writeScope = getAttributeScope();
    const writeEpoch = writeScope?.meta?.history_epoch;
    if (!online) { setLastError("离线模式：只读"); return; } // 离线只读禁用编辑(M-1)
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || !currentClip) return;
    setClipboardAttrs({ tx: transformRef.current.tx, ty: transformRef.current.ty, scale: transformRef.current.scale, rotation: transformRef.current.rotation, fit_mode: fitModeRef.current, flip_h: transformRef.current.flip_h, flip_v: transformRef.current.flip_v });
    scope.inFlight++;
    try {
      const targetIds = clips
        .filter((c) => c.id !== currentClip.id)
        .map((c) => c.id);
      if (targetIds.length > 0) {
        await runEdit(writeScope, writeEpoch, () => copyAttrs(projectId, currentClip.id, targetIds));
        if (getAttributeScope() !== scope) return;
        setLastAction("属性已复制到其他片段");
      } else {
        setLastError("没有其他片段可复制");
      }
    } catch (e) {
      if (writeScope?.conflicted) return;      if (getAttributeScope() !== scope) return;
      setLastError(formatError("复制属性失败", "操作未能完成。建议：稍后重试。", e));
    } finally { scope.inFlight--; }
    clearLastActionSoon(); clearErrorSoon();
  }, [online, currentClip, transformRef, fitModeRef, clearLastActionSoon, clearErrorSoon, clips, projectId, getAttributeScope, runEdit]);

  // 粘贴属性 useCallback 化，避免 inline 箭头函数破坏 ParamPanel memo（审核 P1）
  const handlePasteAttrs = useCallback(async () => {
    if (!online) { setLastError("离线模式：只读"); return; }
    const scope = getAttributeScope();
    if (!scope || scope.historyBusy || scope.conflicted || !currentClip || !clipboardAttrs) return;
    const { fit_mode, ...geometry } = clipboardAttrs;
    if (stageTransform(currentClip, geometry, fit_mode) && await flushTransform(currentClip.id) &&
        getAttributeScope() === scope && !scope.historyBusy) {
      setLastAction("属性已粘贴");
      clearLastActionSoon();
    }
  }, [online, currentClip, clipboardAttrs, clearLastActionSoon, getAttributeScope, stageTransform, flushTransform]);

  // 预览区真实比例计算：竖屏比例(ah>=aw)以高度驱动，横屏比例以宽度驱动
  // 避免 max-height 裁切导致 aspectRatio 失效（9:16 在 width:100% 下高度超 45vh 被裁，比例失真）
  const [aspectW, aspectH] = aspect.split(":").map(Number);
  const isPortraitPreview = aspectH >= aspectW;
  // 移动/属性/AI Tab 还需要显示底部操作区；缩小预览区，避免固定时间线把操作区压成零高度。
  const compactPreview = activeTab === "move" || activeTab === "props" || activeTab === "ai";
  const previewViewportHeight = compactPreview ? "20vh" : "45vh";
  const showPreview = activeTab === "cut" || compactPreview;
  const previewAreaStyle: React.CSSProperties = isPortraitPreview
    ? { flexShrink: 0, position: "relative", height: previewViewportHeight, aspectRatio: aspect.replace(":", "/"), maxWidth: "100%", margin: "0 auto", minHeight: 120, overflowX: "hidden", overflowY: "visible", display: showPreview ? "block" : "none" }
    : { flexShrink: 0, position: "relative", width: "100%", aspectRatio: aspect.replace(":", "/"), maxHeight: previewViewportHeight, minHeight: 120, overflowX: "hidden", overflowY: "visible", display: showPreview ? "block" : "none" };

  return (
    <div className="phone" style={{ display: "flex", flexDirection: "column", height: "100dvh", overflow: "hidden", padding: 8 }}>
      {/* 第1区：顶部固定（导航+横幅+Tab栏），flexShrink:0 */}
      <div style={{ flexShrink: 0 }}>
        <div className="row" style={{ minHeight: "auto", padding: "2px 0", alignItems: "center" }}>
          <button onClick={onBack} style={{ fontSize: 12, padding: "2px 6px", minHeight: "var(--toolbar-min-h)", minWidth: 44 }}>← 项目</button>
          <h3 style={{ fontSize: 16, margin: 0 }}>编辑器</h3>
          <details className="preview-settings" onToggle={(event) => setPreviewSettingsOpen(event.currentTarget.open)}>
            <summary>预览设置</summary>
            <div className="preview-settings-menu">
              <PreviewQualitySetting />
              {previewSettingsOpen && <EncoderStatus />}
            </div>
          </details>
          {/* AI 建议按钮移到标题行（原预览区灯泡图标，用户反馈遮挡画面）
              始终渲染保持入口可见性，离线/无片段/已有建议时 disabled+opacity 提示
              loading 态保持💡图标避免文字撑爆标题行布局 */}
          <button
            onClick={handleFetchAISuggestion}
            disabled={!currentClip || !online || suggestionLoading || !!aiSuggestion}
            style={{ marginLeft: "auto", fontSize: 12, padding: "0 8px", minHeight: "var(--toolbar-min-h)", minWidth: "var(--toolbar-min-h)", background: "rgba(0,0,0,0.4)", color: "var(--color-accent-text)", border: "1px solid var(--color-border-2)", borderRadius: 4, opacity: (!currentClip || !online || suggestionLoading || aiSuggestion) ? 0.4 : 1 }}
            title={!online ? "离线模式不可用" : !currentClip ? "无当前片段" : aiSuggestion ? "已有建议，关闭后可重新获取" : "获取 AI 剪辑建议"}
            aria-label={suggestionLoading ? "AI建议加载中" : !online ? "离线模式不可用" : !currentClip ? "无当前片段" : aiSuggestion ? "已有建议" : "获取AI剪辑建议"}
          >
            {suggestionLoading ? "💡…" : "💡"}
          </button>
        </div>
        <OfflineBanner online={connected} />
        {/* v5.11 P-06: 磁盘剩余空间告警 banner（仅 disk_alert_threshold_gb > 0 且剩余 < 阈值时显示） */}
        <DiskAlertBanner
          low={diskAlert.low}
          freePercent={diskAlert.freePercent}
          thresholdGB={diskAlert.thresholdGB}
          onCleanup={handleDiskAlertCleanup}
        />
        {/* F-06 会话冲突横幅：409 时显示占用者标识 + 强制占用按钮 */}
        {sessionConflict && (
          <div style={{ background: "var(--color-error)", color: "var(--color-text-h)", padding: "8px 12px", fontSize: 12, display: "flex", alignItems: "center", gap: 8 }}>
            <span style={{ flex: "1 1 auto", minWidth: 0, overflowWrap: "anywhere" }}>另一台设备正在编辑，本机只读。{sessionConflict.started_at && `开始于 ${new Date(sessionConflict.started_at).toLocaleString()}`}</span>
            <button onClick={handleForceAcquire} style={{ flexShrink: 0, background: "var(--color-surface)", color: "var(--color-error)", border: "none", padding: "10px 12px", borderRadius: 4, fontWeight: "bold", minHeight: 44 }}>接管编辑</button>
          </div>
        )}
        <StatusToasts sources={sources} storageLow={storageLow} onRetry={handleStatusRetry} onRelink={handleRelink} />

        {/* 6 Tab 切换栏（剪辑/移动/属性/AI/素材/导出） */}
        <div role="tablist" style={{ display: "flex", borderBottom: "1px solid var(--color-border)" }}>
        {(["cut", "move", "props", "ai", "src", "export"] as TabKey[]).map((tab) => (
          <button
            key={tab}
            type="button"
            role="tab"
            aria-selected={activeTab === tab}
            data-testid={`tab-${tab}`}
            onClick={() => setActiveTab(tab)}
            style={{
              flex: 1,
              textAlign: "center",
              padding: "10px 2px",
              color: activeTab === tab ? "var(--color-accent-blue)" : "var(--color-text-muted)",
              fontSize: 12,
              fontWeight: activeTab === tab ? "bold" : "normal",
              cursor: "pointer",
              minHeight: 44,
              display: "flex",
              alignItems: "center",
              justifyContent: "center",
              whiteSpace: "nowrap",
              overflow: "hidden",
              background: "transparent",
              border: "none",
              borderBottomWidth: 2,
              borderBottomStyle: "solid",
              borderBottomColor: activeTab === tab ? "var(--color-accent-blue)" : "transparent",
            }}
          >
            {tab === "cut" && "✂剪辑"}
            {tab === "move" && "🚚移动"}
            {tab === "props" && "🎨属性"}
            {tab === "ai" && "🤖AI"}
            {tab === "src" && "📁素材"}
            {tab === "export" && "📤导出"}
          </button>
        ))}
        </div>
      </div>

      {/* 第2区：预览区固定，仅在剪辑/移动/属性/AI Tab 显示；素材/导出 Tab 隐藏以腾出空间（display:none 保持挂载状态，避免 video/canvas 重建闪烁） */}
      <div data-testid="preview-area" style={previewAreaStyle} inert={!!sessionConflict || historyBusy || historyRefreshFailed}>
        <PreviewPlayer
          projectId={projectId}
          clips={clips}
          sources={sources}
          currentSec={centerSec}
          lowBandwidth={lowBandwidth}
          onPreviewReady={handlePreviewReady}
          initialProjectLoading={previewDataScope !== attributeScopeToken}
          deferMediaRequests={lowBandwidth && timelineScrubbing && !playing}
          fps={currentFps}
          aspect={aspect}
          onSeekSec={handlePreviewSeekSec}
          onProgressDraggingChange={handlePreviewProgressDragging}
          scrubbing={timelineScrubbing}
          scrubCancelled={timelineScrubCancelled}
          seekFeedbackEnabled={connected && showPreview && !historyBusy && !historyRefreshFailed}
          transform={transform}
          fitMode={fitMode}
          playing={playing}
          onPlayingChange={setPlaying}
          onTransformChange={handlePreviewTransformChange}
          speed={speed}
          onSpeedChange={handleSpeedChange}
          brightness={color.brightness}
          contrast={color.contrast}
          saturation={color.saturation}
          temperature={color.temperature}
          tint={color.tint}
          keyframes={keyframes}
          showProgress={true}
          transformMode={transformMode}
          onToggleTransformMode={handleSetTransformMode}
        />
        {/* AI 建议气泡 (L-05)：绝对定位在预览区右上角，不干扰主 UI */}
        <AISuggestionBubble
          suggestion={aiSuggestion}
          onAccept={handleAcceptSuggestion}
          onReject={handleRejectSuggestion}
          onClose={handleCloseSuggestion}
          loading={suggestionLoading}
        />
      </div>

      {/* lastAction/lastError 提示条：独立于 Tab display 容器，确保在所有 Tab（含素材/导出）均可见。
          之前嵌套在 Timeline display 容器内导致素材/导出 Tab 的上传失败/导出错误等反馈不可见。 */}
      {lastAction && <div style={{ background: "var(--color-success)", color: "var(--color-text-h)", padding: "4px 8px", borderRadius: 4, fontSize: 12, marginBottom: 4 }}>{lastAction}</div>}
      {lastError && <div role="status" aria-live="polite" style={{ background: "var(--color-error)", color: "var(--color-text-h)", padding: "4px 8px", borderRadius: 4, fontSize: 12, marginBottom: 4 }}>{lastError}</div>}
      {historyBusy && <div role="status">历史确认期间暂停编辑</div>}
      {historyRefreshFailed && historyBusy && <button type="button" onClick={handleStatusRetry}>继续确认历史操作</button>}
      {historyRefreshFailed && !historyBusy && <button type="button" onClick={discardConflictedEdits}>放弃未保存输入并重新加载</button>}

      {/* 第3区：Timeline（固定，预览区下方），仅在剪辑/移动/属性/AI Tab 显示（display:none 保持挂载） */}
      <div inert={!!sessionConflict || historyBusy || historyRefreshFailed} style={{ flexShrink: 0, display: showPreview ? "block" : "none" }}>
      <Timeline
        clips={clips}
        sources={sources}
        pxPerSecond={pxPerSecond}
        scrollSec={scrollSec}
        projectId={projectId}
        onScroll={handleTimelineScroll}
        onScrubbingChange={handleTimelineScrubbing}
        lowBandwidth={lowBandwidth}
        deferMediaRequests={waitingForInitialPreview || (lowBandwidth && timelineScrubbing) ||
          (previewProgressStartedWeak !== null && (previewProgressStartedWeak || lowBandwidth))}
        onZoom={handleTimelineZoom}
        multiSelectMode={multiSelectMode}
        selectedClipIds={selectedClipIds}
        onClipClick={handleClipClick}
        markers={markers}
        onAddMarker={sessionConflict ? undefined : handleAddMarker}
        onDeleteMarker={sessionConflict ? undefined : handleDeleteMarker}
        keyframes={keyframes}
        onDeleteKeyframe={sessionConflict ? undefined : handleDeleteKeyframe}
        onMoveKeyframe={sessionConflict ? undefined : handleMoveKeyframe}
        planItems={planItems}
        onApplyPlanItem={handleApplyAIPlanItem}
        onRejectPlanItem={handleRejectAIPlanItem}
        applyingPlan={applyingPlan}
        snapEnabled={snapEnabled}
        onReorder={sessionConflict ? undefined : handleReorder}
        onWidthChange={setTimelineW}
        onUndo={handleUndo}
        onRedo={handleRedo}
        canUndo={online && canUndo && !historyBusy}
        canRedo={online && canRedo && !historyBusy}
        aspect={aspect}
        onAspectChange={sessionConflict ? undefined : handleAspectChange}
        compact={compactPreview}
      />
      <div style={{ fontSize: 11, color: "var(--color-text-muted)", marginTop: 2 }}>
        播放头: {rulerLabelSec(centerSec)}
        {currentClip && ` | #${currentClip.id} 帧 ${currentSrcFrame}`}
      </div>
      </div>

      {/* 第4区：底部控制区，flex:1 可滚动 */}
      <div style={{ flex: "1 1 auto", overflowY: "auto", minHeight: 0, WebkitOverflowScrolling: "touch" }}>
        {/* 剪辑 Tab：ClipToolbar + 跳剪辑点 + 磁吸/剪切/跨项目粘贴 */}
        <div style={{ display: activeTab === "cut" ? "block" : "none" }}>
      <ClipToolbar
        hasClip={online && !!currentClip && currentGroupId === 0 && !historyBusy}
        onSplit={handleSplit}
        onDelete={handleDelete}
        onMerge={handleMerge}
        onDuplicate={handleDuplicate}
        onFreeze={handleFreeze}
        freezeClipId={currentClip?.id}
        freezeDuration={currentClip?.freeze_duration_sec}
        onReplace={handleReplace}
        onCut={handleCut}
        onCopy={handleCopy}
        onPaste={handlePaste}
        canPaste={online && !!cutClipboard}
        transformMode={transformMode}
        onSetTransformMode={handleSetTransformMode}
      />
      {/* O-18/O-22 跳剪辑点 + 首尾跳转 + O-06 磁吸开关 + O-08 剪切/跨项目粘贴 */}
      <div style={{ display: "flex", gap: 4, marginBottom: 6, flexWrap: "wrap" }}>
        <button disabled={!currentClip} onClick={handleJumpStart} title="中线跳到时间线最开头(0秒)" style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }}>⏮ 开头</button>
        <button disabled={!currentClip} onClick={handleJumpPrevCut} title="中线跳到当前片段的开头" style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }}>◀ 上一段</button>
        <button disabled={!currentClip} onClick={handleJumpNextCut} title="中线跳到下一段的开头" style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }}>下一段 ▶</button>
        <button disabled={!currentClip} onClick={handleJumpEnd} title="中线跳到时间线最末尾" style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }}>结尾 ⏭</button>
        <button disabled={!currentClip} onClick={toggleSnap} style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }}>{snapEnabled ? "磁吸开" : "磁吸关"}</button>
        <button disabled={!currentClip || !cutClipboard} onClick={handlePasteCrossProject} style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)" }} title="将剪贴板内容粘贴到其他项目">跨项目粘贴</button>
      </div>
      </div>

        {/* 移动 Tab：组操作 + 左右移动片段 + 多选/批量删除 */}
        <div inert={!!sessionConflict} style={{ display: activeTab === "move" ? "block" : "none", paddingBottom: 12 }}>
      <GroupToolbar
        grouped={currentGroupId !== 0}
        hasActiveGroup={activeGroupId !== 0}
        hasClip={!!currentClip}
        groupOptions={groupOptions}
        activeGroupId={activeGroupId}
        onNew={gNew}
        onJoin={gJoin}
        onLeave={gLeave}
        onDelete={gDelete}
        onDuplicate={gDuplicate}
        onMoveLeft={handleGMoveLeft}
        onMoveRight={handleGMoveRight}
        onDissolve={gDissolve}
        onSelectGroup={handleSelectGroup}
      />
      {/* 左移/右移片段 */}
      <div style={{ display: "flex", gap: 6, marginBottom: 6 }}>
        <button disabled={!currentClip || currentGroupId !== 0} onClick={() => handleMove(-1)} style={{ minHeight: "var(--toolbar-min-h)", padding: "6px 8px", fontSize: 12 }}>◀ 左移片段</button>
        <button disabled={!currentClip || currentGroupId !== 0} onClick={() => handleMove(1)} style={{ minHeight: "var(--toolbar-min-h)", padding: "6px 8px", fontSize: 12 }}>右移片段 ▶</button>
      </div>
      {/* 多选模式 + 批量删除 */}
      <div style={{ display: "flex", gap: 6, marginBottom: 6 }}>
        <button onClick={toggleMultiSelect} style={{ fontSize: 12, padding: "6px 8px", borderRadius: 4, border: "1px solid var(--color-border-2)", background: multiSelectMode ? "var(--color-accent-blue)" : "var(--color-border)", color: "var(--color-text)", cursor: "pointer", minHeight: "var(--toolbar-min-h)" }}>
          {multiSelectMode ? "退出多选" : "多选"}
        </button>
        {multiSelectMode && (
          <button
            disabled={selectedClipIds.size === 0}
            onClick={handleBatchDelete}
            style={{ fontSize: 12, padding: "6px 8px", borderRadius: 4, border: "1px solid var(--color-border-2)", background: "var(--color-border)", color: "var(--color-text)", cursor: selectedClipIds.size === 0 ? "default" : "pointer", opacity: selectedClipIds.size === 0 ? 0.4 : 1, minHeight: "var(--toolbar-min-h)" }}
          >
            批量删除 ({selectedClipIds.size})
          </button>
        )}
      </div>
      </div>

        {/* 属性 Tab：ParamPanel（含粘贴属性，紧邻复制属性） */}
        <div inert={!!sessionConflict || historyBusy || historyRefreshFailed} style={{ display: activeTab === "props" ? "block" : "none", paddingBottom: 12 }}>
      <ParamPanel
        transform={transform}
        fitMode={fitMode}
        onChange={handleParamChange}
        onFitModeChange={handleFitModeChange}
        onSave={handleParamSave}
        onCopyAttrs={handleCopyAttrs}
        onReplaceSource={handleReplace}
        hasClip={!!currentClip}
        volume={volume}
        muted={muted}
        onVolumeChange={handleVolumeChange}
        onMuteToggle={handleMuteToggle}
        brightness={color.brightness}
        contrast={color.contrast}
        saturation={color.saturation}
        temperature={color.temperature}
        tint={color.tint}
        onColorChange={handleColorChange}
        fadeInSec={fadeInSec}
        fadeOutSec={fadeOutSec}
        onFadeChange={handleFadeChange}
        reverse={reverse}
        freeze={Boolean(currentClip?.freeze_duration_sec)}
        onReverseToggle={handleReverseToggle}
        currentSec={currentClip ? centerSec - currentClipStartSec : 0}
        keyframes={keyframes}
        onAddKeyframe={handleAddKeyframe}
        onDeleteKeyframe={sessionConflict ? undefined : handleDeleteKeyframe}
        onKeyframeEasing={handleKeyframeEasing}
        planItems={planItems}
        currentClipIndex={currentIdx}
        onApplyPlanItem={handleApplyAIPlanItem}
        onRejectPlanItem={handleRejectAIPlanItem}
        applyingPlan={applyingPlan}
        onPasteAttrs={handlePasteAttrs}
        canPaste={!!clipboardAttrs}
      />
      </div>

        {/* AI Tab：AI 计划生成/应用/拒绝 + AI 建议获取 */}
        <div inert={!!sessionConflict} style={{ display: activeTab === "ai" ? "block" : "none", paddingBottom: 12 }}>
      {/* AI 计划 */}
      {clips.length > 0 && (
        <div style={{ marginBottom: 8 }}>
          <h4 style={{ margin: "0 0 6px" }}>AI 计划</h4>
          <button
            onClick={handleGenerateAIPlan}
            disabled={!currentClip || !online || generatingPlan}
            style={{ fontSize: 12, padding: "6px 8px", borderRadius: 4, border: "1px solid var(--color-border-2)", background: generatingPlan ? "var(--color-border-2)" : "var(--color-border)", color: "var(--color-text)", cursor: (!currentClip || !online || generatingPlan) ? "default" : "pointer", opacity: (!currentClip || !online || generatingPlan) ? 0.6 : 1, minHeight: "var(--toolbar-min-h)" }}
          >
            {generatingPlan ? "生成中..." : "✨ 生成 AI 计划"}
          </button>
          {planItems.length > 0 && (
            <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 4 }}>
              当前计划 {planItems.length} 项，在 Timeline 中查看覆盖层，点击接受/拒绝
            </div>
          )}
        </div>
      )}
      {/* AI 学习建议 */}
      <div style={{ marginBottom: 8 }}>
        <h4 style={{ margin: "0 0 6px" }}>AI 学习建议</h4>
        <button
          onClick={handleFetchAISuggestion}
          disabled={!currentClip || !online || suggestionLoading}
          style={{ fontSize: 12, padding: "6px 8px", borderRadius: 4, border: "1px solid var(--color-border-2)", background: suggestionLoading ? "var(--color-border-2)" : "var(--color-border)", color: "var(--color-text)", cursor: (!currentClip || suggestionLoading) ? "default" : "pointer", opacity: (!currentClip || suggestionLoading) ? 0.6 : 1, minHeight: "var(--toolbar-min-h)" }}
        >
          {suggestionLoading ? "AI思考中…" : "💡 获取 AI 建议"}
        </button>
        {aiSuggestion && (
          <div style={{ fontSize: 12, color: "var(--color-text-muted)", marginTop: 4 }}>
            建议显示在预览区右上角气泡中
          </div>
        )}
      </div>
      </div>

        {/* 素材 Tab 内容区：SourceBrowser + SourceLibrary */}
        {/* v5.39 FE-1: 条件挂载替代 display:none，离开 src Tab 时组件完全卸载，
            释放 WebSocket/timer/监听器和异步序号，避免隐藏 Tab 触发素材/导出副作用 */}
        {activeTab === "src" && (
        <div style={{ paddingBottom: 12 }}>
      {/* 导入素材 */}
      <details open>
        <summary>导入素材</summary>
        <Suspense fallback={<div style={{ padding: 12, color: "var(--color-text-muted)" }}>加载素材浏览...</div>}>
          <SourceBrowser projectId={projectId} onUploadComplete={refresh} onImport={handleSourceBrowserImport} online={online} onError={handleSourceBrowserError} />
        </Suspense>
      </details>
      <Suspense fallback={<div style={{ padding: 12, color: "var(--color-text-muted)" }}>加载素材库...</div>}>
        <SourceLibrary projectId={projectId} onAdd={handleSourceLibraryAdd} currentClipId={currentClip?.id} online={online} />
      </Suspense>
      </div>
        )}

        {/* 导出 Tab 内容区：ExportPage + 存储管理面板（切片42） */}
        {/* v5.39 FE-1: 条件挂载替代 display:none，离开 export Tab 时组件完全卸载 */}
        {activeTab === "export" && sessionConflict && (
          <Suspense fallback={<div>加载成片…</div>}>
            <ExportedList projectId={projectId} readOnly />
          </Suspense>
        )}
        {activeTab === "export" && !sessionConflict && (
        <div style={{ paddingBottom: 12 }}>
      <div style={{ height: 12 }} />
      <Suspense fallback={<div style={{ padding: 12, color: "var(--color-text-muted)" }}>加载导出面板...</div>}>
        <ExportPage key={projectId} projectId={projectId} canExport={clips.length > 0} aspect={aspect} projectFPS={projectFPS} onProjectFPSChange={online && !historyBusy && projectFPS ? handleProjectFPSChange : undefined} durationSec={timelineEndSec} onBackToEdit={handleBackToEdit} />
      </Suspense>
      <div style={{ borderTop: "1px solid var(--color-border)", marginTop: 8, paddingTop: 8 }}>
        <div style={{ fontSize: 13, color: "var(--color-text-muted)", marginBottom: 4 }}>存储管理</div>
        <StoragePanel projectId={projectId} online={online} onError={handleSourceBrowserError} onSuccess={handleStorageSuccess} />
      </div>
      </div>
        )}

      </div>
    </div>
  );
}
