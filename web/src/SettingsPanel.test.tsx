import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { SettingsPanel } from "./SettingsPanel";
import { setApiBase } from "./api";

// mock ./api：仅提供 setApiBase，便于断言是否被调用
vi.mock("./api", () => ({ setApiBase: vi.fn() }));

// mock ./native：setNativePref/removeNativePref 可追踪调用（审核 P1-4 双写测试）
const { mockSetNativePref, mockRemoveNativePref } = vi.hoisted(() => ({
  mockSetNativePref: vi.fn(() => Promise.resolve()),
  mockRemoveNativePref: vi.fn(() => Promise.resolve()),
}));
vi.mock("./native", () => ({
  setNativePref: mockSetNativePref,
  removeNativePref: mockRemoveNativePref,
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
});
