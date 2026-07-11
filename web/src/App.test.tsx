import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import App from "./App";
import * as api from "./api";

vi.mock("./api", async () => {
  const actual = await vi.importActual<typeof import("./api")>("./api");
  return {
    ...actual,
    listProjects: vi.fn(),
    health: vi.fn().mockResolvedValue({ ok: true }),
  };
});

vi.mock("./LoginPage", () => ({
  LoginPage: ({ onLoggedIn }: { onLoggedIn: () => void }) => (
    <button type="button" onClick={onLoggedIn}>mock-login</button>
  ),
}));

vi.mock("./ProjectsPage", () => ({
  ProjectsPage: () => <div>mock-projects</div>,
}));

vi.mock("./EditorPage", () => ({
  EditorPage: () => <div>mock-editor</div>,
}));

describe("App 会话恢复 (v5.5 P1-FE-1)", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("有效 cookie 时 listProjects 成功 → 直接进入项目列表", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockResolvedValueOnce([]);
    render(<App />);
    expect(screen.getByRole("status")).toHaveTextContent("加载中");
    await waitFor(() => expect(screen.getByText("mock-projects")).toBeInTheDocument());
    expect(screen.queryByText("mock-login")).toBeNull();
  });

  it("无会话时 listProjects 失败 → 显示登录页", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("401"));
    render(<App />);
    await waitFor(() => expect(screen.getByText("mock-login")).toBeInTheDocument());
    expect(screen.queryByText("mock-projects")).toBeNull();
  });
});
