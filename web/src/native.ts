// v1.6 L-11 原生增强 helper（切片53）
// v1.7 切片56 修复：P1-PERF-1 hapticLight 模块缓存 / P1-PERF-5 浏览器 no-op / P2-SEC-1 日志脱敏 / P2-SEC-3 webPath 协议校验
// 提供平台判断 + 触觉反馈 + 文件选择器 + 后端地址持久化的运行时抽象
// 核心原则：PWA 行为不变，原生增强通过 isNativePlatform() 运行时判断按需启用
import { Capacitor } from '@capacitor/core';

// 平台判断：浏览器返回 false，原生壳返回 true
export const isNativePlatform = (): boolean => {
  try {
    return Capacitor.isNativePlatform();
  } catch {
    return false; // 桥接异常时安全降级到浏览器模式
  }
};

// P1-PERF-1: 缓存动态 import 结果，避免每次 hapticLight 调用都重新加载模块
let hapticsModulePromise: Promise<typeof import('@capacitor/haptics')> | null = null;
function getHapticsModule(): Promise<typeof import('@capacitor/haptics')> {
  if (!hapticsModulePromise) {
    // v1.7 切片58: 审核 P2-1 修复，reject 时清除缓存允许重试
    hapticsModulePromise = import('@capacitor/haptics').catch((e) => {
      hapticsModulePromise = null;
      throw e;
    });
  }
  return hapticsModulePromise;
}

// 触觉反馈：原生壳用 Haptics，浏览器降级到 navigator.vibrate
// 外层 try/catch 捕获原生桥接失败（P-3.1），fire-and-forget 调用方不 await
export async function hapticLight(): Promise<void> {
  try {
    if (isNativePlatform()) {
      const { Haptics, ImpactStyle } = await getHapticsModule();
      await Haptics.impact({ style: ImpactStyle.Light });
    } else {
      try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }
    }
  } catch (e) {
    // P2-SEC-1: 日志脱敏，仅记录错误类型避免泄露桥接细节到 logcat
    const errType = e instanceof Error ? e.name : typeof e;
    console.warn('hapticLight failed:', errType);
  }
}

// 文件选择器：原生壳用 Camera.chooseFromGallery 访问相册视频，浏览器降级到 <input type="file">
// 完整 try/catch 覆盖：用户取消（UserCanceledException）/ 权限拒绝 / fetch 失败（P-3.2）
// 注意：Capacitor 8.1+ Camera API 用 chooseFromGallery（getPhoto/pickImages 已废弃，无 pickVideo）
// 安全：错误日志仅记录错误类型，不打印完整错误对象避免泄露 webPath/权限名到 logcat（审核 P1-3）
// P2-SEC-3: webPath 协议白名单校验，防止恶意 schema 注入。
// Android 的 webPath 来自 bridge.localUrl（当前为 https://localhost），
// 仅为兼容旧壳保留 loopback HTTP，禁止任意远程 HTTP。
const ALLOWED_WEBPATH_SCHEMES = ['https:', 'capacitor:', 'blob:'];
const LOOPBACK_HTTP_HOSTS = new Set(['localhost', '127.0.0.1', '[::1]']);
const PICK_VIDEO_FETCH_TIMEOUT_MS = 30_000;
const MAX_PICK_VIDEO_BYTES = 500 * 1024 * 1024;
const GALLERY_CANCEL_ERROR_CODES = new Set(['OS-PLUG-CAMR-0020']);
type GalleryPickErrorHandler = (message: string) => void;

class GallerySizeLimitError extends Error {
  constructor() {
    super('gallery video exceeds client size limit');
    this.name = 'GallerySizeLimitError';
  }
}

function reportGalleryError(onError: GalleryPickErrorHandler | undefined, message: string): void {
  onError?.(message);
}

