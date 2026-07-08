// v1.6 L-11 原生增强 helper（切片53）
// 提供平台判断 + 触觉反馈 + 文件选择器 + 后端地址持久化的运行时抽象
// 核心原则：PWA 行为不变，原生增强通过 isNativePlatform() 运行时判断按需启用
import { Capacitor } from '@capacitor/core';

// 平台判断：浏览器返回 false，原生壳返回 true
export const isNativePlatform = (): boolean => Capacitor.isNativePlatform();

// 触觉反馈：原生壳用 Haptics，浏览器降级到 navigator.vibrate
// 外层 try/catch 捕获原生桥接失败（P-3.1），fire-and-forget 调用方不 await
export async function hapticLight(): Promise<void> {
  try {
    if (isNativePlatform()) {
      const { Haptics, ImpactStyle } = await import('@capacitor/haptics');
      await Haptics.impact({ style: ImpactStyle.Light });
    } else {
      try { navigator.vibrate?.(10); } catch { /* 不支持 vibrate 的设备忽略 */ }
    }
  } catch (e) {
    console.warn('hapticLight failed:', e);
  }
}

// 文件选择器：原生壳用 Camera.chooseFromGallery 访问相册视频，浏览器降级到 <input type="file">
// 完整 try/catch 覆盖：用户取消（UserCanceledException）/ 权限拒绝 / fetch 失败（P-3.2）
// 注意：Capacitor 8.1+ Camera API 用 chooseFromGallery（getPhoto/pickImages 已废弃，无 pickVideo）
// 安全：错误日志仅记录错误类型，不打印完整错误对象避免泄露 webPath/权限名到 logcat（审核 P1-3）
export async function pickVideoFromGallery(): Promise<Blob | null> {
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
    if (!video?.webPath) return null;
    const res = await fetch(video.webPath);
    if (!res.ok) return null;
    return await res.blob();
  } catch (e) {
    // 用户取消/权限拒绝/网络失败统一返回 null，调用方降级处理
    // 仅记录错误类型，避免泄露 webPath/权限名到 logcat（审核 P1-3 脱敏）
    const errType = e instanceof Error ? e.name : typeof e;
    console.warn('pickVideoFromGallery failed:', errType);
    return null;
  }
}

// 后端地址持久化：原生壳用 Preferences，浏览器用 localStorage
// 注意：getNativePref 在浏览器环境同步返回 localStorage，原生环境异步读 Preferences
export async function getNativePref(key: string): Promise<string | null> {
  if (isNativePlatform()) {
    const { Preferences } = await import('@capacitor/preferences');
    const { value } = await Preferences.get({ key });
    return value;
  }
  return localStorage.getItem(key);
}

export async function setNativePref(key: string, value: string): Promise<void> {
  if (isNativePlatform()) {
    const { Preferences } = await import('@capacitor/preferences');
    await Preferences.set({ key, value });
  } else {
    localStorage.setItem(key, value);
  }
}

export async function removeNativePref(key: string): Promise<void> {
  if (isNativePlatform()) {
    const { Preferences } = await import('@capacitor/preferences');
    await Preferences.remove({ key });
  } else {
    localStorage.removeItem(key);
  }
}
