// v1.5 切片51：apiBase 注入机制 — 默认空字符串保持 PWA 同源行为
// 运行时可通过 setApiBase 配置后端地址（L-11 原生壳跨域场景）
let apiBase = "";

// 规范化后端 base URL。requireHttps 供原生壳恢复持久值时使用，PWA 保持 HTTP 兼容。
export function normalizeApiBase(
  url: string,
  requireHttps = false,
): string | null {
  if (url === "") return "";
  try {
    const parsed = new URL(url);
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:")
      return null;
    if (requireHttps && parsed.protocol !== "https:") return null;
    if (parsed.search || parsed.hash) return null;
    return parsed.origin; // 仅保留 scheme://host:port，自动去除尾斜杠
  } catch {
    return null;
  }
}

// 设置后端 base URL，严格校验：仅允许 http/https，自动去除尾斜杠，禁止 query/fragment
export const setApiBase = (url: string) => {
  const normalized = normalizeApiBase(url);
  if (normalized === null) {
    console.error("Invalid apiBase");
    return;
  }
  apiBase = normalized;
};

// 内部 helper：拼接 base URL + path（apiBase="" 时返回原 path，保持相对路径）
export const apiUrl = (path: string) => `${apiBase}${path}`;

// 原生壳首启需要先配置远端 HTTPS 后端，避免把本地资源路径误当成 API。
export const isApiBaseConfigured = () => apiBase !== "";

// 从 localStorage 读取 apiBase（启动时调用，try/catch 降级防 Safari 私密浏览）
export const initApiBaseFromStorage = () => {
  try {
    const stored = localStorage.getItem("apiBase");
    if (stored) setApiBase(stored);
  } catch {
    /* localStorage 被禁用时静默降级 */
  }
};

// 测试专用重置 helper（防止测试间 apiBase 污染）
export const _resetApiBaseForTest = () => {
  apiBase = "";
};

export type Project = { id: number; name: string; aspect_ratio?: string; project_fps?: number; history_epoch?: string };
export type Source = {
  id: number;
  project_id?: number;
  status: string;
  path: string;
  display_name?: string;
  proxy_path?: string;
  duration_sec: number;
  width?: number;
  height?: number;
  rotation?: number;
  fps?: number;
  bitrate?: number;
  frame_count?: number;
  file_size?: number;
  codec?: string;
  quick_hash?: string;
  proxy480?: string;
  strip_dir?: string;
  waveform_path?: string;
  is_hdr?: boolean;
};
export type Clip = {
  id: number;
  source_id: number;
  sort_order: number;
  in_frame: number;
  out_frame: number;
  group_id?: number;
  tx?: number;
  ty?: number;
  scale?: number;
  rotation?: number;
  fit_mode?: string;
  flip_h?: boolean;
  flip_v?: boolean;
  frame_fps?: number;
  speed?: number;
  volume?: number;
  muted?: boolean;
  brightness?: number;
  contrast?: number;
  saturation?: number;
  temperature?: number;
  tint?: number;
  fade_in_sec?: number;
  fade_out_sec?: number;
  reverse?: boolean;
  freeze_duration_sec?: number;
};
type ClipGeometry = {
  tx: number;
  ty: number;
  scale: number;
  rotation: number;
  fit_mode: string;
  flip_h: boolean;
  flip_v: boolean;
};
export type ClipTransform = ClipGeometry & {
  brightness?: number;
  contrast?: number;
  saturation?: number;
  temperature?: number;
  tint?: number;
  fade_in_sec?: number;
  fade_out_sec?: number;
};

// 标记点：时间线上的位置标记，用于快速定位
export type Marker = {
  id: number;
  project_id: number;
  position_sec: number;
  label: string;
  color: string;
  created_at?: string;
};

// 关键帧：片段内某属性在指定时间点的值，用于动画插值
export type Keyframe = {
  id: number;
  clip_id: number;
  property: string;
  time_sec: number;
  value: number;
  easing: string;
  created_at?: string;
};

/** 携带结构化 HTTP 状态的 API 错误，供上层识别已知业务冲突。 */
export class ApiError extends Error {
  readonly status: number;
  readonly code?: string;

