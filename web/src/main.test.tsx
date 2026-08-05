// v1.6 L-11 main.tsx bootstrap 测试（审核 P1-5）
// 修复方案：导出 bootstrap 函数，测试直接调用，避免 vi.resetModules 污染全局模块缓存
// （原 vi.resetModules + vi.doMock 方案导致 EditorPage.test.tsx 全量运行时失败）
import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";

// mock ./api：initApiBaseFromStorage/setApiBase 可追踪
const { mockInitApiBase, mockSetApiBase, mockNormalizeApiBase } = vi.hoisted(
  () => ({
    mockInitApiBase: vi.fn(),
    mockSetApiBase: vi.fn(),
    mockNormalizeApiBase: vi.fn((url: string, requireHttps = false) => {
      if (requireHttps && !url.startsWith("https://")) return null;
      return url.replace(/\/$/, "");
    }),
  }),
);
vi.mock("./api", () => ({
  initApiBaseFromStorage: mockInitApiBase,
  setApiBase: mockSetApiBase,
  normalizeApiBase: mockNormalizeApiBase,
}));

// mock ./native：isNativePlatform/getNativePref/setNativePref/setStatusBarStyle 可追踪
const {
  mockIsNative,
  mockGetNativePref,
  mockSetNativePref,
  mockRemoveNativePref,
  mockSetStatusBarStyle,
} = vi.hoisted(() => ({
  mockIsNative: vi.fn<() => boolean>(() => false),
  mockGetNativePref: vi.fn<(key: string) => Promise<string | null>>(() =>
    Promise.resolve(null),
  ),
  mockSetNativePref: vi.fn<(key: string, value: string) => Promise<void>>(() =>
    Promise.resolve(),
  ),
  mockRemoveNativePref: vi.fn<(key: string) => Promise<void>>(() =>
    Promise.resolve(),
  ),
  mockSetStatusBarStyle: vi.fn<() => Promise<void>>(() => Promise.resolve()),
}));
vi.mock("./native", () => ({
  isNativePlatform: mockIsNative,
  getNativePref: mockGetNativePref,
  setNativePref: mockSetNativePref,
  removeNativePref: mockRemoveNativePref,
  setStatusBarStyle: mockSetStatusBarStyle,
}));

// mock react-dom/client createRoot 避免实际渲染
vi.mock("react-dom/client", () => ({
  createRoot: vi.fn(() => ({ render: vi.fn() })),
}));

// mock ./App 避免加载整个应用
vi.mock("./App.tsx", () => ({ default: () => null }));

// mock ./index.css 避免 CSS 加载
vi.mock("./index.css", () => ({}));

// 直接导入 bootstrap（vi.mock 已在 hoisted 阶段生效，main.tsx 加载时的自动 bootstrap() 调用会使用 mock，无害）
// v1.9 切片63: 同时导入 __resetBootstrapForTest 用于重置模块级 bootstrapped 标志位（P2-CORR-7 配套）
import { bootstrap, __resetBootstrapForTest } from "./main";

