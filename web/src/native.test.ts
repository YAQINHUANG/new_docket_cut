// v1.6 L-11 原生增强 helper 测试（切片53 TDD）
// Vitest mock 策略（F-1.4）：vi.mock 所有 @capacitor/* 模块 + vi.hoisted 变量控制 isNativePlatform
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { isNativePlatform, hapticLight, pickVideoFromGallery, getNativePref, setNativePref, removeNativePref } from './native';

// vi.hoisted 创建可变变量（vi.mock 工厂函数在 hoist 阶段执行，需用 hoisted 变量）
const mockState = vi.hoisted(() => ({
  isNative: false,
  hapticsImpact: vi.fn(),
  cameraChoose: vi.fn(),
  preferencesGet: vi.fn(),
  preferencesSet: vi.fn(),
  preferencesRemove: vi.fn(),
}));

// mock @capacitor/core：isNativePlatform 由 mockState.isNative 控制
vi.mock('@capacitor/core', () => ({
  Capacitor: {
    isNativePlatform: () => mockState.isNative,
  },
}));

// mock @capacitor/haptics：Haptics.impact 由 mockState.hapticsImpact 控制
vi.mock('@capacitor/haptics', () => ({
  Haptics: { impact: mockState.hapticsImpact },
  ImpactStyle: { Light: 'LIGHT' },
}));

// mock @capacitor/camera：Camera.chooseFromGallery 由 mockState.cameraChoose 控制
vi.mock('@capacitor/camera', () => ({
  Camera: { chooseFromGallery: mockState.cameraChoose },
  MediaTypeSelection: { Photo: 0, Video: 1, All: 2 },
}));

// mock @capacitor/preferences：get/set/remove 由 mockState 控制
vi.mock('@capacitor/preferences', () => ({
  Preferences: {
    get: mockState.preferencesGet,
    set: mockState.preferencesSet,
    remove: mockState.preferencesRemove,
  },
}));