  constructor(status: number, message: string, code?: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

async function j<T>(res: Response): Promise<T> {
  if (!res.ok) {
    // v5.6 P1-FE-1: 401 抛 AuthError，便于 App 会话恢复区分「未登录」与「网络错误」
    if (res.status === 401) {
      throw new AuthError();
    }
    // 解析后端 {"error": "..."} 响应体，同时保留结构化 HTTP 状态供上层识别业务冲突。
    let msg = `HTTP ${res.status}`;
    let code: string | undefined;
    try {
      const err = await res.json();
      if (err?.error) msg = err.error;
      if (typeof err?.code === "string") code = err.code;
    } catch {
      /* 非 JSON 响应时用默认 msg */
    }
    throw new ApiError(res.status, msg, code);
  }
  const text = await res.text();
  if (!text) return {} as T;
  try {
    return JSON.parse(text) as T;
  } catch (e) {
    // v3.9 P2-J-1: JSON.parse 失败添加警告日志，帮助定位后端输出损坏问题
    console.warn(
      "j: JSON parse failed for",
      res.url,
      "text length",
      text.length,
      "error:",
      e,
    );
    return {} as T;
  }
}

/** 鉴权失败（HTTP 401），与普通网络/业务错误区分 (v5.6) */
export class AuthError extends Error {
  constructor(message = "unauthorized") {
    super(message);
    this.name = "AuthError";
  }
}

// 请求由回调同步创建，作用域只覆盖构造请求的这一调用栈。
let editEpoch: string | undefined;
export function withEditEpoch<T>(epoch: string | undefined, createRequest: () => Promise<T>): Promise<T> {
  const previous = editEpoch;
  editEpoch = epoch;
  try {
    return createRequest();
  } finally {
    editEpoch = previous;
  }
}

export function requestDeadline(timeoutMs: number, parent?: AbortSignal): AbortSignal {
  if (typeof AbortSignal.timeout === "function" && typeof AbortSignal.any === "function") {
    const timeout = AbortSignal.timeout(timeoutMs);
    return parent ? AbortSignal.any([parent, timeout]) : timeout;
  }
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  const abort = () => controller.abort();
  controller.signal.addEventListener("abort", () => {
    clearTimeout(timer);
    parent?.removeEventListener("abort", abort);
  }, { once: true });
  if (parent?.aborted) abort();
  else parent?.addEventListener("abort", abort, { once: true });
  return controller.signal;
}

export async function fetchWithTimeout(
  url: string,
  init?: RequestInit,
  timeoutMs: number | null = 30000,
): Promise<Response> {
  const headers = editEpoch === undefined ? init?.headers : {
    ...Object.fromEntries(new Headers(init?.headers)),
    "X-History-Epoch": editEpoch,
  };
  const signal = timeoutMs !== null && typeof AbortSignal.timeout === "function"
    ? requestDeadline(timeoutMs, init?.signal ?? undefined)
    : init?.signal;
  return fetch(url, { ...init, ...(headers ? { headers } : {}), signal });
}

// post helper：统一加 credentials: "include"（跨域发送 cookie，同源无副作用）
const post = (url: string, body?: unknown, timeoutMs: number | null = 30000) =>
  fetchWithTimeout(
    url,
    {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: body ? JSON.stringify(body) : undefined,
    },
    timeoutMs,
  );

export const login = (username: string, password: string) =>
  post(apiUrl("/api/login"), { username, password }).then(
    j<{ username: string }>,
  );
export const logout = () => post(apiUrl("/api/logout"));
export const createProject = (name: string) =>
  post(apiUrl("/api/projects"), { name }).then(j<Project>);
export const listProjects = () =>
  fetchWithTimeout(apiUrl("/api/projects"), { credentials: "include", cache: "no-store" })
    .then(j<{ projects: Project[] }>)
    .then((r) => r.projects ?? []);
export const listArchivedProjects = () =>
  fetchWithTimeout(apiUrl("/api/projects/archived"), { credentials: "include" })
    .then(j<{ projects: Project[] }>)
    .then((r) => r.projects ?? []);
export const importSource = (pid: number, path: string) =>
  post(apiUrl(`/api/projects/${pid}/sources/import`), { path }).then(j<Source>);
export const listSources = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/sources`), {
    credentials: "include",
  })
    .then(j<{ sources: Source[] }>)
    .then((r) => r.sources ?? []);
export const appendClip = (pid: number, sourceId: number) =>
  post(apiUrl(`/api/projects/${pid}/clips`), { source_id: sourceId }).then(
    j<{ clips: Clip[] }>,
  );
// 粘贴片段：在指定片段后插入新片段（out_frame<=0 由后端按源全时长计算）
export const pasteClip = (
  pid: number,
  data: Partial<ClipGeometry> & {
    source_id: number;
    in_frame: number;
    out_frame: number;
    freeze_duration_sec?: number;
    reverse?: boolean;
    after_clip_id: number;
  },
) =>
  post(apiUrl(`/api/projects/${pid}/clips/paste`), data).then(
    j<{ clips: Clip[] }>,
  );
// O-08 跨项目粘贴：通过 quick_hash 匹配素材并插入 pid 项目，默认在 pid 内匹配。
export const pasteClipCrossProject = (
  pid: number,
  data: Partial<ClipGeometry> & {
    target_project_id?: number;
    quick_hash: string;
    in_frame: number;
    out_frame: number;
    freeze_duration_sec?: number;
    reverse?: boolean;
    after_clip_id: number;
  },
) =>
  post(apiUrl(`/api/projects/${pid}/clips/paste`), data).then(
    j<{ clips: Clip[] }>,
  );
export type HistoryMeta = { protocol: 1; edit_version: string; history_epoch: string };
export type HistoryIntent = {
  protocol: 1;
  operation_id: string;
  project_id: number;
  action: "undo" | "redo";
  expected_version: string;
  expected_history_epoch: string;
};
export type HistoryReceipt = HistoryIntent & HistoryMeta & {
  outcome: "applied" | "conflict" | "nothing_to_undo" | "nothing_to_redo" | "project_deleted";
};
export type HistoryState = Partial<HistoryMeta> & {
  project_fps?: number;
  aspect_ratio?: string;
  clips: Clip[];
  can_undo?: boolean;
  can_redo?: boolean;
  project_exists?: boolean;
  receipt?: HistoryReceipt;
  operation_status?: "unknown" | "terminal";
  markers?: Marker[];
  keyframes?: Keyframe[];
};

export const listClips = (pid: number, signal?: AbortSignal, operationID?: string) => {
  const query = operationID === undefined ? "" : `?operation_id=${encodeURIComponent(operationID)}`;
  return fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips${query}`), {
    credentials: "include",
    cache: "no-store",
    signal,
  }).then(j<HistoryState>);
};
// O-08 剪切：剪切=复制到剪贴板 state（由调用方维护）+ 调用 deleteClip API
export const cutClip = (pid: number, cid: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${cid}/delete`)).then(
    j<{ clips: Clip[] }>,
  );
export const splitClip = (pid: number, clipId: number, offset: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/split`), {
    clip_id: clipId,
    offset,
  }).then(j<{ clips: Clip[]; warning?: string }>);
export const deleteClip = (pid: number, clipId: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${clipId}/delete`)).then(
    j<{ clips: Clip[] }>,
  );
export const mergeNext = (pid: number, clipId: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${clipId}/merge-next`)).then(
    j<{ clips: Clip[] }>,
  );
export const duplicateClip = (pid: number, clipId: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${clipId}/duplicate`)).then(
    j<{ clips: Clip[]; warning?: string }>,
  );
// 按方向移动：相邻视频组会被整体跨越(bug6)，返回移动后的 clips。
export const moveClipDir = (pid: number, clipId: number, dir: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${clipId}/move-dir`), { dir }).then(
    j<{ clips: Clip[] }>,
  );