describe("main.tsx bootstrap（v1.6 L-11）", () => {
  beforeEach(() => {
    // P2-CORR-7: 每个测试前重置 bootstrapped 标志位，避免重入保护短路后续测试
    __resetBootstrapForTest();
    mockInitApiBase.mockClear();
    mockSetApiBase.mockClear();
    mockNormalizeApiBase.mockClear();
    mockIsNative.mockClear();
    mockGetNativePref.mockClear();
    mockSetNativePref.mockClear();
    mockRemoveNativePref.mockClear();
    mockSetStatusBarStyle.mockClear();
    mockSetStatusBarStyle.mockResolvedValue(undefined);
    mockIsNative.mockReturnValue(false);
    mockGetNativePref.mockResolvedValue(null);
    localStorage.clear();
  });

  it("浏览器环境走 initApiBaseFromStorage 同步路径", async () => {
    mockIsNative.mockReturnValue(false);
    await bootstrap();
    expect(mockInitApiBase).toHaveBeenCalled();
    expect(mockSetApiBase).not.toHaveBeenCalled();
  });

  it("原生环境从 Preferences 恢复 apiBase 并调用 setApiBase", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue("https://native.api:8080");
    await bootstrap();
    expect(mockGetNativePref).toHaveBeenCalledWith("apiBase");
    expect(mockSetApiBase).toHaveBeenCalledWith("https://native.api:8080");
    expect(localStorage.getItem("apiBase")).toBe("https://native.api:8080");
  });

  it("原生环境 Preferences 为空时回退 localStorage 并回写 Preferences", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue(null); // Preferences 为空
    localStorage.setItem("apiBase", "https://fallback.api:8080");
    await bootstrap();
    // 应该回退 localStorage 读取
    expect(mockSetApiBase).toHaveBeenCalledWith("https://fallback.api:8080");
    // 应该回写 Preferences 修复不一致
    expect(mockSetNativePref).toHaveBeenCalledWith(
      "apiBase",
      "https://fallback.api:8080",
    );
  });

  it("原生环境不允许从 HTTP 持久值恢复，并清理双存储", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue("http://legacy.api:8080");
    localStorage.setItem("apiBase", "http://legacy.api:8080");
    await bootstrap();
    expect(mockSetApiBase).toHaveBeenCalledWith("");
    expect(mockSetApiBase).not.toHaveBeenCalledWith("http://legacy.api:8080");
    expect(mockRemoveNativePref).toHaveBeenCalledWith("apiBase");
    expect(localStorage.getItem("apiBase")).toBeNull();
  });

  it("原生环境丢弃 HTTP Preferences 后保留有效 HTTPS localStorage", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue("http://legacy.api:8080");
    localStorage.setItem("apiBase", "https://safe.api:8443/");
    await bootstrap();
    expect(mockSetApiBase).toHaveBeenCalledWith("https://safe.api:8443");
    expect(mockSetApiBase).not.toHaveBeenCalledWith("http://legacy.api:8080");
    expect(mockSetNativePref).toHaveBeenCalledWith(
      "apiBase",
      "https://safe.api:8443",
    );
    expect(localStorage.getItem("apiBase")).toBe("https://safe.api:8443");
  });
});

// v1.7 切片56 P0-TEST-1~3: bootstrap 错误处理测试
// 验证各 catch 分支不阻塞启动流程，apiBase 仍能正确设置
describe("main.tsx bootstrap 错误处理（v1.7 切片56 P0-TEST-1~3）", () => {
  beforeEach(() => {
    // P2-CORR-7: 每个测试前重置 bootstrapped 标志位，避免重入保护短路后续测试
    __resetBootstrapForTest();
    mockInitApiBase.mockClear();
    mockSetApiBase.mockClear();
    mockNormalizeApiBase.mockClear();
    mockIsNative.mockClear();
    mockGetNativePref.mockClear();
    mockSetNativePref.mockClear();
    mockRemoveNativePref.mockClear();
    mockIsNative.mockReturnValue(false);
    mockGetNativePref.mockResolvedValue(null);
    mockSetNativePref.mockResolvedValue(undefined);
    localStorage.clear();
    // 提供 #root 元素避免 P2-CORR-8 的 console.error 噪音
    document.body.innerHTML = '<div id="root"></div>';
  });

  afterEach(() => {
    document.body.innerHTML = "";
  });

  // P0-TEST-1: getNativePref 拒绝时 bootstrap 仍从 localStorage 恢复 apiBase
  it("P0-TEST-1: getNativePref 拒绝时仍从 localStorage 恢复 apiBase", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockRejectedValue(new Error("Preferences bridge failed"));
    localStorage.setItem("apiBase", "https://local.api:8080");
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    await bootstrap();
    // getNativePref 失败时应记录警告
    expect(warnSpy).toHaveBeenCalled();
    // 应从 localStorage 恢复 apiBase（P1-CORR-2: 优先信任 localStorage）
    expect(mockSetApiBase).toHaveBeenCalledWith("https://local.api:8080");
    warnSpy.mockRestore();
  });

  // P0-TEST-2: setNativePref 拒绝时不阻塞 apiBase 设置
  it("P0-TEST-2: setNativePref 拒绝时不阻塞 apiBase 设置", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue(null);
    mockSetNativePref.mockRejectedValue(new Error("Preferences write failed"));
    localStorage.setItem("apiBase", "https://local.api:8080");
    await bootstrap();
    // 即使 setNativePref 失败，setApiBase 仍应被调用（setApiBase 在 try/catch 之外）
    expect(mockSetApiBase).toHaveBeenCalledWith("https://local.api:8080");
  });

  // P0-TEST-3: localStorage.setItem 抛错时不阻塞 apiBase 设置
  it("P0-TEST-3: localStorage.setItem 抛错时不阻塞 apiBase 设置", async () => {
    mockIsNative.mockReturnValue(true);
    mockGetNativePref.mockResolvedValue("https://native.api:8080");
    // 模拟 localStorage.setItem 抛错（如 QuotaExceededError）
    const setItemSpy = vi
      .spyOn(Storage.prototype, "setItem")
      .mockImplementation(() => {
        throw new DOMException("QuotaExceededError");
      });
    await bootstrap();
    // 即使 localStorage.setItem 失败，setApiBase 仍应被调用
    expect(mockSetApiBase).toHaveBeenCalledWith("https://native.api:8080");
    setItemSpy.mockRestore();
  });
});

