import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { LoginPage } from "./LoginPage";

// mock api 模块：避免真实网络请求；SettingsPanel 内部依赖 setApiBase
vi.mock("./api", () => ({
  setApiBase: vi.fn(),
  initApiBaseFromStorage: vi.fn(),
  login: vi.fn(),
}));

describe("LoginPage SettingsPanel 引导 (审核 P1 测试修复)", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.clearAllMocks();
  });

  it("首次启动 localStorage 无 apiBase 时自动展开 SettingsPanel", () => {
    render(<LoginPage onLoggedIn={() => {}} />);
    // SettingsPanel 的 input placeholder 已渲染（showSettings 初始为 true）
    expect(screen.getByPlaceholderText(/https:\/\//)).toBeInTheDocument();
  });

  it("localStorage 有 apiBase 时默认折叠 SettingsPanel", () => {
    localStorage.setItem("apiBase", "http://x.com");
    render(<LoginPage onLoggedIn={() => {}} />);
    expect(screen.queryByPlaceholderText(/https:\/\//)).not.toBeInTheDocument();
  });

  it("⚙ 按钮点击切换 SettingsPanel 展开/收起", () => {
    localStorage.setItem("apiBase", "http://x.com");
    render(<LoginPage onLoggedIn={() => {}} />);
    // ⚙ 按钮的 aria-label="设置"
    const gear = screen.getByRole("button", { name: /设置|⚙/i });
    // 初始折叠
    expect(screen.queryByPlaceholderText(/https:\/\//)).not.toBeInTheDocument();
    // 点击展开
    fireEvent.click(gear);
    expect(screen.getByPlaceholderText(/https:\/\//)).toBeInTheDocument();
    // 再点击收起
    fireEvent.click(gear);
    expect(screen.queryByPlaceholderText(/https:\/\//)).not.toBeInTheDocument();
  });
});