export const reorderClip = (pid: number, clipId: number, beforeClipId: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${clipId}/reorder`), { before_clip_id: beforeClipId }).then(
    j<{ clips: Clip[] }>,
  );
export const newGroup = (pid: number, clipId: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/new`), { clip_id: clipId }).then(
    j<{ clips: Clip[]; group_id: number }>,
  );
export const joinGroup = (pid: number, clipId: number, groupId: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/join`), {
    clip_id: clipId,
    group_id: groupId,
  }).then(j<{ clips: Clip[] }>);
export const leaveGroup = (pid: number, cid: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${cid}/leave-group`)).then(
    j<{ clips: Clip[] }>,
  );
export const deleteGroup = (pid: number, gid: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/${gid}/delete`)).then(
    j<{ clips: Clip[] }>,
  );
export const duplicateGroup = (pid: number, gid: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/${gid}/duplicate`)).then(
    j<{ clips: Clip[] }>,
  );
export const moveGroup = (pid: number, gid: number, dir: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/${gid}/move`), { dir }).then(
    j<{ clips: Clip[] }>,
  );
export const dissolveGroup = (pid: number, gid: number) =>
  post(apiUrl(`/api/projects/${pid}/groups/${gid}/dissolve`)).then(
    j<{ clips: Clip[] }>,
  );
function sendHistoryIntent(pid: number, intent: HistoryIntent, signal?: AbortSignal) {
  return fetchWithTimeout(apiUrl(`/api/projects/${pid}/${intent.action}`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    cache: "no-store",
    body: JSON.stringify(intent),
    signal: requestDeadline(10000, signal),
  }, 10000).then(j<HistoryState>);
}

export const undo = (pid: number, intent: HistoryIntent, signal?: AbortSignal) =>
  sendHistoryIntent(pid, intent, signal);
export const redo = (pid: number, intent: HistoryIntent, signal?: AbortSignal) =>
  sendHistoryIntent(pid, intent, signal);
// P0-5 v3.7 R3: 旧版 startExport 补 .then(j())，非 2xx 时正确解析后端 error 消息并抛错
export const startExport = (pid: number) =>
  post(apiUrl(`/api/projects/${pid}/export`)).then(
    j<{ status: string; export_id?: number }>,
  );
// v5.15 P-07: ExportStatus 扩展 error_code/error_message/retry_count/export_id/progress 字段，从 DB 终态恢复时携带。
// 旧字段 status/file/progress/eta 保持向后兼容；新字段 omitempty 兼容旧后端响应。
export type ExportStatus = {
  project_id?: number;
  status: string;
  file?: string;
  progress?: number;
  preparing?: boolean;
  eta?: string;
  export_id?: number;
  retry_count?: number;
  error_code?: string;
  error_message?: string;
  /** v5.16 P0-2: DB 技术原文（≤500），供「查看详情」展开 */
  last_error?: string;
};
export const exportStatus = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/export`), {
    credentials: "include",
    cache: "no-store",
  }).then(j<ExportStatus>);
export const exportCheck = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/export/check`), {
    credentials: "include",
  }).then(j<{ missing: number; fallback_proxy: number; ok: boolean }>);

export type ExportParams = {
  resolution: string;
  short_side?: number;
  fps: number;
  bitrate: string;
  vcodec: string;
  allow_proxy_fallback?: boolean;
};
/** v5.16 P0-3: 历史列表展示 status/error_code/finished_at/progress/last_error */
export type ExportRecord = {
  id: number;
  project_id: number;
  file: string;
  display_name?: string;
  unregistered_file?: boolean;
  file_issue?: "file_absent" | "file_changed" | "ownership_unverified";
  params: string;
  created_at: string;
  status: string;
  error_code?: string;
  last_error?: string;
  finished_at?: string;
  retry_count?: number;
  progress?: number;
};
export const startExportV2 = (
  pid: number,
  params: ExportParams,
  downscale?: number,
) =>
  post(
    apiUrl(
      `/api/projects/${pid}/export${downscale ? `?downscale=${downscale}` : ""}`,
    ),
    params,
  ).then(j<{ status: string; export_id: number }>);
export type ExportDeleteTarget = Pick<ExportRecord, "id" | "file">;
export type ExportDeletion = {
  export_id: number;
  outcome: "deleted" | "protected" | "missing" | "pending" | "failed";
  reason?: string;
  relative_path?: string;
};
export type ExportDeletionResponse = { results: ExportDeletion[] };
export type ExportInventory = { exports: ExportRecord[]; deletions: ExportDeletion[] };
export const listExports = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/exports`), {
    credentials: "include",
    cache: "no-store",
  }).then(j<ExportInventory>);
export const deleteExport = (target: ExportDeleteTarget) =>
  fetchWithTimeout(apiUrl(`/api/exports/${target.id}`), {
    method: "DELETE", credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ confirm: true, file: target.file }),
  }).then(j<ExportDeletionResponse>);
