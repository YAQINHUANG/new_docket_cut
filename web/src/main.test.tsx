// v1.6 L-11 main.tsx bootstrap 测试（审核 P1-5）
// 修复方案：导出 bootstrap 函数，测试直接调用，避免 vi.resetModules 污染全局模块缓存
// （原 vi.resetModules + vi.doMock 方案导致 EditorPage.test.tsx 全量运行时失败）
import { describe, it, expect, vi, beforeEach } from "vitest";

// mock ./api：initApiBaseFromStorage/setApiBase 可追踪
const { mockInitApiBase, mockSetApiBase } = vi.hoisted(() => ({
  mockInitApiBase: vi.fn(),
  mockSetApiBase: vi.fn(),
}));
vi.mock("./api", () => ({
  initApiBaseFromStorage: mockInitApiBase,
  setApiBase: mockSetApiBase,
}));

// mock ./native：isNativePlatform/getNativePref/setNativePref 可追踪
const { mockIsNative, mockGetNativePref, mockSetNativePref } = vi.hoisted(() => ({
  mockIsNative: vi.fn(() => false),
  mockGetNativePref: vi.fn(() => Promise.resolve(null)),
  mockSetNativePref: vi.fn(() => Promise.resolve()),
}));
vi.mock("./native", () => ({
  isNativePlatform: mockIsNative,
  getNativePref: mockGetNativePref,
  setNativePref: mockSetNativePref,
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
import { bootstrap } from "./main";

describe("main.tsx bootstrap（v1.6 L-11）", () => {
  beforeEach(() => {
    mockInitApiBase.mockClear();
    mockSetApiBase.mockClear();
    mockIsNative.mockClear();
    mockGetNativePref.mockClear();
    mockSetNativePref.mockClear();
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
    expect(mockSetNativePref).toHaveBeenCalledWith("apiBase", "https://fallback.api:8080");
  });
});