function isAllowedGalleryUrl(rawPath: string): boolean {
  try {
    const url = new URL(rawPath);
    if (ALLOWED_WEBPATH_SCHEMES.includes(url.protocol)) return true;
    return url.protocol === 'http:' && LOOPBACK_HTTP_HOSTS.has(url.hostname.toLowerCase());
  } catch {
    return false;
  }
}

function getGalleryErrorCode(error: unknown): string | null {
  if (typeof error !== 'object' || error === null || !('code' in error)) return null;
  const code = (error as { code?: unknown }).code;
  return typeof code === 'string' ? code : null;
}

async function readGalleryResponse(res: Response): Promise<Blob> {
  const contentLength = Number(res.headers?.get('content-length') ?? '');
  if (Number.isFinite(contentLength) && contentLength > MAX_PICK_VIDEO_BYTES) {
    throw new GallerySizeLimitError();
  }

  const reader = res.body?.getReader();
  if (reader) {
    const chunks: ArrayBuffer[] = [];
    let total = 0;
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      if (!value) continue;
      total += value.byteLength;
      if (total > MAX_PICK_VIDEO_BYTES) {
        try {
          await reader.cancel();
        } catch {
          // 取消失败不覆盖超限结果，调用方仍需拒绝上传。
        }
        throw new GallerySizeLimitError();
      }
      // 复制到独立 ArrayBuffer，兼容 TypeScript 对 SharedArrayBuffer 的 BlobPart 类型约束。
      const chunk = new ArrayBuffer(value.byteLength);
      new Uint8Array(chunk).set(value);
      chunks.push(chunk);
    }
    const contentType = res.headers?.get('content-type') ?? '';
    const blob = new Blob(chunks, contentType ? { type: contentType } : undefined);
    if (blob.size > MAX_PICK_VIDEO_BYTES) {
      throw new GallerySizeLimitError();
    }
    return blob;
  }

  // 旧 WebView 若没有可读流，只在 Content-Length 已证明安全时才允许 blob；
  // 未知长度 fail-closed，避免回退到一次性读取任意大的响应。
  if (!Number.isFinite(contentLength) || contentLength < 0) {
    throw new Error('gallery response size cannot be verified');
  }
  const blob = await res.blob();
  if (blob.size > MAX_PICK_VIDEO_BYTES) {
    throw new GallerySizeLimitError();
  }
  return blob;
}

export async function pickVideoFromGallery(onError?: GalleryPickErrorHandler): Promise<Blob | null> {
  if (!isNativePlatform()) {
    return null; // 浏览器降级：调用方降级到 <input type="file">
  }
  try {
    const { Camera, MediaTypeSelection } = await import('@capacitor/camera');
    // chooseFromGallery 返回 MediaResults { results: MediaResult[] }，webPath 可用于 fetch 上传
    const result = await Camera.chooseFromGallery({
      mediaType: MediaTypeSelection.Video,
      allowMultipleSelection: false,
    });
    const video = result.results?.[0];
    if (!video) return null; // 用户取消选择
    if (!video.webPath) {
      reportGalleryError(onError, '无法读取所选相册视频。');
      return null;
    }
    // P2-SEC-3: 协议白名单校验，仅允许已知安全的 scheme
    if (!isAllowedGalleryUrl(video.webPath)) {
      console.warn('pickVideoFromGallery: invalid webPath format');
      reportGalleryError(onError, '相册视频地址不受信任，无法读取。');
      return null;
    }
    const controller = new AbortController();
    const timeoutId = setTimeout(() => controller.abort(), PICK_VIDEO_FETCH_TIMEOUT_MS);
    try {
      const res = await fetch(video.webPath, { signal: controller.signal });
      if (!res.ok) {
        reportGalleryError(onError, '读取相册视频失败，请重试。');
        return null;
      }
      let blob: Blob;
      try {
        blob = await readGalleryResponse(res);
      } catch (error) {
        if (error instanceof GallerySizeLimitError) {
          reportGalleryError(onError, '相册视频超过 500MB 上限，无法上传。');
          return null;
        }
        throw error;
      }
      if (blob.size > MAX_PICK_VIDEO_BYTES) {
        reportGalleryError(onError, '相册视频超过 500MB 上限，无法上传。');
        return null;
      }
      return blob;
    } finally {
      clearTimeout(timeoutId);
    }
  } catch (e) {
    // 用户取消/权限拒绝/网络失败统一返回 null；可恢复错误通过 UI 回调提示
    // 仅记录错误类型，避免泄露 webPath/权限名到 logcat（审核 P1-3 脱敏）
    const errType = e instanceof Error ? e.name : typeof e;
    console.warn('pickVideoFromGallery failed:', errType);
    const isGalleryCancelled = GALLERY_CANCEL_ERROR_CODES.has(getGalleryErrorCode(e) ?? '')
      || (e instanceof Error && ['UserCanceledException', 'UserCancelledException', 'CanceledException', 'CancelledException'].includes(e.name));
    if (e instanceof DOMException && e.name === 'AbortError') {
      reportGalleryError(onError, '读取相册视频超时，请重试。');
    } else if (!isGalleryCancelled) {
      reportGalleryError(onError, '读取相册视频失败，请检查权限或网络后重试。');
    }
    return null;
  }
}