export const deleteAllExports = (pid: number, targets: ExportDeleteTarget[]) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/exports`), {
    method: "DELETE", credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ confirm: true, targets }),
  }).then(j<ExportDeletionResponse>);

// cancelExport v5.15 P-07: 取消运行中的导出任务。
// 后端 close(exportCancelChs[eid]) 后 goroutine 检测到信号退出 ffmpeg；
// 多次调用幂等（已取消时仍返回 200）；无活跃导出时返回 409。
// 短超时 10s（仅发送 close 信号，不阻塞用户）。
export const cancelExport = (eid: number) =>
  post(apiUrl(`/api/exports/${eid}/cancel`), {}, 10000).then(
    j<{ ok: boolean; export_id: number; status: string }>,
  );

// v2.8 切片93 O-19: mod_time 用于前端按日期排序（Unix 秒，可选兼容旧数据）
export type BrowseEntry = {
  name: string;
  path: string;
  is_dir: boolean;
  size?: number;
  mod_time?: number;
};
export type MediaRoot = { name: string; path: string };
export const mediaRoots = () =>
  fetchWithTimeout(apiUrl(`/api/media-roots`), { credentials: "include" })
    .then(j<{ roots: MediaRoot[] }>)
    .then((r) => r.roots ?? []);
export const browse = (path: string) =>
  fetchWithTimeout(apiUrl(`/api/browse?path=${encodeURIComponent(path)}`), {
    credentials: "include",
  })
    .then(j<{ entries: BrowseEntry[] }>)
    .then((r) => r.entries ?? []);
export const probeFile = (path: string, signal?: AbortSignal) =>
  fetchWithTimeout(apiUrl(`/api/probe-file?path=${encodeURIComponent(path)}`), {
    credentials: "include",
    signal,
  }).then(
    j<{
      codec: string;
      width: number;
      height: number;
      rotation: number;
      fps: number;
      duration_sec: number;
      bitrate: number;
      frame_count: number;
      file_size: number;
      has_audio: boolean;
    }>,
  );
// 未导入文件的缩略图帧 URL（第 1 秒）
export const fileFrameURL = (path: string) =>
  apiUrl(`/api/file-frame?path=${encodeURIComponent(path)}`);
export const sourceFrameURL = (pid: number, sid: number, sec: number) =>
  apiUrl(`/api/projects/${pid}/sources/${sid}/frame?sec=${sec}`);
// 切片51 新增 URL helper：替代 PreviewPlayer/SourcePreviewModal 中硬编码的 /files/proxy/ 路径
export async function loadReversePreview(projectId: number, clipId: number, signal: AbortSignal): Promise<Blob> {
  const response = await fetchWithTimeout(apiUrl(`/api/projects/${projectId}/clips/${clipId}/reverse-preview`), {
    method: "POST", credentials: "include", signal,
  }, 185000);
  if (!response.ok) await j(response);
  return response.blob();
}
export const proxyMediaURL = (sourceId: number, quality?: "480" | "720") =>
  apiUrl(
    quality
      ? `/files/proxy/${sourceId}_${quality}.mp4`
      : `/files/proxy/${sourceId}.mp4`,
  );
export const exportFileURL = (exportIdOrURL: number | string) =>
  apiUrl(typeof exportIdOrURL === "number" ? `/files/export/${exportIdOrURL}.mp4` : exportIdOrURL);
// 未导入文件的预览视频 URL（path 模式，经 apiUrl 拼接 apiBase，跨域场景必备）(审核 P0 修复)
export const previewFileURL = (path: string) =>
  apiUrl(`/api/preview-file?path=${encodeURIComponent(path)}`);

// 音频波形数据 (L-04)
export const getWaveform = (pid: number, sid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/sources/${sid}/waveform`), {
    credentials: "include",
  })
    .then(j<{ data: number[]; buckets: number }>)
    .then((r) => r.data ?? []);

// 手机本地上传 (L-12) — 用 XMLHttpRequest 支持上传进度
export const uploadSource = (
  pid: number,
  file: File,
  onProgress?: (pct: number) => void,
): Promise<Source> => {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.withCredentials = true; // 跨域时发送 cookie
    const fd = new FormData();
    fd.append("file", file);
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress)
        onProgress(Math.round((e.loaded / e.total) * 100));
    };
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(JSON.parse(xhr.responseText) as Source);
        } catch {
          reject(new Error("parse error"));
        }
      } else {
        // P1-7 v3.7 R3: 尝试解析后端 {"error":"..."} 响应体，让用户看到具体业务错误
        let msg = `HTTP ${xhr.status}`;
        try {
          const err = JSON.parse(xhr.responseText);
          if (err?.error) msg = err.error;
        } catch {
          /* 非 JSON 响应保持默认 */
        }
        reject(new Error(msg));
      }
    };
    xhr.onerror = () => reject(new Error("network error"));
    xhr.open("POST", apiUrl(`/api/projects/${pid}/sources/upload`));
    xhr.send(fd);
  });
};

export const setTransform = (pid: number, cid: number, t: Partial<ClipTransform>) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/transform`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify(t),
  }).then(j<{ clips: Clip[]; changed?: boolean }>);
export const setProjectFPS = (pid: number, fps: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/fps`), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ fps }),
  }).then(j<{ project_fps: number }>);
export const setAspect = (pid: number, ratio: string) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/aspect`), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ ratio }),
  }).then(j<{ ok: boolean }>);
export const copyAttrs = (pid: number, cid: number, targetClipIds: number[]) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/copy-attrs-to`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ target_clip_ids: targetClipIds }),
  }).then(j<{ clips: Clip[] }>);
export const replaceSource = (pid: number, cid: number, sourceId: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/replace`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ source_id: sourceId }),
  }).then(j<{ clips: Clip[] }>);
export const setSpeed = (pid: number, cid: number, speed: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/speed`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ speed }),
  }).then(j<{ clips: Clip[] }>);
export const setVolume = (
  pid: number,
  cid: number,
  volume: number,
  muted: boolean,
) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/volume`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ volume, muted }),
  }).then(j<{ clips: Clip[] }>);
export const batchDeleteClips = (pid: number, ids: number[]) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/batch-delete`), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ ids }),
  }).then(j<{ clips: Clip[]; deleted: number }>);
export const getProject = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}`), {
    credentials: "include",
  }).then(j<Project>);
export const renameProject = (pid: number, name: string, epoch: string) =>
  withEditEpoch(epoch, () =>
    fetchWithTimeout(apiUrl(`/api/projects/${pid}/rename`), {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      credentials: "include",
      body: JSON.stringify({ name }),
    }).then(j<{ ok: boolean }>),
  );
export const duplicateProject = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/duplicate`), {
    method: "POST",
    credentials: "include",
  }).then(j<Project>);
