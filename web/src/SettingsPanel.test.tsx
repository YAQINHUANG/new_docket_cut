import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { SettingsPanel } from "./SettingsPanel";
import { health, setApiBase } from "./api";

vi.mock("./api", () => ({ setApiBase: vi.fn(), health: vi.fn(() => new Promise(() => {})) }));

// mock ./native：setNativePref/removeNativePref/isNativePlatform 可追踪调用（审核 P1-4 双写测试）
// v1.7 切片56: 新增 isNativePlatform mock（P1-SEC-2 原生壳强制 https 依赖）
const { mockSetNativePref, mockRemoveNativePref, mockIsNative } = vi.hoisted(() => ({
  mockSetNativePref: vi.fn(() => Promise.resolve()),
  mockRemoveNativePref: vi.fn(() => Promise.resolve()),
  mockIsNative: vi.fn(() => false),
}));
vi.mock("./native", () => ({
  setNativePref: mockSetNativePref,
  removeNativePref: mockRemoveNativePref,
  isNativePlatform: mockIsNative,
}));

describe("SettingsPanel (切片51)", () => {
  beforeEach(() => {
    cleanup();
    localStorage.clear();
    // 清空 mock 调用历史（vi.mock 工厂返回的 vi.fn 在整个文件共享，需显式清理）
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("输入框默认空", () => {
    render(<SettingsPanel />);
    const input = screen.getByPlaceholderText("https://nas.tail-xxxx.ts.net:8080") as HTMLInputElement;
    expect(input.value).toBe("");
  });

  it("显示 NAS 实际选用的普通、4K 和代理编码方式", async () => {
    const selected = { ok: true, encoder: "h264_qsv", encoder_4k: "hevc_qsv", proxy_encoder: "libx264" };
    vi.mocked(health).mockResolvedValueOnce(selected);
    render(<SettingsPanel />);
    expect(await screen.findByText("硬件编码（h264_qsv）")).toBeVisible();
    expect(screen.getByText("硬件编码（hevc_qsv）")).toBeVisible();
    expect(screen.getByText("软件编码（libx264）")).toBeVisible();
    expect(screen.getByText("普通导出")).toBeVisible();
    expect(screen.getByText("4K 导出")).toBeVisible();
    expect(screen.getByText("预览代理")).toBeVisible();
  });

  it("显示数据目录的写入、发布和文件标记自检结果", async () => {
    vi.mocked(health).mockResolvedValueOnce({ ok: true, data_directory: { writable: true, publication: false, xattrs: false } });
    render(<SettingsPanel />);
    expect(await screen.findByText("可写")).toBeVisible();
    expect(screen.getByText("保存成片和素材")).toBeVisible();
    expect(screen.getByText("不可用，请核对数据目录")).toBeVisible();
    expect(screen.getByText("文件标记（扩展属性）")).toBeVisible();
    expect(screen.getByText("不支持")).toBeVisible();
    expect(health).toHaveBeenCalledWith(expect.any(AbortSignal), true);
  });

  it.each([
    [false, true, "上传素材不可用，请核对数据目录"],
    [true, false, "保存成片不可用，请核对数据目录"],
  ])("数据目录自检指出具体不可用的操作", async (upload, output, message) => {
    const data = { writable: true, publication: false, upload_publication: upload, export_publication: output, xattrs: false };
    vi.mocked(health).mockResolvedValueOnce({ ok: true, data_directory: data });
    render(<SettingsPanel />);
    expect(await screen.findByText(message)).toBeVisible();
  });

  it("命令目录只读时只提示带关键帧的成片不可用", async () => {
    vi.mocked(health).mockResolvedValueOnce({ ok: true, data_directory: {
      writable: true, publication: true, upload_publication: true, export_publication: true, keyframe_export: false, xattrs: true,
    } });
    render(<SettingsPanel />);
    expect(await screen.findByText("可用")).toBeVisible();
    expect(screen.getByText("带关键帧的成片")).toBeVisible();
    expect(screen.getByText("暂不可用，请核对数据目录")).toBeVisible();
    expect(screen.queryByText("保存成片不可用，请核对数据目录")).toBeNull();
  });

  it("顶层只读时显示已经可用的成片保存能力", async () => {
    vi.mocked(health).mockResolvedValueOnce({ ok: true, data_directory: {
      writable: false, publication: false, upload_publication: false, export_publication: true, keyframe_export: true, xattrs: false,
    } });
    render(<SettingsPanel />);
    expect(await screen.findByText("普通成片和带关键帧的成片均可保存")).toBeVisible();
    expect(screen.getByText("上传素材不可用，请核对数据目录")).toBeVisible();
  });

  it("保存按钮调用 setApiBase + localStorage.setItem", () => {
    const mockSetApiBase = vi.mocked(setApiBase);
    const setItemSpy = vi.spyOn(Storage.prototype, "setItem");
    render(<SettingsPanel />);
    const input = screen.getByPlaceholderText("https://nas.tail-xxxx.ts.net:8080");
    fireEvent.change(input, { target: { value: "http://x.com" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(mockSetApiBase).toHaveBeenCalledWith("http://x.com");
    expect(setItemSpy).toHaveBeenCalledWith("apiBase", "http://x.com");
  });

  it("输入非法 URL 时显示错误提示且不调用 setApiBase", () => {
    const mockSetApiBase = vi.mocked(setApiBase);
    render(<SettingsPanel />);
    const input = screen.getByPlaceholderText("https://nas.tail-xxxx.ts.net:8080");
    fireEvent.change(input, { target: { value: "not a url" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(mockSetApiBase).not.toHaveBeenCalled();
    // 显示中文错误提示（"不合法" 仅出现在错误段落，避免与标题"后端地址设置"冲突）
    expect(screen.getByText(/不合法/)).toBeInTheDocument();
  });

  // P2-TEST-5(v1.7): 空输入显示请输入后端地址（validateApiBase 对空串返回该提示）
  it("空输入显示请输入后端地址", () => {
    const mockSetApiBase = vi.mocked(setApiBase);
    render(<SettingsPanel />);
    // 不输入任何内容，直接点击保存
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(mockSetApiBase).not.toHaveBeenCalled();
    expect(screen.getByText("请输入后端地址")).toBeInTheDocument();
  });

  // 审核 P1 测试修复：清除按钮调用 setApiBase('') + localStorage.removeItem
  it("清除按钮调用 setApiBase('') + localStorage.removeItem (审核 P1 测试修复)", () => {
    // 先设置已配置状态
    localStorage.setItem("apiBase", "http://x.com");
    const mockSetApiBase = vi.mocked(setApiBase);
    const removeItemSpy = vi.spyOn(Storage.prototype, "removeItem");

    render(<SettingsPanel />);

    const clearBtn = screen.getByRole("button", { name: "清除" });
    fireEvent.click(clearBtn);

    expect(mockSetApiBase).toHaveBeenCalledWith("");
    expect(removeItemSpy).toHaveBeenCalledWith("apiBase");
    removeItemSpy.mockRestore();
  });
});

// v1.6 L-11 双写策略测试（审核 P1-4）：原生壳保存/清除时同步写入 Preferences
describe("SettingsPanel 双写策略（v1.6 L-11）", () => {
  beforeEach(() => {
    cleanup();
    mockSetNativePref.mockClear();
    mockRemoveNativePref.mockClear();
    vi.mocked(setApiBase).mockClear();
    localStorage.clear();
  });

  it("保存按钮调用 setNativePref 双写到 Preferences", () => {
    render(<SettingsPanel />);
    const input = screen.getByPlaceholderText("https://nas.tail-xxxx.ts.net:8080");
    fireEvent.change(input, { target: { value: "http://x.com" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    expect(vi.mocked(setApiBase)).toHaveBeenCalledWith("http://x.com");
    expect(mockSetNativePref).toHaveBeenCalledWith("apiBase", "http://x.com");
    expect(localStorage.getItem("apiBase")).toBe("http://x.com");
  });

  it("清除按钮调用 removeNativePref 双写清除 Preferences", () => {
    localStorage.setItem("apiBase", "http://x.com");
    render(<SettingsPanel />);
    fireEvent.click(screen.getByRole("button", { name: "清除" }));
    expect(vi.mocked(setApiBase)).toHaveBeenCalledWith("");
    expect(mockRemoveNativePref).toHaveBeenCalledWith("apiBase");
    expect(localStorage.getItem("apiBase")).toBeNull();
  });

  // v1.7 切片56 P0-TEST-6: setNativePref 拒绝时日志脱敏（不泄露 apiBase 值）
  it("P0-TEST-6: setNativePref 拒绝时 console.warn 仅记录错误类型", async () => {
    mockSetNativePref.mockRejectedValueOnce(new Error("Preferences write failed"));
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    render(<SettingsPanel />);
    const input = screen.getByPlaceholderText("https://nas.tail-xxxx.ts.net:8080");
    fireEvent.change(input, { target: { value: "http://x.com" } });
    fireEvent.click(screen.getByRole("button", { name: "保存" }));
    // 等待异步 catch 执行
    await new Promise((r) => setTimeout(r, 0));
    // P2-SEC-1: 日志脱敏，仅记录错误类型 "Error"，不包含完整 Error 对象或 apiBase 值
    expect(warnSpy).toHaveBeenCalledWith("setNativePref failed:", "Error");
    // 不应泄露 apiBase 值到日志
    expect(warnSpy.mock.calls.flat().join("")).not.toContain("http://x.com");
    warnSpy.mockRestore();
  });

  // v1.7 切片56 P0-TEST-7: removeNativePref 拒绝时日志脱敏
  it("P0-TEST-7: removeNativePref 拒绝时 console.warn 仅记录错误类型", async () => {
    mockRemoveNativePref.mockRejectedValueOnce(new Error("Preferences remove failed"));
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    localStorage.setItem("apiBase", "http://x.com");
    render(<SettingsPanel />);
    fireEvent.click(screen.getByRole("button", { name: "清除" }));
    // 等待异步 catch 执行
    await new Promise((r) => setTimeout(r, 0));
    // P2-SEC-1: 日志脱敏，仅记录错误类型 "Error"
    expect(warnSpy).toHaveBeenCalledWith("removeNativePref failed:", "Error");
    warnSpy.mockRestore();
  });
});
