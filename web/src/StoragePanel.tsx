// 存储管理面板 (切片42 + v5.10 配额管理 + v5.11 清理预估弹窗 + v5.12 转移到 HDD)
// 显示磁盘剩余比例 + 配额进度条 + 分类占用 + 孤儿源列表 + 一键清理按钮 + 转移到 HDD 按钮
// 对抗性审核 P0-5/P1-1：后端原子校验+磁盘清理，前端二次确认防误删
// v5.10：新增分类统计、配额进度条、一键 LRU 清理（二次确认 3 秒复位）
// v5.11：清理预估弹窗（点击后先显示预计释放大小+分类列表，确认后再调用 cleanupStorage）
// v5.12：转移到 HDD 弹窗（手动转移 proxy/strip/waveform/frames 到 target_dir）
// v5.12.1 P1-doc-1 修复：对齐规格文档 4 类（不含 file_frames）

import { memo, useEffect, useState, useCallback, useRef } from "react";
import { ApiError, getStorage, deleteOrphanSource, getStorageDetails, cleanupStorage, transferStorage, cancelTransferStorage, type OrphanItem, type OrphanCleanupReceipt, type StorageDetails, type StorageCategory, type StorageTransferCategory } from "./api";
import { formatError } from "./utils/formatError";
import { sourceDisplayName } from "./mediaFmt";

interface StoragePanelProps {
  projectId: number;
  online: boolean;
  onError?: (msg: string) => void;
  // v5.12.2 P1-3 修复：成功 toast 走独立 onSuccess 通道，避免走 onError 红色错误通道误导用户
  onSuccess?: (msg: string) => void;
}

// v3.8 FE-V38-001: size 可选（后端孤儿扫描时 stat 可能失败），与 mediaFmt.fmtSize 签名对齐
function fmtSize(bytes?: number): string {
  if (!bytes || bytes <= 0) return "未知";
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + " KB";
  if (bytes < 1024 * 1024 * 1024) return (bytes / (1024 * 1024)).toFixed(1) + " MB";
  return (bytes / (1024 * 1024 * 1024)).toFixed(2) + " GB";
}

function hasHTTPStatus(error: unknown, status: number): boolean {
  return typeof error === "object"
    && error !== null
    && "status" in error
    && (error as { status?: unknown }).status === status;
}

function fmtPct(ratio: number): string {
  // P2-1 修复：free_ratio=-1 表示未知（FreeRatio 错误），显示"未知"避免 0.0% 误导
  if (ratio < 0) return "未知";
  return (ratio * 100).toFixed(1) + "%";
}

// 分类中文名映射（v5.10）
const CATEGORY_LABELS: Record<StorageCategory, string> = {
  proxy: "代理视频",
  strip: "条带缩略图",
  frames: "项目帧截图",
  file_frames: "未导入帧预览",
  waveform: "波形数据",
  export: "导出文件",
  uploads: "上传源文件",
  other: "其他",
};

// 分类显示顺序（按可清理优先级从高到低，便于用户判断清理价值）
const CATEGORY_ORDER: StorageCategory[] = ["export", "frames", "file_frames", "waveform", "strip", "proxy", "uploads", "other"];

// v5.13 P3-2: 转移历史本地缓存常量与类型（localStorage 持久化，最多 10 条 LRU）
// 设计：每次转移成功后追加一条历史记录，UI 显示「最近转移」折叠面板（默认折叠）。
// 持久化到 localStorage key `storage_transfer_history_<projectId>`，切项目时加载对应历史。
// 隐私模式 localStorage 禁用时降级为内存数组（try-catch 包裹所有 localStorage 操作）。
// 历史 LRU 淘汰：超过 10 条时丢弃最旧记录（unshift 新记录到队首，pop 最旧）。
const STORAGE_HISTORY_MAX = 10;

// TransferHistoryEntry: 转移历史单条记录
// 字段说明：
//   - timestamp: 转移完成时间戳（Date.now()）
//   - category: 转移分类（proxy|strip|waveform|frames）；多分类合并时用「+」连接
//   - targetDir: 目标目录绝对路径
//   - transferred: 成功转移文件数
//   - failed: 失败文件数（含截断计数）
//   - dbError: DB 更新是否出错
// localStorage 兼容：旧客户端无此字段时不显示历史面板，向后兼容。
type TransferHistoryEntry = {
  timestamp: number;
  category: string;
  targetDir: string;
  transferred: number;
  failed: number;
  dbError: boolean;
};

const ORPHAN_OUTCOME: Record<OrphanCleanupReceipt["outcome"], string> = {
  deleted: "文件和素材记录已永久删除",
  protected: "受保护，素材记录已保留",
  missing: "文件缺失，素材记录已保留",
  pending: "待恢复，素材记录已保留",
  failed: "清理失败，素材记录已保留",
};

