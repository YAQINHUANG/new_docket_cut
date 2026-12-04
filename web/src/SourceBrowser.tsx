import { useEffect, useRef, useState, memo, useMemo } from "react";
import { browse, probeFile, uploadSource, fileFrameURL, mediaRoots } from "./api";
import type { BrowseEntry, MediaRoot } from "./api";
import { SourcePreviewModal } from "./SourcePreviewModal";
import { fmtDuration, fmtDims } from "./mediaFmt";
import { isNativePlatform, pickVideoFromGallery } from "./native";
import { formatError } from "./utils/formatError";

const MAX_UPLOAD_SIZE = 2 * 1024 ** 3;
const uploadExtensions = ".mp4,.mov,.mkv,.avi,.webm,.m4v,.3gp";
const uploadFormats = new Set(uploadExtensions.split(","));

function supportsUpload(file: File): boolean {
  return uploadFormats.has(file.name.slice(file.name.lastIndexOf(".")).toLowerCase()) &&
    (!file.type || file.type === "application/octet-stream" || file.type.startsWith("video/"));
}

type FileMeta = {
  codec?: string;
  width?: number;
  height?: number;
  rotation?: number;
  fps?: number;
  duration_sec?: number;
  bitrate?: number;
  has_audio?: boolean;
};

export const SourceBrowser = memo(function SourceBrowser({ basePath, onImport, projectId, onUploadComplete, onError, online = true }: { basePath?: string; onImport: (paths: string[]) => void; projectId: number; onUploadComplete?: () => void; onError?: (msg: string) => void; online?: boolean }) {
  const [entries, setEntries] = useState<BrowseEntry[]>([]);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  // basePath 可选：未提供时由 mediaRoots 第一个根目录填充（避免硬编码 /app/media 在 Windows 等环境失效）
  const [currentPath, setCurrentPath] = useState(basePath ?? "");
  const [roots, setRoots] = useState<MediaRoot[]>([]);
  const [showRoots, setShowRoots] = useState(false);
  // 预览未导入文件：点击 ▶ 按钮后用 path 模式弹窗播放
  const [previewPath, setPreviewPath] = useState<string | null>(null);
  // 上传状态 (L-12)
  const [uploading, setUploading] = useState(false);
  // P1-FE-3 (v5.9): uploadingRef 同步守卫，与 ExportPage exportingRef 模式一致
  // 防止 picking 期间通过"上传文件"按钮触发并发上传（P1-FE-1 disabled 是第一道防线，ref 是第二道）
  const uploadingRef = useRef(false);
  const [uploadPct, setUploadPct] = useState(0);
  // P2-CORR-3: 相册选择期间禁用按钮，防止重复触发
  const [picking, setPicking] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const folderInputRef = useRef<HTMLInputElement>(null);
  // 文件元数据缓存（probeFile 结果按 path 缓存）
  // P2-SEC-2: metaCache 切换目录后保留旧条目——FileMeta 无敏感数据，仅内存占用；
  // 清空会导致切换回旧目录时重新 probe（性能回归），安全收益不足以抵消。
  // 缓存大小受限于用户访问过的文件总数，实际场景可接受。
  const [metaCache, setMetaCache] = useState<Record<string, FileMeta>>({});
  const metaReqId = useRef(0);

  // browse 请求序号防竞态：快速切换目录（A→B→A）时，旧请求的延迟响应不应覆盖新请求的结果 (M-2)
  const browseReqId = useRef(0);
  const mountedRef = useRef(true);
  // P2: showRoots 下拉菜单容器 ref，用于点击外部自动关闭
  const rootsMenuRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    mountedRef.current = true;
    return () => { mountedRef.current = false; };
  }, []);
  // P2: showRoots 下拉菜单点击外部自动关闭
  useEffect(() => {
    if (!showRoots) return;
    function handleClickOutside(e: MouseEvent) {
      if (rootsMenuRef.current && !rootsMenuRef.current.contains(e.target as Node)) {
        setShowRoots(false);
      }
    }
    document.addEventListener("mousedown", handleClickOutside);
    return () => document.removeEventListener("mousedown", handleClickOutside);
  }, [showRoots]);
  useEffect(() => {
    // currentPath 为空时跳过 browse（等待 mediaRoots 填充初始路径）
    if (!currentPath) return;
    const reqId = ++browseReqId.current;
    browse(currentPath)
      .then((entries) => {
        // 仅当本次请求仍是最新请求且组件仍挂载时才更新 state
        if (!mountedRef.current || reqId !== browseReqId.current) return;
        setEntries(entries);
      })
      .catch((e) => {
        if (!mountedRef.current || reqId !== browseReqId.current) return;
        // P2-CORR-1: browse 失败不再静默吞掉，通过 onError 通知用户
        onError?.(formatError("目录读取失败", "无法读取目录。建议：刷新页面后重试，或检查目录权限。", e));
      });
  }, [currentPath, onError]);

  useEffect(() => {
    mediaRoots().then((r) => {
      if (!mountedRef.current) return;
      setRoots(r);
      if (!currentPath && r.length > 0) {
        setCurrentPath(r[0].path);
      }
    }).catch((e) => {
      if (!mountedRef.current) return;
      onError?.(formatError("目录读取失败", "无法获取媒体根目录。建议：检查后端服务是否正常，或刷新页面后重试。", e));
      if (!currentPath) setCurrentPath("/app/media");
    });
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  // 列表变化后自动探测视频文件元数据（仅视频文件，并发限制 4 避免打爆服务器）
  // P1-PERF-6: 批量更新优化 —— 每批次（4 个文件）完成后一次性 setMetaCache，避免每个文件探测完成都触发整个列表重渲染
  // 修复前：N 个文件 → N 次 setState → N 次重渲染（列表闪烁、性能差）
  // 修复后：N 个文件 → N/4 次 setState（按批次合并），重渲染次数减少 75%
  useEffect(() => {
    const videoFiles = entries.filter((e) => !e.is_dir && /\.(mp4|mov|avi|mkv|webm|m4v|flv|wmv|ts|mts|3gp)$/i.test(e.name));
    if (videoFiles.length === 0) return;
    const reqId = ++metaReqId.current;
    let active = true;
    let abortBatch: (() => void) | undefined;
    const queue = videoFiles.filter((f) => !metaCache[f.path]);
    const CONCURRENCY = 4;
    async function run() {
      while (queue.length > 0 && active && reqId === metaReqId.current) {
        const batch = queue.splice(0, CONCURRENCY);
        const controller = new AbortController();
        const timer = setTimeout(() => controller.abort(), 10000);
        abortBatch = () => { clearTimeout(timer); controller.abort(); };
        const results = await Promise.allSettled(batch.map(async (f) => {
          const m = await probeFile(f.path, controller.signal);
          return { path: f.path, meta: m };
        }));
        clearTimeout(timer);
        abortBatch = undefined;
        if (!active || !mountedRef.current || reqId !== metaReqId.current) return;
        // 批量合并：一个批次只调用一次 setState
        const newEntries: Record<string, FileMeta> = {};
        for (const r of results) {
          if (r.status === 'fulfilled') {
            newEntries[r.value.path] = r.value.meta;
          } else {
            // rejected 项静默跳过（卡片仅显示文件名），debug 日志便于诊断
            console.debug("probeFile failed:", r.reason instanceof Error ? r.reason.message : String(r.reason));
          }
        }
        if (Object.keys(newEntries).length > 0) {
          // 批量合并：一个批次只调用一次 setState
          // P2-PERF-3: spread 拷贝 O(N) per batch（非 O(N²)），N=100 可忽略。
          // 缓存增长受限于用户访问过的文件总数，实际场景可接受。
          // 若未来出现超大目录（>1000 文件），再考虑 useRef<Map> 或 LRU。
          setMetaCache((prev) => ({ ...prev, ...newEntries }));
        }
      }
    }
    run();
    return () => { active = false; abortBatch?.(); };
  }, [entries]); // eslint-disable-line react-hooks/exhaustive-deps

  function toggle(p: string) {
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(p)) next.delete(p); else next.add(p);
      return next;
    });
  }

  // 手机本地上传 (L-12)
  // P2-SEC-5: 客户端文件大小/类型校验，避免无效上传浪费带宽
  // P2-CORR-6: onUploadComplete 移出 try，避免其抛错被误报为上传失败
  // v1.7 切片58: 审核 P1-2 修复空字符串绕过 + P1-3 扩展名白名单 + P2-3 onUploadComplete 错误包裹
  async function handleUpload(file: File) {
    if (file.size > MAX_UPLOAD_SIZE) {
      onError?.("文件过大，上传上限为 2 GB。");
      return;
    }
    if (!supportsUpload(file)) {
      onError?.("不支持该文件格式，请选择 MP4、MOV 等视频文件。");
      return;
    }
    // P1-FE-3 (v5.9): uploadingRef 同步守卫，防止并发上传
    if (uploadingRef.current) return;
    uploadingRef.current = true;
    setUploading(true);
    setUploadPct(0);
    let uploadOk = false;
    try {
      await uploadSource(projectId, file, (pct) => setUploadPct(pct));
      uploadOk = true;
    } catch (e) {
      onError?.(formatError("上传失败", `未收到 ${file.name} 的上传结果。请先查看素材列表，再决定是否重试。`, e));
    } finally {
      uploadingRef.current = false;
      setUploading(false);
      setUploadPct(0);
    }
    if (uploadOk) {
      try { onUploadComplete?.(); }
      catch (e) { console.warn('onUploadComplete failed:', e instanceof Error ? e.name : typeof e); }
    }
  }

  async function handleUploadMultiple(files: FileList) {
    const allFiles = Array.from(files);
    const supported = allFiles.filter(supportsUpload);
    const skipped = allFiles.length - supported.length;
    if (skipped > 0) {
      onError?.(`已跳过 ${skipped} 个非视频文件（仅支持视频格式）`);
    }
    const videoFiles = supported.filter(file => file.size <= MAX_UPLOAD_SIZE);
    if (supported.length !== videoFiles.length) {
      onError?.(`已跳过 ${supported.length - videoFiles.length} 个大文件，上传上限为 2 GB。`);
    }
    if (videoFiles.length === 0) {
      if (supported.length === 0) onError?.("未找到视频文件");
      return;
    }
    // P1-FE-3 (v5.9): uploadingRef 同步守卫，防止并发上传
    if (uploadingRef.current) return;
    uploadingRef.current = true;
    // P2: try/finally 确保 setUploading(false) 总能执行（防异常泄漏）
    setUploading(true);
    setUploadPct(0);
    let okCount = 0;
    try {
      for (let i = 0; i < videoFiles.length; i++) {
        const file = videoFiles[i];
        setUploadPct(Math.round((i / videoFiles.length) * 100));
        try {
          await uploadSource(projectId, file, () => {});
          okCount++;
        } catch (e) {
          onError?.(formatError("上传失败", `未收到 ${file.name} 的上传结果。请先查看素材列表，再决定是否重试。`, e));
        }
      }
    } finally {
      uploadingRef.current = false;
      setUploading(false);
      setUploadPct(0);
    }
    if (okCount > 0) {
      try { onUploadComplete?.(); }
      catch (e) { console.warn('onUploadComplete failed:', e instanceof Error ? e.name : typeof e); }
    }
  }

  // 原生平台从相册选择视频（v1.6 L-11）
  // P2-CORR-3: picking 状态防止重复触发 / P2-SEC-4: 扩展名从 blob.type 推导
  // v1.7 切片58: 审核 P1-3 修复 — 扩展名白名单校验，防止恶意/异常 subtype 注入
  async function handlePickFromGallery() {
    setPicking(true);
    try {
      const blob = await pickVideoFromGallery((message) => onError?.(message));
      if (!blob) return; // 用户取消或 helper 已提示可恢复错误
      // P2-SEC-4: 从 blob.type 推导扩展名，避免硬编码 .mp4
      // v1.7 切片58: 审核 P1-3 白名单校验，非已知视频扩展名回退到 mp4
      const VIDEO_EXTS = new Set(['mp4','mov','avi','mkv','webm','m4v','flv','wmv','ts','mts','3gp']);
      const rawExt = blob.type.split('/')[1]?.split(';')[0] ?? '';
      const ext = VIDEO_EXTS.has(rawExt) ? rawExt : 'mp4';
      const filename = `gallery-${Date.now()}.${ext}`;
      // Android 某些 ContentResolver 只返回 application/octet-stream；相册接口
      // 已限定 MediaTypeSelection.Video，此时按视频 MP4 归一化，避免被通用类型校验拒绝。
      const fileType = blob.type.startsWith("video/") ? blob.type : "video/mp4";
      const file = new File([blob], filename, { type: fileType });
      await handleUpload(file);
    } finally {
      setPicking(false);
    }
  }

  const isVideo = (name: string) => /\.(mp4|mov|avi|mkv|webm|m4v|flv|wmv|ts|mts|3gp)$/i.test(name);

  // v2.8 切片93 O-19: 搜索排序状态
  const [searchQuery, setSearchQuery] = useState("");
  const [sortBy, setSortBy] = useState<'name' | 'date' | 'size'>('name');

  // v2.8 切片93 O-19: 目录与文件分离 —— 目录不受搜索/排序影响，始终置顶
  // v2.8 切片98优化 P2-1: useMemo 避免每次渲染重算过滤+排序
  const dirEntries = useMemo(() => entries.filter((e) => e.is_dir), [entries]);
  const sortedFiles = useMemo(() => {
    const fileEntries = entries.filter((e) => !e.is_dir);
    const q = searchQuery.toLowerCase();
    const filtered = fileEntries.filter((f) => !q || f.name.toLowerCase().includes(q));
    return [...filtered].sort((a, b) => {
      if (sortBy === 'name') return a.name.localeCompare(b.name);
      if (sortBy === 'date') return (b.mod_time ?? 0) - (a.mod_time ?? 0);
      if (sortBy === 'size') return (b.size ?? 0) - (a.size ?? 0);
      return 0;
    });
  }, [entries, searchQuery, sortBy]);

  // v5.10 P2: isRoot 缓存，避免"上级"按钮 disabled/title/opacity 重复计算 4 次 roots.some()
  const isCurrentRoot = useMemo(() => roots.some((r) => r.path === currentPath), [roots, currentPath]);

  return (
    <div>
      <div className="row" style={{ fontSize: 13, marginBottom: 6, position: "relative" }} ref={rootsMenuRef}>
        <button onClick={() => {
          // 同时处理 / 和 \ 分隔符（Windows 路径使用 \，Linux/Docker 使用 /）
          const lastSep = Math.max(currentPath.lastIndexOf("/"), currentPath.lastIndexOf("\\"));
          const parent = lastSep > 0 ? currentPath.substring(0, lastSep) : "";
          if (!isCurrentRoot && parent) setCurrentPath(parent);
        }} disabled={isCurrentRoot} title={isCurrentRoot ? "已是根目录" : "返回上级目录"} style={{ fontSize: 12, padding: "6px 8px", minHeight: "var(--toolbar-min-h)", opacity: isCurrentRoot ? 0.4 : 1 }}>← 上级</button>
        <span onClick={() => setShowRoots(!showRoots)} style={{ marginLeft: 6, color: "var(--color-text-muted)", overflow: "hidden", textOverflow: "ellipsis", fontSize: 11, flex: 1, cursor: "pointer" }} title="点击切换根目录">
          {currentPath || "加载中..."} {roots.length > 1 && <span style={{ color: "var(--color-accent-blue)" }}>▾</span>}
        </span>
        {showRoots && roots.length > 0 && (
          <div style={{ position: "absolute", top: 36, left: 30, background: "var(--color-surface-3)", border: "1px solid var(--color-border-2)", borderRadius: 4, padding: 4, zIndex: 10, maxHeight: 200, overflowY: "auto" }}>
            {roots.map((r) => (
              <div key={r.path} onClick={() => { setCurrentPath(r.path); setShowRoots(false); }} style={{ padding: "6px 10px", cursor: "pointer", fontSize: 12, borderRadius: 3, whiteSpace: "nowrap", overflow: "hidden", textOverflow: "ellipsis", maxWidth: 250 }}>
                📁 {r.name}
              </div>
            ))}
          </div>
        )}
        <button onClick={() => fileInputRef.current?.click()} disabled={uploading || picking || !online} style={{ marginLeft: "auto", fontSize: 16, padding: "6px 8px", minHeight: "var(--toolbar-min-h)", opacity: uploading || picking || !online ? 0.5 : 1 }} title={online ? "选择视频，每个文件最多 2 GB" : "离线模式不可上传"}>上传文件</button>
        <button onClick={() => folderInputRef.current?.click()} disabled={uploading || picking || !online} style={{ marginLeft: 4, fontSize: 16, padding: "6px 8px", minHeight: "var(--toolbar-min-h)", opacity: uploading || picking || !online ? 0.5 : 1 }} title={online ? "选择文件夹，批量上传其中所有视频" : "离线模式不可上传"}>📁 文件夹</button>
        {isNativePlatform() && (
          <button onClick={handlePickFromGallery} disabled={uploading || picking || !online} style={{ marginLeft: 4, fontSize: 16, padding: "6px 8px", minHeight: "var(--toolbar-min-h)", opacity: uploading || picking || !online ? 0.5 : 1 }} title={online ? "从相册选择视频" : "离线模式不可上传"}>📷 相册</button>
        )}
        <input
          type="file"
          accept={uploadExtensions}
          multiple
          ref={fileInputRef}
          style={{ display: "none" }}
          onChange={(e) => {
            const files = e.target.files;
            if (files && files.length > 0) {
              if (files.length === 1) handleUpload(files[0]);
              else handleUploadMultiple(files);
            }
            e.target.value = "";
          }}
        />
        <input
          type="file"
          ref={folderInputRef}
          style={{ display: "none" }}
          onChange={(e) => {
            const files = e.target.files;
            if (files && files.length > 0) handleUploadMultiple(files);
            e.target.value = "";
          }}
          // @ts-expect-error webkitdirectory is non-standard
          webkitdirectory=""
          directory=""
        />
      </div>
      {uploading && (
        <div style={{ marginBottom: 8 }}>
          <div style={{ background: "var(--color-border)", height: 4, borderRadius: 2, overflow: "hidden" }}>
            <div style={{ background: "var(--color-accent-blue)", height: "100%", width: `${uploadPct}%`, transition: "width 0.2s" }} />
          </div>
          <span style={{ fontSize: 11, color: "var(--color-text-muted)" }}>上传中 {uploadPct}%</span>
        </div>
      )}
      {/* v2.8 切片93 O-19: 搜索框 + 排序下拉（fontSize=16 防 iOS Safari 聚焦缩放） */}
      <div style={{ display: "flex", gap: 8, marginBottom: 8 }}>
        <input
          type="text"
          value={searchQuery}
          onChange={(e) => setSearchQuery(e.target.value)}
          placeholder="搜索素材..."
          style={{ flex: 1, minWidth: 0, fontSize: 16, minHeight: "var(--toolbar-min-h)", padding: "4px 8px" }}
        />
        <select
          value={sortBy}
          onChange={(e) => setSortBy(e.target.value as 'name' | 'date' | 'size')}
          style={{ fontSize: 16, minHeight: "var(--toolbar-min-h)" }}
        >
          <option value="name">名称</option>
          <option value="date">日期</option>
          <option value="size">大小</option>
        </select>
      </div>
      {/* 文件列表：横向卡片布局（与 SourceLibrary 一致） */}
      <div style={{ display: "flex", flexDirection: "column", gap: 6 }}>
        {sortedFiles.length > 0 && (
          <div style={{ display: "flex", gap: 6, marginBottom: 4 }}>
            <button onClick={() => { const allVidPaths = sortedFiles.filter(e => isVideo(e.name)).map(e => e.path); setSelected(new Set(allVidPaths)); }} style={{ fontSize: 12, padding: "4px 8px", minHeight: "var(--toolbar-min-h)" }}>全选视频</button>
            <button onClick={() => setSelected(new Set())} style={{ fontSize: 12, padding: "4px 8px", minHeight: "var(--toolbar-min-h)" }}>取消选择</button>
            <button onClick={() => { const allVidPaths = sortedFiles.filter(e => isVideo(e.name)).map(e => e.path); if (allVidPaths.length > 0) onImport(allVidPaths); }} style={{ fontSize: 12, padding: "4px 8px", minHeight: "var(--toolbar-min-h)" }} title="导入当前目录所有视频文件">导入本目录全部视频</button>
          </div>
        )}
        {/* v2.8 切片93 O-19: 目录条目始终置顶（不受搜索/排序影响） */}
        {dirEntries.map((e) => (
          <div key={e.path} className="list-item row" style={{ justifyContent: "space-between", padding: "6px 8px" }}>
            <span onClick={() => setCurrentPath(e.path)} style={{ flex: 1, cursor: "pointer", overflow: "hidden", fontSize: 13 }}>
              📁 <span>{e.name}</span>
            </span>
          </div>
        ))}
        {/* v2.8 切片93 O-19: 文件条目（经搜索过滤+排序） */}
        {sortedFiles.map((e) => {
          const meta = metaCache[e.path];
          const dur = meta?.duration_sec ? fmtDuration(meta.duration_sec) : "";
          const dims = meta ? fmtDims(meta.width, meta.height, meta.rotation) : "";
          const codec = meta?.codec?.toUpperCase() ?? "";
          const fps = meta?.fps ? Math.round(meta.fps) + "fps" : "";
          const sizeStr = e.size ? (e.size / 1e6).toFixed(1) + "MB" : "";
          const isVid = isVideo(e.name);
          return (
            <div key={e.path} className="list-item row" style={{ display: "flex", alignItems: "center", gap: 8, padding: "4px", opacity: 0.95 }}>
              {/* 缩略图区 */}
              <div style={{ position: "relative", width: 64, height: 48, flexShrink: 0, borderRadius: 4, overflow: "hidden", background: "var(--color-bg)" }}>
                {isVid ? (
                  <>
                    <img
                      src={fileFrameURL(e.path)}
                      alt={e.name}
                      loading="lazy"
                      style={{ width: "100%", height: "100%", objectFit: "contain", display: "block" }}
                      onError={(ev) => { (ev.currentTarget as HTMLImageElement).style.display = "none"; const fb = (ev.currentTarget as HTMLImageElement).nextElementSibling as HTMLElement | null; if (fb) fb.style.display = "flex"; }}
                    />
                    <div style={{ position: "absolute", inset: 0, display: "none", alignItems: "center", justifyContent: "center", fontSize: 22 }}>🎬</div>
                  </>
                ) : (
                  <div style={{ width: "100%", height: "100%", display: "flex", alignItems: "center", justifyContent: "center", fontSize: 22 }}>📄</div>
                )}
                {dur && <span style={{ position: "absolute", bottom: 2, right: 2, background: "rgba(0,0,0,0.7)", color: "var(--color-accent-text)", fontSize: 9, padding: "1px 4px", borderRadius: 2 }}>{dur}</span>}
              </div>
              {/* 信息区 */}
              <div style={{ flex: 1, minWidth: 0, overflow: "hidden" }}>
                <div style={{ fontSize: 12, color: "var(--color-text)", overflow: "hidden", textOverflow: "ellipsis", whiteSpace: "nowrap" }}>{e.name}</div>
                <div style={{ fontSize: 10, color: "var(--color-text-muted)", marginTop: 2 }}>
                  {dims && <span>{dims} </span>}
                  {fps && <span>· {fps} </span>}
                  {codec && <span>· {codec} </span>}
                  {sizeStr && <span>· {sizeStr}</span>}
                </div>
              </div>
              {/* 操作按钮 */}
              {isVid && (
                <div style={{ display: "flex", gap: 4, alignItems: "center", flexShrink: 0 }}>
                  <button
                    onClick={() => setPreviewPath(e.path)}
                    title="播放视频"
                    aria-label="播放视频"
                    style={{ minHeight: "var(--toolbar-min-h)", minWidth: 44, fontSize: 12, padding: "4px 8px", border: "none", background: "transparent", cursor: "pointer", borderRadius: 4, display: "flex", alignItems: "center", justifyContent: "center" }}
                  >▶ 播放</button>
                  <input type="checkbox" checked={selected.has(e.path)} onChange={() => toggle(e.path)} title="选择该文件" style={{ width: 44, minWidth: 44, minHeight: "var(--toolbar-min-h)" }} />
                </div>
              )}
            </div>
          );
        })}
      </div>
      {selected.size > 0 && (
        <div style={{ marginTop: 8 }}>
          <button onClick={() => { onImport([...selected]); setSelected(new Set()); }} title="导入选中的文件到项目" style={{ minHeight: "var(--toolbar-min-h)", fontSize: 12, padding: "6px 8px" }}>导入选中 ({selected.size})</button>
        </div>
      )}

      {/* 预览弹窗：path 模式播放未导入文件 */}
      {previewPath && (
        <SourcePreviewModal path={previewPath} onClose={() => setPreviewPath(null)} />
      )}
    </div>
  );
});
