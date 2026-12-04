import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";
import { ProjectsPage } from "./ProjectsPage";
import * as api from "./api";

vi.mock("./api", () => ({
  listArchivedProjects: vi.fn().mockResolvedValue([]),
  restoreProject: vi.fn().mockResolvedValue({ ok: true, archived: false }),
  listProjects: vi.fn().mockResolvedValue([{ id: 1, name: "Alpha" }]),
  createProject: vi.fn().mockResolvedValue({ id: 2, name: "Beta" }),
  renameProject: vi.fn().mockResolvedValue(undefined),
  duplicateProject: vi.fn().mockResolvedValue(undefined),
  deleteProject: vi.fn().mockResolvedValue({ ok: true, archived: true }),
  logout: vi.fn().mockResolvedValue(undefined),
}));

describe("ProjectsPage", () => {
  beforeEach(() => { vi.clearAllMocks(); });

  it("拒绝陈旧改名后读回名称，只有新确认才使用新历史代际", async () => {
    const list = vi.mocked(api.listProjects);
    list.mockResolvedValueOnce([{ id: 1, name: "旧列表名称", history_epoch: "4" }])
      .mockResolvedValueOnce([{ id: 1, name: "撤销后的名称", history_epoch: "5" }])
      .mockResolvedValueOnce([{ id: 1, name: "新确认名称", history_epoch: "5" }]);
    vi.mocked(api.renameProject).mockRejectedValueOnce({ code: "history_epoch_conflict" });
    render(<ProjectsPage onOpen={() => {}} />);
    fireEvent.click(await screen.findByRole("button", { name: "重命名" }));
    fireEvent.change(screen.getByDisplayValue("旧列表名称"), { target: { value: "旧意图" } });
    fireEvent.click(screen.getByRole("button", { name: "确定" }));
    expect(await screen.findByText("撤销后的名称")).toBeVisible();
    expect(screen.getByRole("status")).toHaveTextContent("项目历史已更新");
    expect(api.renameProject).toHaveBeenCalledExactlyOnceWith(1, "旧意图", "4");
    expect(screen.queryByDisplayValue("旧意图")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "重命名" }));
    fireEvent.change(screen.getByDisplayValue("撤销后的名称"), { target: { value: "新确认名称" } });
    fireEvent.click(screen.getByRole("button", { name: "确定" }));
    expect(await screen.findByText("新确认名称")).toBeVisible();
    expect(api.renameProject).toHaveBeenNthCalledWith(2, 1, "新确认名称", "5");
  });

  it("lists projects and opens one", async () => {
    const onOpen = vi.fn();
    render(<ProjectsPage onOpen={onOpen} />);
    await waitFor(() => screen.getByText("Alpha"));
    fireEvent.click(screen.getByText("Alpha"));
    expect(onOpen).toHaveBeenCalledWith(1);
  });

  // ---- 切片35 Task 1.2 二次点击确认模式 ----
  it("删除项目需二次确认：第一次点击进入确认态，第二次点击执行删除", async () => {
    render(<ProjectsPage onOpen={() => {}} />);
    await waitFor(() => screen.getByText("Alpha"));
    // 第一次点击：进入确认态，按钮文案变「确认删除」
    fireEvent.click(screen.getByRole("button", { name: "移出列表" }));
    expect(screen.getByRole("button", { name: "确认移出" })).toBeTruthy();
    expect(api.deleteProject).not.toHaveBeenCalled();
    // 第二次点击：执行删除
    fireEvent.click(screen.getByRole("button", { name: "确认移出" }));
    await waitFor(() => expect(api.deleteProject).toHaveBeenCalledWith(1));
  });

  it("移出项目后可从独立列表恢复原项目", async () => {
    const project = { id: 1, name: "Alpha" } as api.Project;
    vi.mocked(api.listProjects).mockResolvedValueOnce([project]).mockResolvedValueOnce([]).mockResolvedValueOnce([project]);
    vi.mocked(api.listArchivedProjects).mockResolvedValueOnce([]).mockResolvedValueOnce([project]).mockResolvedValueOnce([]);
    render(<ProjectsPage onOpen={() => {}} />);
    await screen.findByText("Alpha");
    fireEvent.click(screen.getByRole("button", { name: "移出列表" }));
    expect(screen.getByText("可恢复项目，素材及编辑历史会保留。")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "确认移出" }));
    fireEvent.click(await screen.findByText("已移出的项目 (1)"));
    fireEvent.click(screen.getByRole("button", { name: "恢复项目" }));
    expect(api.restoreProject).toHaveBeenCalledWith(1);
    expect(await screen.findByRole("button", { name: "移出列表" })).toBeVisible();
    expect(screen.queryByText("已移出的项目 (1)")).toBeNull();
  });

  it("取消移出项目，不调用后端", async () => {
    render(<ProjectsPage onOpen={() => {}} />);
    fireEvent.click(await screen.findByRole("button", { name: "移出列表" }));
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(api.deleteProject).not.toHaveBeenCalled();
    expect(screen.getByRole("button", { name: "移出列表" })).toBeVisible();
  });

  it("错误提示带 role=status 与 aria-live=polite（可访问性）", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ProjectsPage onOpen={() => {}} />);
    const err = await screen.findByRole("status");
    expect(err.getAttribute("aria-live")).toBe("polite");
  });

  // v5.0 P2-FE-1：卸载后迟到的 listProjects 响应不得 setState
  it("卸载后迟到的 listProjects 不触发更新", async () => {
    let resolveList!: (v: { id: number; name: string }[]) => void;
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
      () => new Promise((resolve) => { resolveList = resolve; }),
    );
    const { unmount } = render(<ProjectsPage onOpen={() => {}} />);
    unmount();
    await act(async () => {
      resolveList([{ id: 9, name: "Late" }]);
    });
    expect(screen.queryByText("Late")).toBeNull();
  });

  // v5.4 P2-FE-1：卸载后迟到的 create 失败不得 setErr
  it("卸载后迟到的 create 失败不更新错误态", async () => {
    let rejectCreate!: (e: Error) => void;
    (api.createProject as unknown as ReturnType<typeof vi.fn>).mockImplementationOnce(
      () => new Promise((_, reject) => { rejectCreate = reject; }),
    );
    const { unmount } = render(<ProjectsPage onOpen={() => {}} />);
    await screen.findByText("Alpha");
    fireEvent.change(screen.getByPlaceholderText("新项目名"), { target: { value: "X" } });
    fireEvent.click(screen.getByRole("button", { name: "新建" }));
    unmount();
    await act(async () => {
      rejectCreate(new Error("fail"));
    });
    expect(screen.queryByText("创建失败")).toBeNull();
  });

  // ---- 切片35 Task 1.2 二次点击确认：切换确认目标 ----
  it("切换确认目标：项目 A 确认态下点击项目 B 删除，A 复位、B 进入确认态", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([
      { id: 1, name: "Alpha" },
      { id: 2, name: "Beta" },
    ]);
    render(<ProjectsPage onOpen={() => {}} />);
    await screen.findByText("Alpha");
    // 点击项目 1 的删除按钮 → 进入确认态
    const del1 = screen.getAllByRole("button", { name: "移出列表" })[0];
    fireEvent.click(del1);
    expect(screen.getAllByRole("button", { name: "确认移出" }).length).toBe(1);
    // 点击项目 2 的删除按钮 → 项目 1 复位，项目 2 进入确认态
    const del2 = screen.getAllByRole("button", { name: "移出列表" })[0];
    fireEvent.click(del2);
    expect(screen.getAllByRole("button", { name: "确认移出" }).length).toBe(1);
    expect(screen.getAllByRole("button", { name: "移出列表" }).length).toBe(1);
    expect(api.deleteProject).not.toHaveBeenCalled();
  });

  it("v5.6 退出按钮调用 logout 并触发 onLogout", async () => {
    const onLogout = vi.fn();
    render(<ProjectsPage onOpen={() => {}} onLogout={onLogout} />);
    await screen.findByText("Alpha");
    fireEvent.click(screen.getByTitle("退出登录"));
    await waitFor(() => expect(api.logout).toHaveBeenCalled());
    expect(onLogout).toHaveBeenCalled();
  });

  // v5.31 错误提示优化：统一格式 [错误类型]：[描述 + 建议]
  it("加载项目失败时显示统一格式错误提示", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ProjectsPage onOpen={() => {}} />);
    const errEl = await screen.findByText(/加载项目失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  it("创建项目失败时显示统一格式错误提示", async () => {
    (api.createProject as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ProjectsPage onOpen={() => {}} />);
    await screen.findByText("Alpha");
    fireEvent.change(screen.getByPlaceholderText("新项目名"), { target: { value: "X" } });
    fireEvent.click(screen.getByRole("button", { name: "新建" }));
    const errEl = await screen.findByText(/创建失败：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("建议：");
  });

  it("删除项目失败时显示统一格式错误提示", async () => {
    (api.listProjects as unknown as ReturnType<typeof vi.fn>).mockResolvedValue([{ id: 1, name: "Alpha" }]);
    (api.deleteProject as unknown as ReturnType<typeof vi.fn>).mockRejectedValueOnce(new Error("fail"));
    render(<ProjectsPage onOpen={() => {}} />);
    await screen.findByText("Alpha");
    fireEvent.click(screen.getByRole("button", { name: "移出列表" }));
    fireEvent.click(screen.getByRole("button", { name: "确认移出" }));
    const errEl = await screen.findByText(/操作结果待核对：/);
    expect(errEl).toBeInTheDocument();
    expect(errEl.textContent).toContain("请查看刷新后的项目列表");
  });
});
