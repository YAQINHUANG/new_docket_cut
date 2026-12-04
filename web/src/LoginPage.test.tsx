import { describe, it, expect, beforeEach, vi } from "vitest";
import { render, screen, fireEvent, act } from "@testing-library/react";
import { LoginPage } from "./LoginPage";
import * as api from "./api";
import { isNativePlatform } from "./native";

// mock api 模块：避免真实网络请求；SettingsPanel 内部依赖 setApiBase
vi.mock("./api", () => ({
  setApiBase: vi.fn(),
  initApiBaseFromStorage: vi.fn(),
  isApiBaseConfigured: vi.fn(() => false),
  login: vi.fn(),
  health: vi.fn(() => new Promise(() => {})),
}));

vi.mock("./native", () => ({
  isNativePlatform: vi.fn(() => false),
}));

describe("LoginPage SettingsPanel 引导 (审核 P1 测试修复)", () => {
  beforeEach(() => {
    localStorage.clear();
    vi.clearAllMocks();
    vi.mocked(isNativePlatform).mockReturnValue(false);
  });

  it("首次启动 localStorage 无 apiBase 时自动展开 SettingsPanel", () => {
    render(<LoginPage onLoggedIn={() => {}} />);
    // SettingsPanel 的 input placeholder 已渲染（showSettings 初始为 true）
    expect(screen.getByPlaceholderText(/https:\/\//)).toBeInTheDocument();
  });

  it("原生壳未配置 HTTPS 后端时登录不发起本地相对请求", async () => {
    vi.mocked(isNativePlatform).mockReturnValue(true);
    render(<LoginPage onLoggedIn={() => {}} />);
    fireEvent.change(screen.getByPlaceholderText("用户名"), { target: { value: "a" } });
    fireEvent.change(screen.getByPlaceholderText("密码"), { target: { value: "b" } });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));
    expect(api.login).not.toHaveBeenCalled();
    expect(await screen.findByText(/先配置 HTTPS 后端地址/)).toBeInTheDocument();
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

  // v5.2 P2-FE-1：卸载后迟到的 login 响应不得 setState
  it("卸载后迟到的 login 失败不更新错误态", async () => {
    let rejectLogin!: (e: Error) => void;
    (api.login as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
      () => new Promise((_, reject) => { rejectLogin = reject; }),
    );
    const { unmount } = render(<LoginPage onLoggedIn={() => {}} />);
    fireEvent.change(screen.getByPlaceholderText("用户名"), { target: { value: "a" } });
    fireEvent.change(screen.getByPlaceholderText("密码"), { target: { value: "b" } });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));
    unmount();
    await act(async () => {
      rejectLogin(new Error("fail"));
    });
    expect(screen.queryByText("登录失败")).toBeNull();
  });

  // v5.31 错误提示优化：统一格式 [错误类型]：[描述 + 建议]
  it("登录失败时显示统一格式错误提示（含建议）", async () => {
    (api.login as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<LoginPage onLoggedIn={() => {}} />);
    fireEvent.change(screen.getByPlaceholderText("用户名"), { target: { value: "a" } });
    fireEvent.change(screen.getByPlaceholderText("密码"), { target: { value: "b" } });
    fireEvent.click(screen.getByRole("button", { name: "登录" }));
    const errEl = await screen.findByText(/登录失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });
});