// 后端地址持久化：原生壳用 Preferences，浏览器用 localStorage
// 注意：getNativePref 在浏览器环境同步返回 localStorage，原生环境异步读 Preferences
// P2-PERF-1: 浏览器分支去 async —— 用普通函数返回 Promise.resolve，避免 async 函数包装产生不必要的 microtask
// 调用方代码不变（仍 await），但浏览器分支少一次 async 上下文创建
export function getNativePref(key: string): Promise<string | null> {
  if (isNativePlatform()) {
    return (async () => {
      const { Preferences } = await import('@capacitor/preferences');
      const { value } = await Preferences.get({ key });
      return value;
    })();
  }
  // 浏览器分支：同步读取 localStorage，包装为已 resolved 的 Promise
  // P2-PERF-4: 浏览器分支同步执行，性能差异不可测量（仅启动调用一次）
  try {
    return Promise.resolve(localStorage.getItem(key));
  } catch (e) {
    console.warn("getNativePref localStorage access denied:", e instanceof Error ? e.name : typeof e);
    return Promise.resolve(null);
  }
}

// P1-PERF-5: 浏览器环境 no-op（调用方已直接操作 localStorage，避免冗余写入）
// 原生壳用 Preferences 持久化
export async function setNativePref(key: string, value: string): Promise<void> {
  if (isNativePlatform()) {
    const { Preferences } = await import('@capacitor/preferences');
    await Preferences.set({ key, value });
  }
  // 浏览器环境 no-op：调用方（SettingsPanel.save/main.tsx bootstrap）已直接操作 localStorage
}

// P1-PERF-5: 浏览器环境 no-op（调用方已直接操作 localStorage，避免冗余删除）
export async function removeNativePref(key: string): Promise<void> {
  if (isNativePlatform()) {
    const { Preferences } = await import('@capacitor/preferences');
    await Preferences.remove({ key });
  }
  // 浏览器环境 no-op：调用方已直接操作 localStorage
}

// v1.7 切片57: 状态栏沉浸式适配（L-11 阶段 3 可选增强，提前到代码层）
// overlaysWebView(true) 让内容延伸到状态栏下方，setStyle(Dark) 配合 theme-color #0a0a0a
// 浏览器 no-op，原生壳在 bootstrap 中 await 调用（启动时一次性设置）
export async function setStatusBarStyle(): Promise<void> {
  if (!isNativePlatform()) return;
  try {
    const { StatusBar, Style } = await import('@capacitor/status-bar');
    await StatusBar.setOverlaysWebView({ overlay: true });
    await StatusBar.setStyle({ style: Style.Dark });
  } catch (e) {
    const errType = e instanceof Error ? e.name : typeof e;
    console.warn('setStatusBarStyle failed:', errType);
  }
}
