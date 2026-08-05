// v1.6 L-11 原生增强 helper 测试（切片53 TDD）
// Vitest mock 策略（F-1.4）：vi.mock 所有 @capacitor/* 模块 + vi.hoisted 变量控制 isNativePlatform
import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { isNativePlatform, hapticLight, pickVideoFromGallery, getNativePref, setNativePref, removeNativePref, setStatusBarStyle } from './native';

// vi.hoisted 创建可变变量（vi.mock 工厂函数在 hoist 阶段执行，需用 hoisted 变量）
const mockState = vi.hoisted(() => ({
  isNative: false,
  hapticsImpact: vi.fn(),
  cameraChoose: vi.fn(),
  preferencesGet: vi.fn(),
  preferencesSet: vi.fn(),
  preferencesRemove: vi.fn(),
  statusBarOverlaysWebView: vi.fn(),
  statusBarSetStyle: vi.fn(),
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

// v1.7 切片57: mock @capacitor/status-bar
vi.mock('@capacitor/status-bar', () => ({
  StatusBar: {
    setOverlaysWebView: mockState.statusBarOverlaysWebView,
    setStyle: mockState.statusBarSetStyle,
  },
  Style: { Dark: 'DARK', Light: 'LIGHT', Default: 'DEFAULT' },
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
    mockState.statusBarOverlaysWebView.mockClear();
    mockState.statusBarSetStyle.mockClear();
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

  // 1b. P2-TEST-2(v1.7): isNativePlatform 桥接异常时返回 false（安全降级）
  // 场景：原生壳 Capacitor 桥接初始化失败/异常时，isNativePlatform 不应抛错，降级为 false
  it('isNativePlatform 桥接异常时返回 false（安全降级）', async () => {
    const { Capacitor } = await import('@capacitor/core');
    vi.spyOn(Capacitor, 'isNativePlatform').mockImplementation(() => { throw new Error('bridge error'); });
    expect(isNativePlatform()).toBe(false);
    vi.restoreAllMocks();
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

  // 6. 浏览器环境 setNativePref no-op（P1-PERF-5: 调用方负责 localStorage）
  it('TestSetNativePrefNoOpInBrowser: 浏览器环境 no-op，不写 localStorage 也不调 Preferences', async () => {
    mockState.isNative = false;
    await setNativePref('testKey', 'testValue');
    // 浏览器环境 no-op：不写 localStorage，也不调 Preferences
    expect(localStorage.getItem('testKey')).toBeNull();
    expect(mockState.preferencesSet).not.toHaveBeenCalled();
  });

  // 7. 浏览器环境 removeNativePref no-op（P1-PERF-5: 调用方负责 localStorage）
  it('TestRemoveNativePrefNoOpInBrowser: 浏览器环境 no-op，不删 localStorage 也不调 Preferences', async () => {
    mockState.isNative = false;
    localStorage.setItem('testKey', 'testValue');
    await removeNativePref('testKey');
    // 浏览器环境 no-op：不删 localStorage，也不调 Preferences
    expect(localStorage.getItem('testKey')).toBe('testValue');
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
      headers: new Headers({ 'content-length': String(mockBlob.size) }),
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

  it('相册取消异常不显示错误提示', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockRejectedValue(Object.assign(new Error('cancelled'), { name: 'UserCanceledException' }));
    const onError = vi.fn();
    await expect(pickVideoFromGallery(onError)).resolves.toBeNull();
    expect(onError).not.toHaveBeenCalled();
  });

  it('Capacitor 相册取消错误码不显示错误提示', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockRejectedValue({ code: 'OS-PLUG-CAMR-0020', message: 'cancelled' });
    const onError = vi.fn();
    await expect(pickVideoFromGallery(onError)).resolves.toBeNull();
    expect(onError).not.toHaveBeenCalled();
  });

  it('相册 webPath 拒绝任意远程 HTTP 并通知用户', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'http://attacker.example/video.mp4' }],
    });
    const onError = vi.fn();
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    await expect(pickVideoFromGallery(onError)).resolves.toBeNull();
    expect(fetchSpy).not.toHaveBeenCalled();
    expect(onError).toHaveBeenCalledWith('相册视频地址不受信任，无法读取。');
  });

  it('相册 fetch 超时会中止请求并通知用户', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    vi.useFakeTimers();
    const onError = vi.fn();
    const fetchSpy = vi.spyOn(globalThis, 'fetch').mockImplementation((_input, init) =>
      new Promise((_resolve, reject) => {
        init?.signal?.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')));
      }),
    );
    const pending = pickVideoFromGallery(onError);
    await vi.advanceTimersByTimeAsync(30_000);
    await expect(pending).resolves.toBeNull();
    expect(fetchSpy).toHaveBeenCalledWith('https://capacitor.test/video.mp4', expect.objectContaining({ signal: expect.any(AbortSignal) }));
    expect(onError).toHaveBeenCalledWith('读取相册视频超时，请重试。');
    vi.useRealTimers();
  });

  it('相册响应超过客户端上限时拒绝并通知用户', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    const onError = vi.fn();
    const tooLarge = new Blob(['x'], { type: 'video/mp4' });
    Object.defineProperty(tooLarge, 'size', { value: 500 * 1024 * 1024 + 1 });
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({
      ok: true,
      headers: new Headers({ 'content-length': String(500 * 1024 * 1024 + 1) }),
      blob: () => Promise.resolve(tooLarge),
    } as Response);
    await expect(pickVideoFromGallery(onError)).resolves.toBeNull();
    expect(onError).toHaveBeenCalledWith('相册视频超过 500MB 上限，无法上传。');
  });

  it('无 Content-Length 时使用响应流，避免先把完整视频读入内存', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    const read = vi.fn()
      .mockResolvedValueOnce({ value: new TextEncoder().encode('stream-video'), done: false })
      .mockResolvedValueOnce({ value: undefined, done: true });
    const blobFallback = vi.fn().mockRejectedValue(new Error('blob fallback must not be used'));
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({
      ok: true,
      headers: new Headers(),
      body: { getReader: () => ({ read, cancel: vi.fn() }) },
      blob: blobFallback,
    } as unknown as Response);

    const result = await pickVideoFromGallery();

    expect(result).toBeInstanceOf(Blob);
    expect(await result?.text()).toBe('stream-video');
    expect(blobFallback).not.toHaveBeenCalled();
  });

  it('无 Content-Length 且响应流超限时立即取消，不调用 blob', async () => {
    mockState.isNative = true;
    mockState.cameraChoose.mockResolvedValue({
      results: [{ webPath: 'https://capacitor.test/video.mp4' }],
    });
    const cancel = vi.fn().mockResolvedValue(undefined);
    const read = vi.fn().mockResolvedValue({
      value: { byteLength: 500 * 1024 * 1024 + 1 },
      done: false,
    });
    const blobFallback = vi.fn().mockResolvedValue(new Blob(['small'], { type: 'video/mp4' }));
    const onError = vi.fn();
    vi.spyOn(globalThis, 'fetch').mockResolvedValue({
      ok: true,
      headers: new Headers(),
      body: { getReader: () => ({ read, cancel }) },
      blob: blobFallback,
    } as unknown as Response);

    await expect(pickVideoFromGallery(onError)).resolves.toBeNull();

    expect(cancel).toHaveBeenCalled();
    expect(blobFallback).not.toHaveBeenCalled();
    expect(onError).toHaveBeenCalledWith('相册视频超过 500MB 上限，无法上传。');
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

  // 16. 原生环境 hapticLight 桥接失败时 console.warn 不抛错（P2-SEC-1: 日志脱敏为错误类型）
  it('TestHapticLightWarnsOnNativeBridgeFail: 原生桥接失败时 console.warn 不抛错', async () => {
    mockState.isNative = true;
    mockState.hapticsImpact.mockRejectedValue(new Error('bridge failed'));
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    await expect(hapticLight()).resolves.toBeUndefined();
    // P2-SEC-1: 日志脱敏，第二个参数是错误类型字符串（Error.name）而非 Error 对象
    expect(warnSpy).toHaveBeenCalledWith('hapticLight failed:', 'Error');
  });

  // === v1.7 切片57: 状态栏沉浸式 setStatusBarStyle 测试 ===

  // 17. 浏览器环境 setStatusBarStyle no-op（不调用 StatusBar API）
  it('TestSetStatusBarStyleNoOpInBrowser: 浏览器环境 no-op', async () => {
    mockState.isNative = false;
    await setStatusBarStyle();
    expect(mockState.statusBarOverlaysWebView).not.toHaveBeenCalled();
    expect(mockState.statusBarSetStyle).not.toHaveBeenCalled();
  });

  // 18. 原生环境 setStatusBarStyle 调用 setOverlaysWebView + setStyle
  it('TestSetStatusBarStyleCallsApiInNative: 原生环境设置 overlaysWebView + Dark style', async () => {
    mockState.isNative = true;
    mockState.statusBarOverlaysWebView.mockResolvedValue(undefined);
    mockState.statusBarSetStyle.mockResolvedValue(undefined);
    await setStatusBarStyle();
    expect(mockState.statusBarOverlaysWebView).toHaveBeenCalledWith({ overlay: true });
    expect(mockState.statusBarSetStyle).toHaveBeenCalledWith({ style: 'DARK' });
  });

  // 19. 原生环境 setStatusBarStyle 桥接失败时 console.warn 不抛错（日志脱敏）
  it('TestSetStatusBarStyleWarnsOnBridgeFail: 桥接失败时 console.warn 不抛错', async () => {
    mockState.isNative = true;
    mockState.statusBarOverlaysWebView.mockRejectedValue(new Error('bridge failed'));
    const warnSpy = vi.spyOn(console, 'warn').mockImplementation(() => {});
    await expect(setStatusBarStyle()).resolves.toBeUndefined();
    expect(warnSpy).toHaveBeenCalledWith('setStatusBarStyle failed:', 'Error');
  });

  // 20. P2-SEC-3: 浏览器环境 getNativePref localStorage.getItem 抛错时返回 null
  // 场景：隐私模式/存储被禁用时 localStorage.getItem 可能抛 SecurityError
  // 修复前：Promise.resolve(localStorage.getItem(key)) 同步抛错 → 函数抛异常
  // 修复后：try/catch 捕获 → 返回 Promise.resolve(null)
  it('TestGetNativePrefReturnsNullWhenLocalStorageThrows: localStorage.getItem 抛错时返回 null 而非 reject', async () => {
    mockState.isNative = false;
    // mock localStorage.getItem 抛错（模拟隐私模式或存储被禁用）
    const getItemSpy = vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('localStorage access denied');
    });
    try {
      // 修复前：localStorage.getItem 同步抛错 → getNativePref 抛异常
      // 修复后：try/catch 捕获 → 返回 Promise.resolve(null)
      await expect(getNativePref('testKey')).resolves.toBeNull();
    } finally {
      getItemSpy.mockRestore();
    }
  });
});