export const deleteProject = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}`), {
    method: "DELETE",
    credentials: "include",
  }).then(j<{ ok: boolean; archived: boolean }>);
export const restoreProject = (pid: number) =>
  post(apiUrl(`/api/projects/${pid}/restore`)).then(j<{ ok: boolean; archived: boolean }>);
export const renameExport = (eid: number, name: string) =>
  fetchWithTimeout(apiUrl(`/api/exports/${eid}/rename`), {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ name }),
  }).then(j<{ file: string; display_name: string }>);

// 冻结帧：在指定帧处插入冻结帧片段，返回更新后的 clips
export const freezeClip = (pid: number, cid: number, frame: number, durationSec?: number) =>
  post(apiUrl(`/api/projects/${pid}/clips/${cid}/freeze`), { frame, duration_sec: durationSec }).then(
    j<{ clips: Clip[]; warning?: string }>,
  );

// 反向播放：设置片段反向播放标志，返回更新后的 clips
export const setReverse = (pid: number, cid: number, reverse: boolean) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/reverse`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ reverse }),
  }).then(j<{ clips: Clip[] }>);

// 标记点 CRUD
export type HistoryList<T> = T[] & { readonly historyMeta?: Partial<HistoryMeta> };

function historyList<T>(items: T[], result: Partial<HistoryMeta>): HistoryList<T> {
  return Object.defineProperty(items, "historyMeta", {
    value: { protocol: result.protocol, edit_version: result.edit_version, history_epoch: result.history_epoch },
  });
}

export const listMarkers = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/markers`), {
    credentials: "include",
  })
    .then(j<Partial<HistoryMeta> & { markers: Marker[] }>)
    .then((r) => historyList(r.markers ?? [], r));
export const addMarker = (
  pid: number,
  position_sec: number,
  label: string,
  color: string,
) =>
  post(apiUrl(`/api/projects/${pid}/markers`), {
    position_sec,
    label,
    color,
  }).then(j<Marker>);
export const deleteMarker = (pid: number, mid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/markers/${mid}`), {
    method: "DELETE",
    credentials: "include",
  }).then(j<{ ok: boolean }>);

// 关键帧 CRUD
export const listKeyframes = (pid: number, cid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/clips/${cid}/keyframes`), {
    credentials: "include",
  })
    .then(j<Partial<HistoryMeta> & { keyframes: Keyframe[] }>)
    .then((r) => historyList(r.keyframes ?? [], r));
export const addKeyframe = (
  pid: number,
  cid: number,
  property: string,
  time_sec: number,
  value: number,
  easing: string = "linear",
) =>
  post(apiUrl(`/api/projects/${pid}/clips/${cid}/keyframes`), {
    property,
    time_sec,
    value,
    easing,
  }).then(j<Keyframe>);
export const updateKeyframe = (
  pid: number,
  kid: number,
  value?: number,
  easing?: string,
  timeSec?: number,
) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/keyframes/${kid}`), {
    method: "PATCH",
    headers: { "Content-Type": "application/json" },
    credentials: "include",
    body: JSON.stringify({ value, easing, time_sec: timeSec }),
  }).then(j<{ ok: boolean }>);
export const deleteKeyframe = (pid: number, kid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/keyframes/${kid}`), {
    method: "DELETE",
    credentials: "include",
  }).then(j<{ ok: boolean }>);

// AI 计划条目 (L-06 AI 策略计划生成)
// action: split(分割) / delete(删除) / transform(变换) / speed(调速)
// clip_id: 目标片段的稳定 ID（优先于 clip_index，F2 修复：避免编辑后下标漂移）
// clip_index: 旧版兼容字段，目标片段在时间线中的索引
// at_sec: split 时的分割点(秒)，相对于片段起始
// fields: transform 时的属性键值表
// speed: speed 时的目标速度
export interface AIPlanItem {
  action: "split" | "delete" | "transform" | "speed";
  clip_id?: number;
  clip_index: number;
  at_sec?: number;
  fields?: Record<string, number>;
  speed?: number;
}

// AI 计划：plan_json 是序列化的 {version, items} 字符串
// v5.20 P2-Perf-1: status 新增 'generating'（异步生成中）/ 'failed'（生成失败）；
// last_error 字段记录异步生成失败原因，前端展示「重试」提示。
export interface AIPlan {
  id: number;
  project_id: number;
  plan_json: string;
  status: "pending" | "applied" | "rejected" | "generating" | "failed";
  created_at: string;
  last_error?: string;
}

// v5.20 P2-Perf-1: generateAIPlan 立即返回 {id, status}，不等待 LLM 完成。
// 后台 goroutine 完成后通过 getAIPlanStatus 轮询获取最终状态。
export interface AIPlanGenerationHandle {
  id: number;
  status: "generating";
}

// 解析 plan_json 为 AIPlanItem[]，失败返回空数组
export function parsePlanItems(planJSON: string): AIPlanItem[] {
  try {
    const parsed = JSON.parse(planJSON);
    return Array.isArray(parsed?.items) ? parsed.items : [];
  } catch {
    return [];
  }
}

// 操作日志条目 (L-07 AI操作日志基础)
export interface UserAction {
  id: number;
  project_id: number;
  action_type: string;
  clip_id: number;
  params_json: string;
  created_at: string;
  session_id?: string;
  suggested_by_ai?: boolean;
  before_state?: string;
  after_state?: string;
}
// 操作摘要
export interface ActionSummary {
  total: number;
  by_type: Record<string, number>;
  top_actions: UserAction[];
}

export const listActions = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/actions`), {
    credentials: "include",
  })
    .then(j<{ actions: UserAction[] }>)
    .then((r) => r.actions ?? []);
export const getActionSummary = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/actions/summary`), {
    credentials: "include",
  }).then(j<ActionSummary>);
// 操作时间轴：按时间排序的全部操作（用于时间轴可视化）
export const getActionTimeline = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/actions/timeline`), {
    credentials: "include",
  })
    .then(j<{ actions: UserAction[] }>)
    .then((r) => r.actions ?? []);