describe('native.ts helper（v1.6 L-11）', () => {
  beforeEach(() => {
    // 每个测试前重置 mock 状态
    mockState.isNative = false;
    mockState.hapticsImpact.mockClear();
    mockState.cameraChoose.mockClear();
    mockState.preferencesGet.mockClear();
    mockState.preferencesSet.mockClear();
    mockState.preferencesRemove.mockClear();
    // 清空 localStorage
    localStorage.clear();
  });

  afterEach(() => {
    // 恢复 navigator.vibrate（若被测试覆盖）
    vi.restoreAllMocks();
  });

  // 1. 浏览器环境 isNativePlatform 返回 false
  it('TestIsNativePlatformReturnsFalseInBrowser: 浏览器环境返回 false', () => {
    mockState.isNative = false;
    expect(isNativePlatform()).toBe(false);
  });

  // 2. 浏览器环境 hapticLight 降级调用 navigator.vibrate
  it('TestHapticLightFallsBackToVibrateInBrowser: 浏览器环境调用 navigator.vibrate(10)', async () => {
    mockState.isNative = false;
    const vibrateSpy = vi.fn();
    Object.defineProperty(navigator, 'vibrate', { value: vibrateSpy, configurable: true, writable: true });
    await hapticLight();
    expect(vibrateSpy).toHaveBeenCalledWith(10);
    expect(mockState.hapticsImpact).not.toHaveBeenCalled();
  });

  // 3. navigator.vibrate 不存在时 hapticLight 不报错（外层 try/catch）
  it('TestHapticLightSilentWhenVibrateUnsupported: navigator.vibrate 不存在时不报错', async () => {
    mockState.isNative = false;
    // 删除 navigator.vibrate
    Object.defineProperty(navigator, 'vibrate', { value: undefined, configurable: true, writable: true });
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    // 不应抛出异常
    await expect(hapticLight()).resolves.toBeUndefined();
    // vibrate 不存在时静默降级，不应调用 console.warn（因内层 try/catch 已处理）
    expect(warnSpy).not.toHaveBeenCalled();
  });

  // 4. 浏览器环境 pickVideoFromGallery 返回 null（降级到 input file）
  it('TestPickVideoFromGalleryReturnsNullInBrowser: 浏览器环境返回 null', async () => {
    mockState.isNative = false;
    const result = await pickVideoFromGallery();
    expect(result).toBeNull();
    expect(mockState.cameraChoose).not.toHaveBeenCalled();
  });

  // 5. 浏览器环境 getNativePref 读取 localStorage
  it('TestGetNativePrefReadsLocalStorageInBrowser: 浏览器环境读取 localStorage', async () => {
    mockState.isNative = false;
    localStorage.setItem('testKey', 'testValue');
    const result = await getNativePref('testKey');
    expect(result).toBe('testValue');
    expect(mockState.preferencesGet).not.toHaveBeenCalled();
  });

  // 6. 浏览器环境 setNativePref 写入 localStorage
  it('TestSetNativePrefWritesLocalStorageInBrowser: 浏览器环境写入 localStorage', async () => {
    mockState.isNative = false;
    await setNativePref('testKey', 'testValue');
    expect(localStorage.getItem('testKey')).toBe('testValue');
    expect(mockState.preferencesSet).not.toHaveBeenCalled();
  });

  // 7. 浏览器环境 removeNativePref 删除 localStorage
  it('TestRemoveNativePrefDeletesLocalStorageInBrowser: 浏览器环境删除 localStorage', async () => {
    mockState.isNative = false;
    localStorage.setItem('testKey', 'testValue');
    await removeNativePref('testKey');
    expect(localStorage.getItem('testKey')).toBeNull();
    expect(mockState.preferencesRemove).not.toHaveBeenCalled();
  });

  // 8. 原生环境 hapticLight 调用 Haptics.impact（mock isNativePlatform 返回 true）
  it('TestHapticLightCallsHapticsInNative: 原生环境调用 Haptics.impact', async () => {
    mockState.isNative = true;
    const vibrateSpy = vi.fn();
    Object.defineProperty(navigator, 'vibrate', { value: vibrateSpy, configurable: true, writable: true });
    await hapticLight();
    expect(mockState.hapticsImpact).toHaveBeenCalledWith({ style: 'LIGHT' });
    expect(vibrateSpy).not.toHaveBeenCalled();
  });

  // === 原生分支测试（审核 P1-1/P1-2/P1-3 补充）===

  // 9. 原生环境 pickVideoFromGallery 成功返回 Blob
  it('TestPickVideoFromGalleryReturnsBlobInNative: 原生环境成功返回 Blob', async () => {
    mockState.isNative = true;
    const mockBlob = new Blob(['video-data'], { type: 'video/mp4' });
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockResolvedValue({
      ok: true,
      blob: () => Promise.resolve(mockBlob),
    } as Response);
    const result = await pickVideoFromGallery();
    expect(result).toBeInstanceOf(Blob);
    expect(result).toBe(mockBlob);
    expect(mockState.cameraChoose).toHaveBeenCalledWith({
      mediaType: 1, // MediaTypeSelection.Video
      allowMultipleSelection: false,
    });
    fetchSpy.mockRestore();
  });

  // 10. 原生环境 pickVideoFromGallery 用户取消返回 null
  it('TestPickVideoFromGalleryReturnsNullWhenUserCancel: 原生环境用户取消返回 null', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({ results: [] });
    const result = await pickVideoFromGallery();
    expect(result).toBeNull();
  });

  // 11. 原生环境 pickVideoFromGallery 权限拒绝返回 null
  it('TestPickVideoFromGalleryReturnsNullOnPermissionDenied: 权限拒绝返回 null', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockRejectedValue(new Error('Permission denied'));
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const result = await pickVideoFromGallery();
    expect(result).toBeNull();
    expect(warnSpy).toHaveBeenCalled();
  });

  // 12. 原生环境 pickVideoFromGallery fetch 失败返回 null
  it('TestPickVideoFromGalleryReturnsNullOnFetchFail: fetch 失败返回 null', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({ ok: false } as Response);
    const result = await pickVideoFromGallery();
    expect(result).toBeNull();
  });

  // 13. 原生环境 getNativePref 读取 Preferences
  it('TestGetNativePrefReadsPreferencesInNative: 原生环境读取 Preferences', async () => {
    mockState.isNative = true;
    mockState.preferencesGet.mockResolvedValue({ value: 'nativeValue' });
    const result = await getNativePref('apiBase');
    expect(result).toBe('nativeValue');
    expect(mockState.preferencesGet).toHaveBeenCalledWith({ key: 'apiBase' });
  });

  // 14. 原生环境 setNativePref 写入 Preferences
  it('TestSetNativePrefWritesPreferencesInNative: 原生环境写入 Preferences', async () => {
    mockState.isNative = true;
    await setNativePref('apiBase', 'nativeValue');
    expect(mockState.preferencesSet).toHaveBeenCalledWith({ key: 'apiBase', value: 'nativeValue' });
  });

  // 15. 原生环境 removeNativePref 删除 Preferences
  it('TestRemoveNativePrefDeletesPreferencesInNative: 原生环境删除 Preferences', async () => {
    mockState.isNative = true;
    await removeNativePref('apiBase');
    expect(mockState.preferencesRemove).toHaveBeenCalledWith({ key: 'apiBase' });
  });

  // 16. 原生环境 hapticLight 桥接失败时 console.warn 不抛错
  it('TestHapticLightWarnsOnNativeBridgeFail: 原生桥接失败时 console.warn 不抛错', async () => {
    mockState.isNative = true;
    mockState.hapticsImpact.mockRejectedValue(new Error('bridge failed'));
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    await expect(hapticLight()).resolves.toBeUndefined();
    expect(warnSpy).toHaveBeenCalledWith(expect.stringContaining('hapticLight failed:'), expect.any(Error));
  });
});
