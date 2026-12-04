import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor, fireEvent } from "@testing-library/react";
import App from "./App";
import * as api from "./api";
import { AuthError } from "./api";
import * as native from "./native";

vi.mock("./api", async () => {
  const actual = await vi.importActual<typeof import("./api")>("./api");
  return {
    ...actual,
    listProjects: vi.fn(),
    health: vi.fn().mockResolvedValue({ ok: true }),
    logout: vi.fn().mockResolvedValue(undefined),
  };
});

vi.mock("./native", async () => {
  const actual = await vi.importActual<typeof import("./native")>("./native");
  return { ...actual, isNativePlatform: vi.fn(() => false) };
});

vi.mock("./LoginPage", () => ({
  LoginPage: ({ onLoggedIn }: { onLoggedIn: () => void }) => (
    <button type="button" onClick={onLoggedIn}>mock-login</button>
  ),
}));

vi.mock("./ProjectsPage", () => ({
  ProjectsPage: ({ onLogout }: { onLogout?: () => void }) => (
    <div>
      <span>mock-projects</span>
      {onLogout && <button type="button" onClick={onLogout}>mock-logout</button>}
    </div>
  ),
}));

vi.mock("./EditorPage", () => ({
  EditorPage: () => <div>mock-editor</div>,
}));

describe("App 会话恢复 (v5.5/v5.6)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    (native.isNativePlatform as unknown as ReturnType<typeof vi.fn>).mockReturnValue(false);
    api._resetApiBaseForTest();
  });

  it("原生壳未配置 HTTPS 后端地址时直接显示登录页，不探测本地资源路径", async () => {
    (native.isNativePlatform as unknown as ReturnType<typeof vi.fn>).mockReturnValue(true);
    render(<App />);
    await waitFor(() => expect(screen.getByText("mock-login")).toBeInTheDocument());
    expect(api.listProjects).not.toHaveBeenCalled();
  });

  it("有效 cookie 时 listProjects 成功 → 直接进入项目列表", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce([]);
    render(<App />);
    expect(screen.getByRole("status")).toHaveTextContent("加载中");
    await waitFor(() => expect(screen.getByText("mock-projects")).toBeInTheDocument());
    expect(screen.queryByText("mock-login")).toBeNull();
  });

  it("AuthError(401) → 显示登录页", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new AuthError());
    render(<App />);
    await waitFor(() => expect(screen.getByText("mock-login")).toBeInTheDocument());
    expect(screen.queryByText("mock-projects")).toBeNull();
  });

  it("v5.6 网络错误不误判为未登录 → 显示重试", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("Failed to fetch"));
    render(<App />);
    await waitFor(() => expect(screen.getByRole("alert")).toHaveTextContent("网络错误"));
    expect(screen.queryByText("mock-login")).toBeNull();
    expect(screen.getByText("后端地址设置")).toBeInTheDocument();
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce([]);
    fireEvent.click(screen.getByText("重试"));
    await waitFor(() => expect(screen.getByText("mock-projects")).toBeInTheDocument());
  });
});

it.each([false, true])("按安全连接状态显示安装提示 (%s)", async (secure) => {
  vi.stubGlobal("isSecureContext", secure);
  try {
    vi.mocked(api.listProjects).mockRejectedValueOnce(new AuthError());
    render(<App />);
    await screen.findByText("mock-login");
    const notice = screen.queryByText("当前不是安全连接，添加到桌面和断网页面不可用");
    if (secure) expect(notice).toBeNull();
    else expect(notice).toBeInTheDocument();
  } finally {
    vi.unstubAllGlobals();
  }
});

it("HTTP 提示可以关闭，重新打开后保持关闭", async () => {
  vi.stubGlobal("isSecureContext", false);
  try {
    vi.mocked(api.listProjects).mockResolvedValue([]);
    const { unmount } = render(<App />);
    await screen.findByText("mock-projects");
    fireEvent.click(screen.getByRole("button", { name: "关闭非安全连接提示" }));
    expect(screen.queryByText(/当前不是安全连接/)).toBeNull();
    expect(screen.getByText("mock-projects")).toBeInTheDocument();
    unmount();
    render(<App />);
    await screen.findByText("mock-projects");
    expect(screen.queryByText(/当前不是安全连接/)).toBeNull();
  } finally {
    localStorage.removeItem("docket.insecureNoticeDismissed");
    vi.unstubAllGlobals();
  }
});