// 导出报告：采纳率 + 操作分布 + 编辑时长 + 总操作数（导出完成后展示）
export interface ActionReport {
  adoption: AdoptionRate;
  action_distribution: Record<string, number>;
  edit_duration_sec: number;
  total_actions: number;
}
export const getActionReport = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/actions/report`), {
    credentials: "include",
  }).then(j<ActionReport>);

// AI 计划 CRUD (L-06)
export const listAIPlans = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/ai-plans`), {
    credentials: "include",
  })
    .then(j<{ plans: AIPlan[] }>)
    .then((r) => r.plans ?? []);
// v5.20 P2-Perf-1: generateAIPlan 异步任务化——POST 仅预创建 ai_plans 记录，
// 立即返回 {id, status:'generating'}（10s 超时足够）；前端轮询 getAIPlanStatus 获取最终状态。
export const generateAIPlan = (pid: number) =>
  post(apiUrl(`/api/projects/${pid}/ai-plans/generate`), undefined, 10000).then(
    j<AIPlanGenerationHandle>,
  );
// v5.20 P2-Perf-1: 查询异步生成进度，返回完整 AIPlan（含 status / plan_json / last_error）。
export const getAIPlanStatus = (pid: number, planId: number) =>
  fetchWithTimeout(
    apiUrl(`/api/projects/${pid}/ai-plans/${planId}`),
    { credentials: "include" },
    5000,
  ).then(j<AIPlan>);
// v5.21 PERF-4: 轻量状态轮询端点，仅返回 { status, last_error? }（不含 plan_json，< 100 字节）。
// 前端 2s 轮询使用此端点减少带宽与 JSON 解析开销；完成时再调 getAIPlanStatus 获取完整 plan_json 一次。
// 支持 AbortSignal：unmount 或重新点击「生成」时立即 abort，不等当前 2s sleep 完成。
export interface AIPlanLightweightStatus {
  status: "pending" | "applied" | "rejected" | "generating" | "failed";
  last_error?: string;
}
export const getAIPlanLightweightStatus = (
  pid: number,
  planId: number,
  signal?: AbortSignal,
) =>
  fetchWithTimeout(
    apiUrl(`/api/projects/${pid}/ai-plans/${planId}/status`),
    { credentials: "include", signal },
    5000,
  ).then(j<AIPlanLightweightStatus>);
export const applyAIPlan = (pid: number, planId: number) =>
  post(apiUrl(`/api/projects/${pid}/ai-plans/${planId}/apply`)).then(
    j<{
      clips?: Clip[];
      skipped?: Array<{
        item_index: number;
        clip_index: number;
        reason: string;
      }>;
    }>,
  );
export const rejectAIPlan = (pid: number, planId: number) =>
  post(apiUrl(`/api/projects/${pid}/ai-plans/${planId}/reject`)).then(
    j<{ ok: boolean }>,
  );
// v5.21 SEC-4 + PERF-3: 手动触发 ai_plans 表清理（删除 applied/rejected/failed 终态记录）。
// keep_days 可选，默认 7；返回 {deleted: N}。
export const cleanupAIPlans = (keepDays?: number) =>
  post(
    apiUrl("/api/storage/cleanup-ai-plans"),
    keepDays !== undefined ? { keep_days: keepDays } : undefined,
  ).then(j<{ deleted: number }>);

// AI 学习剪辑策略 (L-05)：根据用户历史操作模式生成个性化建议
// suggestion_type: split/delete/keep/rotate/zoom 5 类
// status: pending(待处理) / accepted(已采纳) / rejected(已拒绝)
export interface AISuggestion {
  id: number;
  project_id: number;
  clip_id: number;
  suggestion_type:
    | "suggest_split"
    | "suggest_delete"
    | "suggest_keep"
    | "suggest_rotate"
    | "suggest_zoom";
  time_sec?: number;
  status: "pending" | "accepted" | "rejected";
  created_at: string;
}

// AI 建议结果：API 返回的单条建议，前端用于展示气泡
export interface AISuggestionResult {
  suggestion_id?: number; // suggest_keep 类型时后端不返回此字段
  type: string; // 与 AISuggestion.suggestion_type 一致
  at_sec?: number; // split 时的分割点(秒)
  message: string; // 给用户看的中文描述
}

// AI 建议采纳率：用于在操作摘要面板展示 AI 学习效果
export interface AdoptionRate {
  total: number;
  accepted: number;
  rejected: number;
  pending: number;
  rate: number; // accepted/total
}

// 获取当前片段的 AI 建议（按 clip_id 查询）
export const getAISuggestion = (pid: number, clipId: number) =>
  fetchWithTimeout(
    apiUrl(`/api/projects/${pid}/ai-suggestion?clip_id=${clipId}`),
    { credentials: "include" },
  ).then(j<AISuggestionResult>);
// 采纳建议：后端记录 status=accepted
export const acceptAISuggestion = (pid: number, suggestionId: number) =>
  post(
    apiUrl(`/api/projects/${pid}/ai-suggestion/${suggestionId}/accept`),
  ).then(j<void>);
// 拒绝建议：后端记录 status=rejected
export const rejectAISuggestion = (pid: number, suggestionId: number) =>
  post(
    apiUrl(`/api/projects/${pid}/ai-suggestion/${suggestionId}/reject`),
  ).then(j<void>);