// v1.9 切片63: bootstrap 重入保护测试（P2-CORR-7）
// 验证重复调用 bootstrap() 不会重复创建 React Root / 重复执行 setupApiBase
describe("main.tsx bootstrap 重入保护（v1.9 切片63 P2-CORR-7）", () => {
  beforeEach(() => {
    __resetBootstrapForTest();
    mockInitApiBase.mockClear();
    mockSetApiBase.mockClear();
    mockIsNative.mockClear();
    mockGetNativePref.mockClear();
    mockSetNativePref.mockClear();
    mockSetStatusBarStyle.mockClear();
    mockSetStatusBarStyle.mockResolvedValue(undefined);
    mockIsNative.mockReturnValue(false);
    mockGetNativePref.mockResolvedValue(null);
    localStorage.clear();
    document.body.innerHTML = '<div id="root"></div>';
  });

  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("P2-CORR-7: 重复调用 bootstrap() 时第二次不重复执行 setupApiBase", async () => {
    await bootstrap();
    expect(mockInitApiBase).toHaveBeenCalledTimes(1);

    // 第二次调用应被重入保护短路
    await bootstrap();
    expect(mockInitApiBase).toHaveBeenCalledTimes(1); // 仍为 1，未重复执行
  });

  it("P2-CORR-7: 重复调用 bootstrap() 时第二次不重复创建 React Root", async () => {
    const { createRoot } = await import("react-dom/client");
    const createRootMock = createRoot as unknown as {
      mock: { calls: unknown[][] };
    };

    await bootstrap();
    const firstCallCount = createRootMock.mock.calls.length;

    // 第二次调用应被重入保护短路，createRoot 调用次数不增加
    await bootstrap();
    expect(createRootMock.mock.calls.length).toBe(firstCallCount);
  });

  // v1.9 切片65 审核 P1-TEST-1: bootstrap 第一次失败（#root 不存在）后重试
  // 验证 P2-CORR-1 修复：#root not found 时重置 bootstrapped，允许后续 DOM 就绪后重试
  it("P1-TEST-1: #root 不存在时 bootstrap 失败后，#root 出现可重试（P2-CORR-1）", async () => {
    // 第一次调用：#root 不存在 → bootstrapped 应重置为 false
    document.body.innerHTML = ""; // 移除 #root
    const errorSpy = vi.spyOn(console, "error").mockImplementation(() => {});
    await bootstrap();
    expect(errorSpy).toHaveBeenCalledWith(
      "bootstrap: #root element not found, cannot render",
    );
    errorSpy.mockRestore();

    // 第二次调用：#root 已存在 → 应成功 render（bootstrapped 已重置）
    document.body.innerHTML = '<div id="root"></div>';
    await bootstrap();
    // 验证 createRoot 被调用（说明第二次 bootstrap 成功执行到 render）
    const { createRoot } = await import("react-dom/client");
    const createRootMock = createRoot as unknown as {
      mock: { calls: unknown[][] };
    };
    expect(createRootMock.mock.calls.length).toBeGreaterThan(0);
  });
});