export const StoragePanel = memo(function StoragePanel({ projectId, online, onError, onSuccess }: StoragePanelProps) {
  // 初始值 -1 表示未知，避免首次加载前显示 0.0% 误导（与后端 free_ratio=-1 语义一致）
  const [freeRatio, setFreeRatio] = useState(-1);
  const [low, setLow] = useState(false);
  const [orphans, setOrphans] = useState<OrphanItem[]>([]);
  const [orphanCleanup, setOrphanCleanup] = useState<OrphanCleanupReceipt[]>([]);
  const [loading, setLoading] = useState(false);
  const [confirming, setConfirming] = useState<Pick<OrphanItem, "id" | "path"> | null>(null);
  const [deleting, setDeleting] = useState(false);
  const orphanDeletingRef = useRef(false);

  // v5.10: 分类详情与配额信息
  const [details, setDetails] = useState<StorageDetails | null>(null);
  const [cleanupRunning, setCleanupRunning] = useState(false);
  // v5.11: 清理预估弹窗状态
  // cleanupEstimate 非 null 时显示弹窗，含可清理分类与预计释放大小
  // cleanupRunningRef 防双击守卫（与 exportingRef 模式一致）
  const [cleanupEstimate, setCleanupEstimate] = useState<{ categories: { cat: StorageCategory; bytes: number; note?: string }[]; totalBytes: number; emergency: boolean } | null>(null);
  const cleanupRunningRef = useRef(false);

  // v5.12: 转移到 HDD 弹窗状态
  // transferDialog 非 null 时显示弹窗，含 target_dir 输入框 + 可选分类列表
  // transferRunningRef 防双击守卫（与 cleanupRunningRef 模式一致）
  const [transferDialog, setTransferDialog] = useState<{ targetDir: string; selectedCats: StorageTransferCategory[] } | null>(null);
  const [transferRunning, setTransferRunning] = useState(false);
  const transferRunningRef = useRef(false);
  const transferOperationRef = useRef<{ id: string; cancelRequested: boolean; settled: boolean } | null>(null);

  // v5.12.2 P1-9 修复：handleCleanupClick 双击竞态守卫
  // handleCleanupClick 是 async 函数，await getStorageDetails() 期间 cleanupEstimate/cleanupRunning 均未 set，
  // 现有守卫完全失效，用户可连点触发多个并发请求。
  const cleanupFetchingRef = useRef(false);

  // v5.13 P2-5: 转移取消守卫
  // transferCancelRef 防止取消按钮双击：用户点击「取消转移」后立即 disable，等待 cancelTransferStorage 返回。
  // 取消信号发送后，继续等待当前分类返回已提交资产和取消结果，
  // 此期间按钮显示「取消中…」禁用状态，避免重复发送 cancel 请求。
  const transferCancelRef = useRef(false);
  // transferCanceling: cancel API 进行中状态（用于按钮显示「取消中…」文案）
  const [transferCanceling, setTransferCanceling] = useState(false);

  // v5.13 P3-2: 转移历史本地缓存（localStorage 持久化，最多 STORAGE_HISTORY_MAX 条 LRU）
  // 设计：每次转移成功后追加一条历史记录，UI 显示「最近转移」折叠面板（默认折叠）。
  // 持久化到 localStorage key `storage_transfer_history_<projectId>`，切项目时加载对应历史。
  // 隐私模式 localStorage 禁用时降级为内存数组（try-catch 包裹所有 localStorage 操作）。
  // 历史 LRU 淘汰：超过 STORAGE_HISTORY_MAX 条时丢弃最旧记录（unshift 新记录到队首，pop 最旧）。
  const storageHistoryKey = `storage_transfer_history_${projectId}`;
  const [transferHistory, setTransferHistory] = useState<TransferHistoryEntry[]>([]);
  const [historyExpanded, setHistoryExpanded] = useState(false);

  // loadTransferHistory: 从 localStorage 加载对应项目的历史记录（P3-2）
  // 隐私模式 localStorage 禁用时 try-catch 降级为空数组，不抛异常。
  // JSON.parse 失败也降级为空数组（旧版本数据格式可能不兼容）。
  const loadTransferHistory = useCallback((key: string): TransferHistoryEntry[] => {
    try {
      const raw = localStorage.getItem(key);
      if (!raw) return [];
      const parsed = JSON.parse(raw);
      if (!Array.isArray(parsed)) return [];
      // 过滤无效条目（防止旧版本数据格式异常）
      return parsed.filter((e: unknown): e is TransferHistoryEntry => {
        if (typeof e !== "object" || e === null) return false;
        const entry = e as Record<string, unknown>;
        return typeof entry.timestamp === "number" &&
          typeof entry.category === "string" &&
          typeof entry.targetDir === "string" &&
          typeof entry.transferred === "number" &&
          typeof entry.failed === "number";
      });
    } catch {
      // 隐私模式禁用 localStorage 或 JSON.parse 失败 → 降级为空数组
      return [];
    }
  }, []);

  // saveTransferHistory: 保存历史记录到 localStorage（P3-2）
  // 隐私模式或 QuotaExceededError 时 try-catch 静默失败，仅保留内存数组。
  const saveTransferHistory = useCallback((key: string, history: TransferHistoryEntry[]): void => {
    try {
      localStorage.setItem(key, JSON.stringify(history));
    } catch {
      // QuotaExceededError 或隐私模式禁用 localStorage → 静默降级，仅保留内存数组
    }
  }, []);

  // 切项目时加载对应历史（P3-2）
  useEffect(() => {
    const history = loadTransferHistory(storageHistoryKey);
    if (mountedRef.current) {
      setTransferHistory(history);
      setHistoryExpanded(false); // 切项目时折叠历史面板
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId]);

  // v5.12.2 P1-4 修复：弹窗焦点管理（aria-modal 契约）
  // 打开时自动聚焦弹窗，关闭时恢复焦点到触发按钮
  const transferDialogRef = useRef<HTMLDivElement>(null);
  const cleanupDialogRef = useRef<HTMLDivElement>(null);

  // reqId: 竞态保护，快速切换项目时旧响应不覆盖新响应（P2-12）
  const reqIdRef = useRef(0);
  const mountedRef = useRef(true);
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);
  const refresh = useCallback(async () => {
    const localId = ++reqIdRef.current;
    setLoading(true);
    try {
      // 并行拉取基础信息与分类详情
      const [s, d] = await Promise.all([getStorage(projectId), getStorageDetails()]);
      // v4.8 P2-FE-1: 卸载后不 setState
      if (!mountedRef.current || localId !== reqIdRef.current) return;
      setFreeRatio(s.free_ratio);
      setLow(s.low);
      setOrphans(s.orphans ?? []);
      setOrphanCleanup(s.orphan_cleanup ?? []);

      setDetails(d);
    } catch {
      if (!mountedRef.current || localId !== reqIdRef.current) return;
      onError?.("加载存储信息失败");
    } finally {
      if (mountedRef.current && localId === reqIdRef.current) setLoading(false);
    }
  }, [projectId, onError]);

  useEffect(() => { refresh(); }, [refresh]);

  // 二次确认 3 秒自动复位（与 ExportedList/ProjectsPage 一致）
  useEffect(() => {
    if (confirming == null) return;
    const id = setTimeout(() => setConfirming(null), 3000);
    return () => clearTimeout(id);
  }, [confirming]);

  // v5.11: Esc 键关闭清理预估弹窗（参考 ExportPage 降级弹窗模式 P1-UI-4）
  useEffect(() => {
    if (!cleanupEstimate) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !cleanupRunningRef.current) {
        if (mountedRef.current) setCleanupEstimate(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [cleanupEstimate]);

  // v5.12: Esc 键关闭转移弹窗（与 cleanupEstimate 弹窗一致）
  useEffect(() => {
    if (!transferDialog) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape" && !transferRunningRef.current) {
        if (mountedRef.current) setTransferDialog(null);
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [transferDialog]);

  // 对抗性审查 B8：切换项目时复位二次确认态，避免误操作新项目的孤儿源。
  // v5.11: 同时复位预估弹窗状态。v5.12: 同时复位转移弹窗状态。
  // v5.12.2 P1-8 修复：同时复位 running 状态与 ref，避免跨项目状态泄漏（A 项目清理中切到 B 仍显示清理中）。
  // v5.13 P2-5: 同时复位取消状态与 ref（避免 A 项目取消中切到 B 仍显示取消中）。
  useEffect(() => {
    const oldOperation = transferOperationRef.current;
    if (oldOperation && !oldOperation.settled) {
      oldOperation.cancelRequested = true;
      void cancelTransferStorage(oldOperation.id).catch(() => {});
    }
    transferOperationRef.current = null;
    setConfirming(null);
    setCleanupEstimate(null);
    setTransferDialog(null);
    setCleanupRunning(false);
    setTransferRunning(false);
    setTransferCanceling(false);
    cleanupRunningRef.current = false;
    transferRunningRef.current = false;
    cleanupFetchingRef.current = false;
    transferCancelRef.current = false;
  }, [projectId]);

  // v5.12.2 P1-4 修复：弹窗焦点管理（aria-modal 契约）
  // 打开时聚焦弹窗容器（tabIndex={-1}），关闭时恢复焦点到触发按钮
  useEffect(() => {
    if (transferDialog) {
      const prevActive = document.activeElement as HTMLElement | null;
      // 异步聚焦避免与浏览器初始 focus 竞争
      requestAnimationFrame(() => transferDialogRef.current?.focus());
      return () => { prevActive?.focus?.(); };
    }
  }, [transferDialog]);

  useEffect(() => {
    if (cleanupEstimate) {
      const prevActive = document.activeElement as HTMLElement | null;
      requestAnimationFrame(() => cleanupDialogRef.current?.focus());
      return () => { prevActive?.focus?.(); };
    }
  }, [cleanupEstimate]);

  const handleDelete = useCallback(async (source: Pick<OrphanItem, "id" | "path">) => {
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    if (orphanDeletingRef.current) return;
    if (confirming?.id !== source.id) {
      setConfirming(source);
      return;
    }
    orphanDeletingRef.current = true;
    setConfirming(null);
    setDeleting(true);
    try {
      const result = await deleteOrphanSource(projectId, confirming.id, confirming.path);
      if (mountedRef.current) {
        if (result.cleanup_reason === "target_changed") onSuccess?.("素材目标已变化，未执行清理。");
        else if (result.cleanup_outcome === "deleted" && result.record_removed) onSuccess?.(ORPHAN_OUTCOME.deleted);
        else if (result.cleanup_outcome !== "deleted") onSuccess?.(ORPHAN_OUTCOME[result.cleanup_outcome]);
      }
      await refresh();
    } catch (e) {
      if (hasHTTPStatus(e, 409)) {
        onError?.("该素材已被片段引用，无法清理");
      } else {
        onError?.(formatError(
          "清理响应未收到",
          "请查看刷新后的素材列表和清理结果。",
          e,
        ));
      }
      await refresh();
    } finally {
      orphanDeletingRef.current = false;
      if (mountedRef.current) setDeleting(false);
    }
  }, [online, confirming, projectId, refresh, onError, onSuccess]);

  // v5.11: 一键 LRU 清理 - 预估弹窗两步流程
  // 第一步：点击「一键清理」→ 拉取最新 details → 计算预估释放大小 → 显示弹窗
  // 第二步：用户在弹窗中点击「确认清理」→ 调用 cleanupStorage → 关闭弹窗
  // cleanupRunningRef 防双击守卫（与 ExportPage exportingRef 模式一致）
  // v5.12.1 P1-fe-1 修复：跨弹窗守卫——转移进行中时禁止打开清理弹窗，反之亦然
  const handleCleanupClick = useCallback(async () => {
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    // v5.12.2 P1-9 修复：双击竞态守卫（async await 期间现有守卫不生效）
    if (cleanupFetchingRef.current) return;
    // 防双击守卫：弹窗已显示或清理进行中时忽略后续点击
    if (cleanupRunningRef.current || cleanupEstimate || cleanupRunning) return;
    // v5.12.2 P1-1 修复：跨弹窗互斥渲染——转移弹窗已打开时禁止打开清理弹窗
    if (transferDialog) {
      onError?.("请先关闭转移弹窗后再清理");
      return;
    }
    // P1-fe-1: 转移进行中时禁止打开清理弹窗（避免 cleanup 误删转移中文件）
    if (transferRunningRef.current || transferRunning) {
      onError?.("转移进行中，请等待完成后再清理");
      return;
    }
    cleanupFetchingRef.current = true;
    try {
      // 拉取最新 details（避免使用陈旧 state 中的 details，确保预估准确）
      const d = await getStorageDetails();
      if (!mountedRef.current) return;
      setDetails(d);
      // 计算可清理分类（与后端 cleanup.go Run() 优先级一致）：
      // 1. export > 30 天（normal 模式）/ export 全部（emergency 模式）
      // 2. frames + file_frames + waveform + strip + proxy（全部可重新生成）
      // 清理时由服务端再核对已超过 24 小时的未完成上传。
      const isEmergency = d.emergency === true;
      const cleanupCats: StorageCategory[] = ["frames", "file_frames", "waveform", "strip", "proxy"];
      const categories: { cat: StorageCategory; bytes: number; note?: string }[] = [];
      let totalBytes = 0;
      // export 类别：normal 模式仅显示并标注「仅清理 > 30 天」，emergency 模式全部计入
      const exportBytes = d.by_category?.export ?? 0;
      if (exportBytes > 0) {
        if (isEmergency) {
          categories.push({ cat: "export", bytes: exportBytes });
          totalBytes += exportBytes;
        } else {
          // normal 模式：显示但仅标注，不计入 totalBytes（后端未返回 > 30 天细分）
          categories.push({ cat: "export", bytes: exportBytes, note: "仅考虑 30 天前的无引用成片" });
        }
      }
      for (const cat of cleanupCats) {
        const bytes = d.by_category?.[cat] ?? 0;
        if (bytes > 0) {
          categories.push({ cat, bytes });
          totalBytes += bytes;
        }
      }
      if (mountedRef.current) {
        setCleanupEstimate({ categories, totalBytes, emergency: isEmergency });
      }
    } catch {
      if (mountedRef.current) onError?.("加载清理预估失败");
    } finally {
      cleanupFetchingRef.current = false;
    }
  }, [online, cleanupEstimate, cleanupRunning, transferDialog, transferRunning, onError]);

  // 第二步：用户确认清理 → 调用 cleanupStorage
  // v5.12.2 P0-1 修复：跨弹窗守卫对称——handleConfirmCleanup 也要校验 transferRunningRef
  // （原仅 handleConfirmTransfer 校验 cleanupRunningRef，不对称导致 cleanup 与 transfer 可并发执行）
  const handleConfirmCleanup = useCallback(async () => {
    // v5.12.2 P1-6 修复：离线守卫（与 handleCleanupClick 对齐）
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    // 防双击守卫：清理进行中时忽略后续点击
    if (cleanupRunningRef.current) return;
    // P0-1 对称守卫：转移进行中时禁止清理（与 handleConfirmTransfer L307 校验 cleanupRunningRef 对称）
    if (transferRunningRef.current || transferRunning) {
      onError?.("转移进行中，请等待完成后再清理");
      return;
    }
    cleanupRunningRef.current = true;
    if (mountedRef.current) {
      setCleanupRunning(true);
      setCleanupEstimate(null);
    }
    try {
      const result = await cleanupStorage();
      if (!mountedRef.current) return;
      if (result.skipped && !result.upload_staging_deferred) {
        onError?.("无需清理：当前未达到清理条件");
      } else {
        // 清理完成后刷新详情
        await refresh();
        if (!mountedRef.current) return;
        const deleted = result.deleted_files ?? 0;
        const protectedCount = result.protected_files ?? 0;
        const pending = result.pending_files ?? 0;
        const failed = result.failed_files ?? 0;
        const parts: string[] = [];
        if (deleted > 0) parts.push(`已清理 ${deleted} 个文件，释放 ${fmtSize(result.freed_bytes ?? 0)}`);
        if (protectedCount > 0) parts.push(`${protectedCount} 个受保护文件已保留`);
        if (pending > 0) parts.push(`${pending} 个文件待恢复`);
        if (failed > 0) parts.push(`${failed} 个文件清理失败`);
        if (result.upload_staging_deferred) parts.push("上传暂存暂缓清理，请在上传结束后重试");
        const headline = pending > 0 || failed > 0 || result.upload_staging_deferred ? "清理未完成" : "清理完成";
        onSuccess?.(parts.length ? `${headline}：${parts.join("，")}` : "清理完成：无文件需要删除");
      }
    } catch (e) {
      await refresh();
      if (!mountedRef.current) return;
      if (e instanceof ApiError && e.code === "cleanup_not_configured") {
        onSuccess?.("当前没有过期的未完成上传。");
      } else {
        onError?.(formatError("清理结果待核对", "请查看刷新后的存储信息。", e));
      }
    } finally {
      cleanupRunningRef.current = false;
      if (mountedRef.current) setCleanupRunning(false);
    }
  }, [online, transferRunning, refresh, onError, onSuccess]);

  // 取消清理：关闭弹窗
  const handleCancelCleanup = useCallback(() => {
    if (cleanupRunningRef.current) return; // 清理进行中不允许取消
    if (mountedRef.current) setCleanupEstimate(null);
  }, []);

  // v5.12 P-06: 转移到 HDD - 打开弹窗
  // 点击「转移到 HDD」→ 显示弹窗（默认选中 proxy + 输入框为空）
  // transferRunningRef 防双击守卫
  // v5.12.1 P1-fe-1 修复：跨弹窗守卫——清理进行中时禁止打开转移弹窗，反之亦然
  const handleTransferClick = useCallback(() => {
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    if (transferRunningRef.current || transferDialog || transferRunning) return;
    // v5.12.2 P1-1 修复：跨弹窗互斥渲染——清理弹窗已打开时禁止打开转移弹窗
    if (cleanupEstimate) {
      onError?.("请先关闭清理弹窗后再转移");
      return;
    }
    // P1-fe-1: 清理进行中时禁止打开转移弹窗（避免转移误删清理中文件）
    if (cleanupRunningRef.current || cleanupRunning) {
      onError?.("清理进行中，请等待完成后再转移");
      return;
    }
    if (mountedRef.current) {
      setTransferDialog({ targetDir: "", selectedCats: ["proxy"] });
    }
  }, [online, transferDialog, transferRunning, cleanupEstimate, cleanupRunning, onError]);

  // 切换分类选择（多选）
  const handleToggleTransferCat = useCallback((cat: StorageTransferCategory) => {
    setTransferDialog((prev) => {
      if (!prev) return prev;
      const has = prev.selectedCats.includes(cat);
      return {
        ...prev,
        selectedCats: has ? prev.selectedCats.filter((c) => c !== cat) : [...prev.selectedCats, cat],
      };
    });
  }, []);

  // 更新 target_dir 输入
  const handleTransferTargetChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    const val = e.target.value;
    setTransferDialog((prev) => prev ? { ...prev, targetDir: val } : prev);
  }, []);

  // 确认转移：逐个分类调用 transferStorage，汇总结果
  // 校验：target_dir 必须非空 + 至少选择一个分类
  // v5.12.1 P1-fe-2 修复：部分失败时合并显示成功+失败信息，避免失败被吞掉
  // v5.12.1 P1-fe-1 修复：执行前再次校验 cleanup 未在进行（防双击窗口期间 cleanup 被触发）
  const handleConfirmTransfer = useCallback(async () => {
    if (!transferDialog) return;
    if (transferRunningRef.current) return;
    // v5.12.2 P1-6 修复：离线守卫（与 handleTransferClick 对齐）
    if (!online) {
      onError?.("离线模式：只读");
      return;
    }
    // P1-fe-1: 双重校验——防点击后到执行前 cleanup 被触发
    if (cleanupRunningRef.current || cleanupRunning) {
      onError?.("清理进行中，请等待完成后再转移");
      return;
    }
    const { targetDir, selectedCats } = transferDialog;
    const trimmed = targetDir.trim();
    if (!trimmed) {
      onError?.("请填写目标目录");
      return;
    }
    // v5.12.2 P1-5 修复：target_dir 客户端校验——必须绝对路径 + 禁止路径穿越
    // 后端已有 ExternalStorageDirs 白名单校验，前端先短路避免无谓请求
    const isAbsolute = trimmed.startsWith("/") || /^[A-Za-z]:[\\/]/.test(trimmed);
    if (!isAbsolute) {
      onError?.("目标目录必须是绝对路径（如 /mnt/hdd/cache 或 D:\\cache）");
      return;
    }
    if (/\.\.[\\/]/.test(trimmed)) {
      onError?.("目标目录不允许包含 .. 路径穿越");
      return;
    }
    if (selectedCats.length === 0) {
      onError?.("请至少选择一个分类");
      return;
    }
    const id = Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, "0")).join("");
    const operation = { id, cancelRequested: false, settled: false };
    transferOperationRef.current = operation;
    transferRunningRef.current = true;
    if (mountedRef.current) {
      setTransferRunning(true);
      setTransferDialog(null);
    }
    let totalFiles = 0;
    let totalBytes = 0;
    let totalUpdated = 0;
    let totalFailed = 0;
    let dbError = false;
    const failedCats: string[] = [];
    // v5.13 P3-2: 跟踪本次转移成功的分类列表，用于历史记录 category 字段
    // 转移失败（无成功分类）→ 不追加到历史；至少一个分类成功才追加
    const successCats: string[] = [];
    try {
      let recoveryPending = false;
      let canceled = false;
      let stoppedBeforeNextCategory = false;
      for (const cat of selectedCats) {
        if (transferOperationRef.current !== operation || !mountedRef.current) return;
        if (operation.cancelRequested) {
          stoppedBeforeNextCategory = true;
          break;
        }
        try {
          const result = await transferStorage(cat, trimmed, operation.id);
          if (transferOperationRef.current !== operation || !mountedRef.current) return;
          canceled = result.canceled === true || result.status === "canceled";
          recoveryPending = result.recovery_pending === true || result.status === "recovery_pending";
          dbError = result.db_update_error === true;
          const transferred = result.transferred_files ?? 0;
          totalFiles += transferred;
          totalBytes += result.freed_bytes ?? result.transferred_bytes ?? 0;
          totalUpdated += result.updated_sources ?? 0;
          // 兼容旧响应及无法读取的 JSON 错误列表，且不展示服务端返回的文件名。
          const failedFiles = Array.isArray(result.failed_files) ? result.failed_files.length : 0;
          const truncated = result.failed_files_truncated ?? 0;
          totalFailed += failedFiles + truncated;
          if (failedFiles + truncated > 0) {
            const truncatedSuffix = truncated > 0 ? `（已截断 ${truncated} 条）` : "";
            failedCats.push(`${cat}: ${failedFiles} 个失败${truncatedSuffix}`);
          } else if (result.status === "partial") {
            failedCats.push(`${cat} 部分资产转移失败`);
          }
          if (transferred > 0 || (!canceled && !recoveryPending && !dbError && failedFiles + truncated === 0 && result.status !== "partial")) {
            successCats.push(cat);
          }
          if (canceled || recoveryPending || dbError) break;
        } catch (e) {
          failedCats.push(formatError(
            `${cat} 转移失败`,
            "建议：检查目标目录和磁盘空间后重试。",
            e,
          ));
          break;
        }
      }
      if (!mountedRef.current || transferOperationRef.current !== operation) return;
      // 分类请求结束后只刷新详情，期间不再接受取消。
      operation.settled = true;
      setTransferRunning(false);
      await refresh();
      if (transferOperationRef.current !== operation || !mountedRef.current) return;
      const successParts: string[] = [];
      if (totalFiles > 0) {
        successParts.push(`已转移 ${totalFiles} 个文件，释放 ${fmtSize(totalBytes)} 空间`);
        if (totalUpdated > 0) {
          successParts.push(`DB 更新 ${totalUpdated} 条`);
        }
      }
      if (successParts.length > 0) {
        onSuccess?.(successParts.join("；"));
      }

      const failureParts: string[] = [];
      if (dbError) {
        failureParts.push("部分数据库路径更新失败");
      }
      if (failedCats.length > 0) {
        failureParts.push(failedCats.join("；"));
      }
      if (canceled || stoppedBeforeNextCategory) {
        failureParts.push(stoppedBeforeNextCategory
          ? "转移已取消，已完成资产保留，后续分类未启动"
          : "转移已取消，已完成资产保留");
      }
      if (recoveryPending) {
        failureParts.push("转移需要恢复。请保留现有文件，重启服务后刷新存储信息，若仍提示恢复请联系维护者");
      }
      if (failureParts.length > 0) {
        const failure = failureParts.join("；");
        onError?.(dbError || failedCats.length > 0
          ? formatError("转移失败", recoveryPending ? failure : `${failure}。建议：检查目标目录、磁盘空间和存储信息后重试。`)
          : failure);
      } else if (successParts.length === 0) {
        onError?.("无可转移文件");
      }
      // v5.13 P3-2: 转移成功后追加到历史记录（仅当至少一个分类成功时）
      // 失败的转移（API 全部抛异常或全部失败）不追加历史
      if (successCats.length > 0 && mountedRef.current) {
        const entry: TransferHistoryEntry = {
          timestamp: Date.now(),
          category: successCats.join("+"),
          targetDir: trimmed,
          transferred: totalFiles,
          failed: totalFailed,
          dbError,
        };
        // LRU 策略：新记录插入队首，超 STORAGE_HISTORY_MAX 时丢弃最旧
        const newHistory = [entry, ...transferHistory].slice(0, STORAGE_HISTORY_MAX);
        setTransferHistory(newHistory);
        saveTransferHistory(storageHistoryKey, newHistory);
      }
    } catch (e) {
      if (transferOperationRef.current !== operation || !mountedRef.current) return;
      // v5.12.2 P2-2 修复：外层 catch 防御 refresh 等异常冒泡到 React 错误边界
      onError?.(formatError(
        "转移失败",
        "存储转移未完成。建议：刷新存储信息后重试。",
        e,
      ));
    } finally {
      if (transferOperationRef.current === operation) {
        transferOperationRef.current = null;
        transferRunningRef.current = false;
        transferCancelRef.current = false;
        if (mountedRef.current) {
          setTransferRunning(false);
          setTransferCanceling(false);
        }
      }
    }
  }, [online, transferDialog, cleanupRunning, refresh, onError, onSuccess, transferHistory, storageHistoryKey, saveTransferHistory]);

  // 取消转移：关闭弹窗（仅在弹窗打开且未开始转移时可用）
  const handleCancelTransfer = useCallback(() => {
    if (transferRunningRef.current) return; // 转移进行中不允许取消（仅可走 handleCancelRunningTransfer）
    if (mountedRef.current) setTransferDialog(null);
  }, []);

  // v5.13 P2-5: 取消进行中的转移任务（用户主动中止长耗时转移）
  // 向服务端发送操作 ID，停止同一次操作的后续分类。
  // 取消信号发送后 transferStorage 的 await 仍需等待后端响应（可能耗数秒），
  // 此期间按钮显示「取消中…」禁用状态，避免重复发送 cancel 请求。
  // transferCancelRef 防双击守卫（与 exportingRef 模式一致）。
  const handleCancelRunningTransfer = useCallback(async () => {
    // 防双击：cancel 请求进行中时忽略后续点击
    if (transferCancelRef.current) return;
    if (!transferRunningRef.current) return; // 无转移进行中，不应显示按钮
    const operation = transferOperationRef.current;
    if (!operation || operation.settled) return;
    operation.cancelRequested = true;
    transferCancelRef.current = true;
    if (mountedRef.current) setTransferCanceling(true);
    try {
      await cancelTransferStorage(operation.id);
      if (transferOperationRef.current !== operation || operation.settled) return;
      // 成功提示用户取消信号已发送，等待转移响应返回后 toast 会更新最终结果
      if (mountedRef.current) {
        onSuccess?.("已发送取消信号，等待转移中止...");
      }
    } catch (e) {
      if (transferOperationRef.current !== operation || operation.settled || !mountedRef.current) return;
      // 409 表示无转移进行中（可能刚结束），其他错误使用稳定脱敏文案。
      if (hasHTTPStatus(e, 409)) {
        // 转移刚结束，无需提示错误
      } else {
        onError?.(formatError(
          "取消转移失败",
          "取消请求未完成。建议：等待当前转移结束后刷新存储信息。",
          e,
        ));
      }
    } finally {
      if (transferOperationRef.current === operation || transferOperationRef.current === null) {
        transferCancelRef.current = false;
        if (mountedRef.current) setTransferCanceling(false);
      }
    }
  }, [onError, onSuccess]);

  // v5.10: 配额进度条计算
  const quotaBytes = details?.storage_quota_bytes ?? 0;
  const usedBytes = details?.total_bytes ?? 0;
  const freeBytes = details?.free_bytes ?? 0;
  const emergency = details?.emergency === true;
  // 配额使用率：优先使用后端返回的 quota_usage_ratio（更准确，避免前端除零）
  const quotaRatio = quotaBytes > 0 ? (details?.quota_usage_ratio ?? usedBytes / quotaBytes) : 0;
  // 剩余空间告警：low=true 或 emergency=true
  const spaceWarning = low || emergency;

  // 分类列表（仅显示有占用的分类）
  const categoryList = details
    ? CATEGORY_ORDER
        .filter((cat) => (details.by_category?.[cat] ?? 0) > 0)
        .map((cat) => ({
          cat,
          bytes: details.by_category?.[cat] ?? 0,
          count: details.count_by_category?.[cat] ?? 0,
        }))
    : [];

  return (
    <div style={{ padding: "8px 4px", fontSize: 12 }}>
      <div style={{ display: "flex", alignItems: "center", gap: 8, marginBottom: 8 }}>
        <button
          onClick={refresh}
          disabled={loading}
          aria-label="刷新存储信息"
          style={{ padding: "4px 8px", minHeight: "var(--toolbar-min-h)", fontSize: 11, borderRadius: 4, border: "1px solid var(--color-border-2)", background: "var(--color-border)", color: "var(--color-text)", cursor: loading ? "wait" : "pointer" }}
        >
          {loading ? "刷新中…" : "刷新"}
        </button>
        <span style={{ color: spaceWarning ? "var(--color-viz-warning-text)" : "var(--color-viz-fallback)" }}>
          磁盘剩余 {fmtPct(freeRatio)}{spaceWarning ? "（不足）" : ""}
        </span>
      </div>

      {(details?.transfer_recovery_pending ?? 0) > 0 && (
        <div role="alert" data-testid="transfer-recovery-warning">
          部分转移需要恢复。请保留现有文件，重启服务后刷新存储信息，若提示仍在，请联系维护者。
        </div>
      )}

      {/* v5.10: 紧急空间告警 */}
      {emergency && (
        <div style={{ padding: "6px 8px", marginBottom: 8, background: "#3a1515", border: "1px solid #c4452b", borderRadius: 4, color: "var(--color-viz-warning-text)" }}>
          剩余空间不足，已触发紧急清理模式。请释放磁盘空间或联系管理员调整 min_free_gb 配置。
        </div>
      )}

      {/* v5.10: 配额进度条（仅配额启用时显示） */}
      {quotaBytes > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div style={{ display: "flex", justifyContent: "space-between", color: "#aaa", marginBottom: 4 }}>
            <span>存储配额使用</span>
            <span>{fmtSize(usedBytes)} / {fmtSize(quotaBytes)}（{fmtPct(quotaRatio)}）</span>
          </div>
          <div style={{ height: 8, background: "var(--color-surface-2)", borderRadius: 4, overflow: "hidden", border: "1px solid var(--color-border)" }}>
            <div
              style={{
                width: `${Math.min(100, quotaRatio * 100).toFixed(1)}%`,
                height: "100%",
                background: quotaRatio > 0.9 ? "#c4452b" : quotaRatio > 0.7 ? "#d4a017" : "#4a8c4a",
                transition: "width 0.3s ease",
              }}
            />
          </div>
          <div style={{ display: "flex", justifyContent: "space-between", color: "#666", fontSize: 11, marginTop: 2 }}>
            <span>剩余 {fmtSize(Math.max(0, quotaBytes - usedBytes))}</span>
            <span>磁盘空闲 {fmtSize(freeBytes)}</span>
          </div>
        </div>
      )}

      {/* v5.11: 一键清理按钮（点击后显示预估弹窗，确认后才执行清理） */}
      <div style={{ marginBottom: 12 }}>
        <button
          onClick={handleCleanupClick}
          disabled={!online || cleanupRunning || loading || !!cleanupEstimate}
          aria-label="一键清理（点击查看预估释放空间）"
          style={{
            padding: "6px 12px",
            minHeight: "var(--toolbar-min-h)",
            fontSize: 12,
            borderRadius: 4,
            border: "1px solid var(--color-border-2)",
            background: "#3a3a3a",
            color: "var(--color-text)",
            cursor: !online || cleanupRunning || cleanupEstimate ? "not-allowed" : "pointer",
            width: "100%",
          }}
        >
          {cleanupRunning ? "清理中…" : "一键清理（LRU）"}
        </button>
        <div style={{ color: "#666", fontSize: 11, marginTop: 4 }}>
          确认后检查过期上传暂存，并按设置清理无引用的成片和缓存。
        </div>
      </div>

      {/* v5.12 P-06: 转移到 HDD 按钮 */}
      <div style={{ marginBottom: 12 }}>
        <button
          onClick={handleTransferClick}
          disabled={!online || transferRunning || loading || !!transferDialog}
          aria-label="转移到 HDD（手动转移 proxy/缓存到 HDD 释放 SSD 空间）"
          data-testid="transfer-button"
          style={{
            padding: "6px 12px",
            minHeight: "var(--toolbar-min-h)",
            fontSize: 12,
            borderRadius: 4,
            border: "1px solid var(--color-border-2)",
            background: "#3a3a3a",
            color: "var(--color-text)",
            cursor: !online || transferRunning || transferDialog ? "not-allowed" : "pointer",
            width: "100%",
          }}
        >
          {transferRunning ? "转移中…" : "转移到 HDD"}
        </button>
        <div style={{ color: "#666", fontSize: 11, marginTop: 4 }}>
          手动转移 proxy/strip/waveform/frames 到 HDD（保留文件，DB 路径自动更新）
        </div>
        {/* v5.13 P2-5: 转移进行中显示「取消转移」按钮，用户主动中止长耗时转移 */}
        {transferRunning && (
          <button
            onClick={handleCancelRunningTransfer}
            disabled={transferCanceling}
            aria-label="取消转移中（已转移文件保留，剩余文件保持原位置）"
            data-testid="transfer-cancel-running-button"
            style={{
              marginTop: 6,
              padding: "6px 12px",
              minHeight: "var(--toolbar-min-h)",
              fontSize: 12,
              borderRadius: 4,
              border: "1px solid #b00020",
              background: transferCanceling ? "#555" : "#5a1a1a",
              color: "var(--color-text)",
              cursor: transferCanceling ? "not-allowed" : "pointer",
              width: "100%",
            }}
          >
            {transferCanceling ? "取消中…" : "取消转移"}
          </button>
        )}
      </div>

      {/* v5.13 P3-2: 转移历史本地缓存（折叠面板，默认折叠） */}
      {transferHistory.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <button
            type="button"
            onClick={() => setHistoryExpanded(!historyExpanded)}
            aria-expanded={historyExpanded}
            aria-label="展开/折叠最近转移历史"
            data-testid="transfer-history-toggle"
            style={{
              padding: "4px 10px",
              minHeight: "var(--toolbar-min-h)",
              fontSize: 11,
              borderRadius: 4,
              border: "1px solid var(--color-border-2)",
              background: "#2a2a2a",
              color: "#bbb",
              cursor: "pointer",
              width: "100%",
              textAlign: "left",
            }}
          >
            {historyExpanded ? "▼" : "▶"} 最近转移（{transferHistory.length} 条）
          </button>
          {historyExpanded && (
            <div
              data-testid="transfer-history-panel"
              style={{
                marginTop: 4,
                padding: 8,
                background: "#1a1a1a",
                border: "1px solid var(--color-border)",
                borderRadius: 4,
                fontSize: 11,
                color: "#aaa",
                maxHeight: 200,
                overflowY: "auto",
              }}
            >
              {transferHistory.map((entry, idx) => {
                const date = new Date(entry.timestamp);
                const timeStr = date.toLocaleString("zh-CN", { hour12: false });
                const dbErrorTag = entry.dbError ? " ⚠DB错误" : "";
                const failedTag = entry.failed > 0 ? ` 失败${entry.failed}` : "";
                return (
                  <div
                    key={`${entry.timestamp}-${idx}`}
                    data-testid={`transfer-history-item-${idx}`}
                    style={{
                      padding: "3px 0",
                      borderBottom: idx < transferHistory.length - 1 ? "1px solid #2a2a2a" : "none",
                    }}
                  >
                    <span style={{ color: "#888" }}>{timeStr}</span>{" "}
                    <span style={{ color: "#4a8c4a" }}>{entry.category}</span>{" "}
                    <span style={{ color: "#ddd" }}>→ {entry.transferred} 个</span>
                    {failedTag && <span style={{ color: "#d4a017" }}>{failedTag}</span>}
                    {dbErrorTag && <span style={{ color: "#b00020" }}>{dbErrorTag}</span>}
                    <div style={{ color: "#666", fontSize: 10, marginTop: 2, wordBreak: "break-all" }}>
                      {entry.targetDir}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* v5.12 P-06: 转移到 HDD 弹窗 */}
      {transferDialog && (
        <div
          ref={transferDialogRef}
          tabIndex={-1}
          role="dialog"
          aria-modal="true"
          aria-labelledby="transfer-dialog-title"
          data-testid="transfer-dialog"
          style={{
            marginTop: 8,
            marginBottom: 12,
            padding: 10,
            background: "#2a2a2a",
            border: "1px solid #4a8c4a",
            borderRadius: 8,
            fontSize: 12,
            outline: "none",
          }}
        >
          <div id="transfer-dialog-title" style={{ color: "#4a8c4a", fontWeight: "bold", marginBottom: 6 }}>
            转移到 HDD
          </div>
          <div style={{ color: "#ddd", marginBottom: 8 }}>
            选择目标目录（绝对路径，必须在 data_dir 之外）与要转移的分类：
          </div>
          <div style={{ marginBottom: 8 }}>
            <label style={{ display: "block", color: "#aaa", marginBottom: 4 }}>目标目录</label>
            <input
              type="text"
              value={transferDialog.targetDir}
              onChange={handleTransferTargetChange}
              placeholder="/mnt/hdd/video_editor_cache"
              aria-label="目标目录（绝对路径）"
              data-testid="transfer-target-input"
              autoFocus
              spellCheck={false}
              autoComplete="off"
              maxLength={4096}
              style={{
                width: "100%",
                padding: "6px 8px",
                fontSize: 12,
                background: "#1a1a1a",
                color: "var(--color-text)",
                border: "1px solid var(--color-border-2)",
                borderRadius: 4,
                boxSizing: "border-box",
              }}
            />
          </div>
          <div style={{ marginBottom: 8 }}>
            <label style={{ display: "block", color: "#aaa", marginBottom: 4 }}>选择分类（可多选）</label>
            {(["proxy", "strip", "waveform", "frames"] as StorageTransferCategory[]).map((cat) => {
              const checked = transferDialog.selectedCats.includes(cat);
              return (
                <label
                  key={cat}
                  data-testid={`transfer-cat-${cat}`}
                  style={{ display: "flex", alignItems: "center", gap: 6, padding: "3px 0", cursor: "pointer" }}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => handleToggleTransferCat(cat)}
                    aria-label={`分类 ${CATEGORY_LABELS[cat]}`}
                  />
                  <span style={{ color: "#ddd" }}>{CATEGORY_LABELS[cat]}</span>
                  <span style={{ color: "#666", fontSize: 11 }}>
                    {fmtSize(details?.by_category?.[cat] ?? 0)}
                  </span>
                </label>
              );
            })}
          </div>
          <div style={{ display: "flex", gap: 8 }}>
            <button
              type="button"
              onClick={handleConfirmTransfer}
              disabled={!online || transferRunning || !transferDialog.targetDir.trim() || transferDialog.selectedCats.length === 0}
              aria-label="确认转移"
              data-testid="transfer-confirm"
              style={{
                minHeight: "var(--toolbar-min-h)",
                fontSize: 13,
                padding: "6px 14px",
                background: transferRunning ? "#555" : "#4a8c4a",
                color: "#1a1a1a",
                border: "none",
                borderRadius: 4,
                cursor: transferRunning ? "not-allowed" : "pointer",
                fontWeight: 600,
              }}
            >
              {transferRunning ? "转移中…" : "确认转移"}
            </button>
            <button
              type="button"
              onClick={handleCancelTransfer}
              disabled={transferRunning}
              aria-label="取消转移"
              style={{
                minHeight: "var(--toolbar-min-h)",
                fontSize: 13,
                padding: "6px 14px",
                background: "var(--color-border-2)",
                color: "#ddd",
                border: "none",
                borderRadius: 4,
                cursor: transferRunning ? "not-allowed" : "pointer",
              }}
            >
              取消
            </button>
          </div>
        </div>
      )}

      {/* v5.11: 清理预估弹窗（role="dialog" aria-modal="true" aria-labelledby + Esc 关闭） */}
      {cleanupEstimate && (
        <div
          ref={cleanupDialogRef}
          tabIndex={-1}
          role="dialog"
          aria-modal="true"
          aria-labelledby="cleanup-estimate-title"
          data-testid="cleanup-estimate-dialog"
          style={{
            marginTop: 8,
            marginBottom: 12,
            padding: 10,
            background: "#2a2a2a",
            border: "1px solid #d4a017",
            borderRadius: 8,
            fontSize: 12,
            outline: "none",
          }}
        >
          <div id="cleanup-estimate-title" style={{ color: "#d4a017", fontWeight: "bold", marginBottom: 6 }}>
            ⚠ 清理预估
          </div>
          <div style={{ color: "#ddd", marginBottom: 8 }}>
            清理候选上限 <b style={{ color: "#ffb74d" }}>{fmtSize(cleanupEstimate.totalBytes)}</b>
            {cleanupEstimate.emergency && (
              <span style={{ color: "var(--color-viz-warning-text)", marginLeft: 6 }}>（紧急模式：也考虑最近的无引用成片）</span>
            )}
            。清理时也会检查超过 24 小时的未完成上传。仍有引用的文件受保护。实际永久清理的文件无法恢复。
          </div>
          {cleanupEstimate.categories.length === 0 ? (
            <div style={{ color: "#888", marginBottom: 8 }}>当前没有可预估的成片或缓存</div>
          ) : (
            <div style={{ marginBottom: 8 }}>
              {cleanupEstimate.categories.map(({ cat, bytes, note }) => (
                <div key={cat} style={{ display: "flex", justifyContent: "space-between", padding: "3px 0", borderBottom: "1px solid #222" }}>
                  <span style={{ color: "#ddd" }}>
                    {CATEGORY_LABELS[cat]}
                    {note && <span style={{ color: "#888", marginLeft: 6, fontSize: 11 }}>（{note}）</span>}
                  </span>
                  <span style={{ color: "#888" }}>{fmtSize(bytes)}</span>
                </div>
              ))}
            </div>
          )}
          <div style={{ display: "flex", gap: 8 }}>
            <button
              type="button"
              onClick={handleConfirmCleanup}
              disabled={!online || cleanupRunning}
              aria-label="确认执行清理"
              style={{
                minHeight: "var(--toolbar-min-h)",
                fontSize: 13,
                padding: "6px 14px",
                background: cleanupRunning ? "#555" : "#d4a017",
                color: "#1a1a1a",
                border: "none",
                borderRadius: 4,
                cursor: cleanupRunning ? "not-allowed" : "pointer",
                fontWeight: 600,
              }}
            >
              {cleanupRunning ? "清理中…" : "确认清理"}
            </button>
            <button
              type="button"
              onClick={handleCancelCleanup}
              disabled={cleanupRunning}
              aria-label="取消清理"
              style={{
                minHeight: "var(--toolbar-min-h)",
                fontSize: 13,
                padding: "6px 14px",
                background: "var(--color-border-2)",
                color: "#ddd",
                border: "none",
                borderRadius: 4,
                cursor: cleanupRunning ? "not-allowed" : "pointer",
              }}
            >
              取消
            </button>
          </div>
        </div>
      )}

      {/* v5.10: 分类占用列表 */}
      {details && categoryList.length > 0 && (
        <div style={{ marginBottom: 12 }}>
          <div style={{ color: "#aaa", marginBottom: 4 }}>分类占用详情</div>
          {categoryList.map(({ cat, bytes, count }) => (
            <div key={cat} style={{ display: "flex", justifyContent: "space-between", padding: "3px 0", borderBottom: "1px solid #222" }}>
              <span style={{ color: "#ddd" }}>{CATEGORY_LABELS[cat]}</span>
              <span style={{ color: "#888" }}>
                {fmtSize(bytes)} <span style={{ color: "#555" }}>· {count} 个</span>
              </span>
            </div>
          ))}
          <div style={{ display: "flex", justifyContent: "space-between", padding: "4px 0", fontWeight: 600, borderTop: "1px solid var(--color-border-2)", marginTop: 2 }}>
            <span style={{ color: "var(--color-text)" }}>合计</span>
            <span style={{ color: "var(--color-text)" }}>{fmtSize(usedBytes)}</span>
          </div>
        </div>
      )}

      {orphanCleanup.length > 0 && (
        <ul aria-label="素材清理结果" aria-live="polite">
          {orphanCleanup.map((item) => <li key={item.source_id}>#{item.source_id} {ORPHAN_OUTCOME[item.outcome]}</li>)}
        </ul>
      )}
      {orphans.length > 0 ? (
        <div>
          <div style={{ color: "#aaa", marginBottom: 4 }}>
            孤儿素材（无片段引用，可清理释放空间）：{orphans.length} 个
          </div>
          {orphans.map((o) => (
            <div key={o.id} style={{ display: "flex", alignItems: "center", gap: 6, padding: "4px 0", borderBottom: "1px solid #222" }}>
              <div style={{ flex: 1, minWidth: 0, overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>
                <div style={{ color: "#ddd" }}>{sourceDisplayName(o)}</div>
                <div style={{ color: "#777", fontSize: 11 }}>
                  {fmtSize(o.size)}
                  {o.duration_sec ? ` · ${o.duration_sec.toFixed(1)}s` : ""}
                  {o.codec ? ` · ${o.codec}` : ""}
                  {o.width && o.height ? ` · ${o.width}×${o.height}` : ""}
                </div>
              </div>
              <button
                onClick={() => handleDelete(o)}
                disabled={deleting}
                aria-label={confirming?.id === o.id ? "再次点击确认清理" : "清理孤儿素材"}
                title={confirming?.id === o.id ? "确认后按引用保护规则永久清理，编辑历史无法恢复物理文件" : undefined}
                style={{
                  padding: "4px 8px",
                  minHeight: "var(--toolbar-min-h)",
                  fontSize: 11,
                  borderRadius: 4,
                  border: "1px solid var(--color-border-2)",
                  background: confirming?.id === o.id ? "#c4452b" : "var(--color-border)",
                  color: "var(--color-text)",
                  cursor: deleting ? "wait" : "pointer",
                  flexShrink: 0,
                }}
              >
                {confirming?.id === o.id ? "确认清理" : "清理"}
              </button>
              {confirming?.id === o.id && (
                <>
                  <span role="status">实际永久删除的文件及对应记录不可撤销。</span>
                  <button type="button" onClick={() => setConfirming(null)}>取消</button>
                </>
              )}
            </div>
          ))}
        </div>
      ) : (
        <div style={{ color: "#666" }}>{loading ? "加载中…" : "无孤儿素材"}</div>
      )}
    </div>
  );
});