// 获取采纳率：路径用 /adoption 避免与 :sid 路由冲突
export const getAdoptionRate = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/ai-suggestion/adoption`), {
    credentials: "include",
  }).then(j<AdoptionRate>);

// 缺失素材条目
export interface MissingItem {
  source_id: number;
  path: string;
}
// 孤儿文件条目（切片42 扩展：含 id 供删除用，duration_sec/codec/width/height 供展示）
// v3.8 FE-V38-001: size 改为可选——后端 Source 结构体无 size 字段，之前声明为非可选导致类型幻觉
export interface OrphanItem {
  id: number;
  path: string;
  display_name?: string;
  size?: number;
  duration_sec?: number;
  codec?: string;
  width?: number;
  height?: number;
}
// 素材处理进度 WS 消息：后端 pubProgress 发送 {source_id, phase, status}
/** v5.16: 导入仍用三字段；导出扩展 export_id/progress/eta…（phase==="export"） */
export interface ProgressMsg {
  project_id?: number;
  source_id: number;
  phase: string;
  status: string;
  export_id?: number;
  progress?: number;
  preparing?: boolean;
  eta?: string;
  retry_count?: number;
  error_code?: string;
  error_message?: string;
}

export type OpenProjectResult = { ok: boolean; holder?: string; started_at?: string };

export const openProject = async (pid: number, force?: boolean, signal?: AbortSignal): Promise<OpenProjectResult> => {
  const path = `/api/projects/${pid}/open${force ? "?force=true" : ""}`;
  const res = await fetchWithTimeout(apiUrl(path), {
    method: "POST", credentials: "include", signal,
  }, 10_000);
  if (res.status !== 409) return j<OpenProjectResult>(res);
  const body = await res.json().catch(() => ({}));
  const started = typeof body?.started_at === "string" && Number.isFinite(Date.parse(body.started_at));
  return { ok: false, holder: "另一台设备", started_at: started ? body.started_at : undefined };
};
// 关闭项目：释放会话锁（卸载时调用）
export const closeProject = (pid: number) =>
  post(apiUrl(`/api/projects/${pid}/close`)).then(j<{ ok: boolean }>);

// F-07 源重链：将缺失/失败的源指向新路径，后端校验规格匹配后更新
export const relinkSource = (pid: number, sid: number, newPath: string) =>
  post(apiUrl(`/api/projects/${pid}/sources/${sid}/relink`), {
    new_path: newPath,
  }, 65_000).then(j<{ ok: boolean }>);

export type HealthStatus = {
  ok: boolean;
  encoder?: string;
  encoder_4k?: string;
  proxy_encoder?: string;
  data_directory?: {
    writable: boolean;
    publication?: boolean;
    upload_publication?: boolean;
    export_publication?: boolean;
    keyframe_export?: boolean;
    xattrs: boolean;
  };
};

export const health = (signal?: AbortSignal, checkStorage = false): Promise<HealthStatus> =>
  fetchWithTimeout(apiUrl(checkStorage ? "/health?check_storage=1" : "/health"), { credentials: "include", signal })
    .then(j<HealthStatus>)
    .catch(() => ({ ok: false }));
export const listMissing = (pid: number) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/missing`), {
    credentials: "include",
  })
    .then(j<{ missing: MissingItem[] }>)
    .then((r) => r.missing ?? []);
export const getStorage = (pid?: number) =>
  fetchWithTimeout(apiUrl(`/api/storage${pid ? `?project_id=${pid}` : ""}`), {
    credentials: "include",
  }).then(
    j<{
      free_ratio: number;
      low: boolean;
      orphans?: OrphanItem[];
      orphan_cleanup?: OrphanCleanupReceipt[];
      disk_alert_threshold_bytes?: number;
      disk_free_low?: boolean;
      disk_free_percent?: number;
    }>,
  );
export type OrphanCleanupReceipt = {
  source_id: number;
  outcome: "deleted" | "protected" | "missing" | "pending" | "failed";
  reason?: string;
  removed: number;
};
export type OrphanCleanupResult = {
  cleanup_outcome: OrphanCleanupReceipt["outcome"];
  cleanup_reason?: string;
  record_removed: boolean;
};
export const deleteOrphanSource = (pid: number, sid: number, path: string) =>
  fetchWithTimeout(apiUrl(`/api/projects/${pid}/orphans/${sid}`), {
    method: "DELETE",
    credentials: "include",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ confirm: true, path }),
  }).then(j<OrphanCleanupResult>);

// v5.10: 存储配额管理 — 分类统计详情 + 手动清理触发

// StorageCategory 分类标识，与后端 diskstat.CategoryXxx 常量对齐
export type StorageCategory =
  | "proxy"
  | "strip"
  | "frames"
  | "file_frames"
  | "waveform"
  | "export"
  | "uploads"
  | "other";

// StorageDetails /api/storage/details 返回结构
export type StorageDetails = {
  transfer_recovery_pending?: number;
  total_bytes: number;
  free_bytes: number;
  disk_total_bytes: number;
  by_category: Record<StorageCategory, number>;
  count_by_category: Record<StorageCategory, number>;
  storage_quota_bytes: number;
  min_free_bytes: number;
  cleanup_threshold_bytes: number;
  emergency?: boolean; // 剩余空间低于 min_free_bytes 时为 true
  quota_usage_ratio?: number; // 配额启用时的使用率（0-1）
  // v5.11 P-06 新增：磁盘剩余空间告警 banner 字段
  disk_alert_threshold_bytes?: number; // 告警阈值（字节），0=禁用告警
  disk_free_low?: boolean; // 当前剩余空间是否低于阈值
  disk_free_percent?: number; // 剩余空间百分比（0-100，2 位小数）
};

// CleanupResult /api/storage/cleanup 返回结构（与后端 cleanup.Result 对齐）
export type CleanupResult = {
  deleted_files: number;
  freed_bytes: number;
  protected_files?: number;
  pending_files?: number;
  failed_files?: number;
  upload_staging_deferred?: boolean;
  emergency_mode: boolean;
  categories: Record<string, { deleted: number; bytes: number }>;
  skipped?: boolean;
  reason?: string;
};

// getStorageDetails 拉取 dataDir 各分类占用详情与配额信息 (v5.10)。
export const getStorageDetails = () =>
  fetchWithTimeout(apiUrl("/api/storage/details"), {
    credentials: "include",
  }).then(j<StorageDetails>);

// cleanupStorage 手动触发 LRU 清理 (v5.10)。
// targetGB 可选：清理到目标占用 GB；未指定则用配置的 cleanup_threshold_gb。
// v5.10.1 P1-FE-1: 后端清理可能耗时较长（filepath.Walk + 多次 os.Remove），
// 后端 HTTP 超时为 2min，前端需对齐避免大仓库清理时 30s 默认超时"假失败"。
// v5.11.1 P1-FE-1 修复：前端超时从 120s 提升至 130s，避免与后端 120s 边界竞态
// （前端先 abort 后端仍可能成功导致 UI 显示失败但实际清理已执行）。
export const cleanupStorage = (targetGB?: number) =>
  post(
    apiUrl("/api/storage/cleanup"),
    { confirm: true, target_gb: targetGB },
    130000,
  ).then(j<CleanupResult>);

// v5.12 P-06: 转移功能类型定义
// StorageTransferCategory 可转移分类，与后端 diskstat.CategoryXxx 对齐
// v5.12.1 P1-doc-1 修复：对齐规格文档 4 类（不含 file_frames）
export type StorageTransferCategory = "proxy" | "strip" | "waveform" | "frames";

// StorageTransferResult /api/storage/transfer 返回结构（与后端 handler 响应体对齐）
// v5.12.1 新增 updated_sources / db_update_error 字段（对齐规格文档 §2.4 + 后端事务化更新）
// v5.13 P2-1: 新增 failed_files_truncated 字段消费（后端 v5.12.2 已实现，超 1000 条截断计数）
export type StorageTransferResult = {
  status?: "completed" | "partial" | "canceled" | "recovery_pending";
  canceled?: boolean;
  recovery_pending?: boolean;
  failure_code?: string;
  operation_id?: string;
  transferred_files: number;
  transferred_bytes: number;
  freed_bytes?: number;
  failed_files: string[];
  // failed_files_truncated 表示 failed_files 数组因超过 1000 项上限被截断的数量；
  // 0 或 undefined 表示无截断；> 0 时前端应在 toast 中追加「(已截断 N 条)」提示用户。
  failed_files_truncated?: number;
  updated_sources: number;
  db_update_error: boolean;
};

// transferStorage 手动转移 dataDir/<category> 下文件到 target_dir/<category>/ (v5.12 P-06)。
// 用户主动触发（符合 P-06「手动清理」要求）；转移非删除，文件保留在 target_dir。
// 同一次界面操作的所有分类共用 operationId。转移保持连接，用户可主动取消。
export const transferStorage = (
  category: StorageTransferCategory,
  targetDir: string,
  operationId?: string,
) =>
  post(
    apiUrl("/api/storage/transfer"),
    { category, target_dir: targetDir, operation_id: operationId },
    null,
  ).then(j<StorageTransferResult>);

// cancelTransferStorage 按 operationId 取消整次转移，重复发送取消信号是幂等的。
// 当前分类的响应报告已提交资产和取消结果。未传 ID 时以服务端当前进行的转移为准。
export const cancelTransferStorage = (operationId?: string) =>
  post(apiUrl("/api/storage/transfer/cancel"), { operation_id: operationId }, 10000).then(
    j<{ ok: boolean; canceled: boolean }>,
  );

export function connectProgress(
  pid: number,
  onMsg: (m: ProgressMsg) => void,
  onOpen?: () => void,
  onAuthFail?: () => void,
  syncOnFirstOpen = false,
  onRetriesExhausted?: () => void,
): () => void {
  let ws: WebSocket | null = null;
  let closed = false;
  let reconnectTimer: ReturnType<typeof setTimeout> | null = null;
  let retryCount = 0;
  const MAX_RETRY = 10;
  let firstOpen = true;
  let everOpened = false; // P1-10 v3.7 R3: 记录是否曾成功连接，用于区分鉴权失败与网络中断

  const connect = () => {
    reconnectTimer = null;
    if (closed) return;
    if (retryCount >= MAX_RETRY) {
      console.warn("WS reconnect gave up after", MAX_RETRY, "attempts");
      onRetriesExhausted?.();
      return;
    }
    const wsBase = (apiBase || location.origin).replace(/^http/, "ws");
    const socket = new WebSocket(`${wsBase}/ws/progress?project_id=${pid}`);
    ws = socket;
    const active = () => !closed && ws === socket;
    socket.onmessage = (e) => {
      if (!active()) return;
      try {
        onMsg(JSON.parse(e.data));
      } catch {
        // 忽略解析错误
      }
    };
    socket.onopen = () => {
      if (!active()) return;
      everOpened = true;
      retryCount = 0;
      // P2-1 v3.6: 首次连接不触发（mount 时已有 refresh），重连后触发补偿刷新以追回断连期间错过的终态消息
      if (!firstOpen || syncOnFirstOpen) onOpen?.();
      firstOpen = false;
    };
    socket.onclose = (ev) => {
      if (!active()) return;
      ws = null;
      // P1-10 v3.7 R3: 首次连接从未 open 就因服务端拒绝而关闭(close code 1008=policy violation/鉴权失败)
      // → 判定为鉴权/权限错误，停止重连。其他首次失败（如网络瞬断）仍走指数退避重连。
      // ev.code === 1008 是服务端主动发送的明确拒绝码（后端若实现可直接使用）；
      // 旧测试可能不传 ev，需用 ?. 兜底并走原重连路径。
      if (!everOpened && ev?.code === 1008) {
        console.warn(
          "WS closed by server policy (code 1008), stopping retries",
        );
        onAuthFail?.();
        return;
      }
      if (retryCount >= MAX_RETRY) return;
      const delay = Math.min(1000 * Math.pow(2, retryCount), 30000);
      retryCount++;
      reconnectTimer = setTimeout(connect, delay);
    };
    socket.onerror = () => {
      if (active()) socket.close();
    };
  };
  connect();

  return () => {
    closed = true;
    if (reconnectTimer) clearTimeout(reconnectTimer);
    ws?.close();
  };
}
