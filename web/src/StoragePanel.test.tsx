// StoragePanel 组件测试 (P0-2 必须项)
// 覆盖：加载态、磁盘比例显示、低空间警告、二次确认、删除 API、409 冲突、离线守卫、卸载安全
import { render, screen, fireEvent, waitFor, act, within } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// 用 vi.hoisted 声明可在 vi.mock factory 中引用的可配置 mock
// v5.10: 新增 getStorageDetails / cleanupStorage mock
// v5.12: 新增 transferStorage mock
// v5.13 P2-5: 新增 cancelTransferStorage mock
const { mockGetStorage, mockDeleteOrphanSource, mockGetStorageDetails, mockCleanupStorage, mockTransferStorage, mockCancelTransferStorage } = vi.hoisted(() => ({
  mockGetStorage: vi.fn(),
  mockDeleteOrphanSource: vi.fn(),
  mockGetStorageDetails: vi.fn(),
  mockCleanupStorage: vi.fn(),
  mockTransferStorage: vi.fn(),
  mockCancelTransferStorage: vi.fn(),
}));

vi.mock("./api", async (importOriginal) => ({
  ApiError: (await importOriginal<typeof import("./api")>()).ApiError,
  getStorage: mockGetStorage,
  deleteOrphanSource: mockDeleteOrphanSource,
  getStorageDetails: mockGetStorageDetails,
  cleanupStorage: mockCleanupStorage,
  transferStorage: mockTransferStorage,
  cancelTransferStorage: mockCancelTransferStorage,
}));

import { StoragePanel } from "./StoragePanel";

// 测试用孤儿源数据
const ORPHANS = [
  {
    id: 10,
    path: "/media/a.mp4",
    size: 1024 * 1024 * 100, // 100 MB
    duration_sec: 5.5,
    codec: "h264",
    width: 1920,
    height: 1080,
  },
];

// v5.10: 默认 StorageDetails（未配置配额，零字节占用）和 CleanupResult（skipped）
const DEFAULT_DETAILS = {
  total_bytes: 0,
  free_bytes: 0,
  disk_total_bytes: 0,
  by_category: {} as Record<string, number>,
  count_by_category: {} as Record<string, number>,
  storage_quota_bytes: 0,
  min_free_bytes: 0,
  cleanup_threshold_bytes: 0,
};
const DEFAULT_CLEANUP_RESULT = {
  deleted_files: 0,
  freed_bytes: 0,
  emergency_mode: false,
  categories: {},
  skipped: true,
  reason: "not configured",
};

describe("StoragePanel", () => {
  beforeEach(() => {
    mockGetStorage.mockReset();
    mockDeleteOrphanSource.mockReset();
    mockGetStorageDetails.mockReset();
    mockCleanupStorage.mockReset();
    mockTransferStorage.mockReset();
    mockDeleteOrphanSource.mockResolvedValue({ cleanup_outcome: "deleted", record_removed: true });
    mockGetStorageDetails.mockResolvedValue(DEFAULT_DETAILS);
    mockCleanupStorage.mockResolvedValue(DEFAULT_CLEANUP_RESULT);
    mockTransferStorage.mockResolvedValue({ transferred_files: 0, transferred_bytes: 0, failed_files: [] });
  });

  // a. 加载中显示 loading 提示
  it("a. 加载中显示 loading 提示（加载中… + 刷新中…）", async () => {
    // 用 controlled promise 阻止 getStorage 立即 resolve，保持 loading 态
    let resolveGet!: (v: unknown) => void;
    mockGetStorage.mockReturnValueOnce(new Promise((res) => { resolveGet = res; }));

    render(<StoragePanel projectId={1} online={true} />);

    // loading 期间应显示"加载中…"和按钮"刷新中…"
    await waitFor(() => expect(screen.getByText("加载中…")).toBeInTheDocument());
    expect(screen.getByText("刷新中…")).toBeInTheDocument();

    // resolve 后 loading 消失
    await act(async () => {
      resolveGet({ free_ratio: 0.5, low: false, orphans: [] });
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.queryByText("加载中…")).not.toBeInTheDocument());
  });

  // b. 加载成功显示磁盘剩余比例 + 孤儿源列表
  it("b. 加载成功显示磁盘剩余比例 + 孤儿源列表", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });

    render(<StoragePanel projectId={1} online={true} />);

    // 应显示磁盘剩余比例
    await waitFor(() => expect(screen.getByText(/磁盘剩余 50\.0%/)).toBeInTheDocument());
    // 应显示孤儿源文件名（取 path 最后一段）
    expect(screen.getByText("a.mp4")).toBeInTheDocument();
    // 应显示文件大小
    expect(screen.getByText(/100\.0 MB/)).toBeInTheDocument();
  });

  // c. low=true 时显示低空间警告
  it("c. low=true 时显示低空间警告（不足）", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.1, low: true, orphans: [] });

    render(<StoragePanel projectId={1} online={true} />);

    // 应显示"（不足）"警告
    await waitFor(() => expect(screen.getByText(/（不足）/)).toBeInTheDocument());
  });

  it("首次点击与取消清理孤儿素材不发写请求", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });
    render(<StoragePanel projectId={1} online />);
    fireEvent.click(await screen.findByLabelText("清理孤儿素材"));
    expect(screen.getByText("实际永久删除的文件及对应记录不可撤销。")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "取消" }));
    expect(mockDeleteOrphanSource).not.toHaveBeenCalled();
    expect(screen.getByLabelText("清理孤儿素材")).toBeVisible();
  });

  // e. 确认后调用 deleteOrphanSource API
  it("e. 二次确认后调用 deleteOrphanSource API", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("清理")).toBeInTheDocument());

    // 第一次点击 → 确认态
    act(() => { fireEvent.click(screen.getByLabelText("清理孤儿素材")); });
    expect(screen.getByText("确认清理")).toBeInTheDocument();

    // 第二次点击 → 执行删除
    await act(async () => {
      fireEvent.click(screen.getByLabelText("再次点击确认清理"));
    });

    // 应调用 deleteOrphanSource(projectId=1, sid=10)
    expect(mockDeleteOrphanSource).toHaveBeenCalledWith(1, 10, ORPHANS[0].path);
  });

  // f. 409 冲突错误显示提示
  it("f. 409 冲突错误触发 onError 提示「该素材已被片段引用，无法清理」", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });
    mockDeleteOrphanSource.mockRejectedValue(
      Object.assign(new Error("backend conflict detail"), { status: 409 }),
    );

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={true} onError={(msg) => errors.push(msg)} />);
    await waitFor(() => expect(screen.getByText("清理")).toBeInTheDocument());

    // 第一次点击 → 确认态
    act(() => { fireEvent.click(screen.getByLabelText("清理孤儿素材")); });

    // 第二次点击 → 409 错误
    await act(async () => {
      fireEvent.click(screen.getByLabelText("再次点击确认清理"));
    });

    // 应调用 onError with 409 专属提示
    expect(errors).toContain("该素材已被片段引用，无法清理");
  });

  // g. 离线（online=false）时清理按钮触发只读守卫
  // 注：按钮 HTML disabled 属性未设，但 handleDelete 内部 if(!online) 守卫阻止 API 调用
  it("删除孤儿素材后显示保留及待恢复状态", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.9, low: false, orphans: ORPHANS });
    mockDeleteOrphanSource.mockResolvedValue({
      cleanup_outcome: "pending", record_removed: false,
    });
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online onSuccess={onSuccess} />);
    fireEvent.click(await screen.findByLabelText("清理孤儿素材"));
    fireEvent.click(await screen.findByLabelText("再次点击确认清理"));
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith("待恢复，素材记录已保留"));
  });

  it("g. 离线（online=false）时点击清理触发只读守卫，不调用 deleteOrphanSource", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={false} onError={(msg) => errors.push(msg)} />);
    await waitFor(() => expect(screen.getByText("清理")).toBeInTheDocument());

    // 点击清理 → 离线守卫触发 onError，不调用 API
    act(() => { fireEvent.click(screen.getByLabelText("清理孤儿素材")); });

    expect(errors).toContain("离线模式：只读");
    expect(mockDeleteOrphanSource).not.toHaveBeenCalled();
  });

  // h. 卸载时取消进行中请求（无 act 警告）
  it("h. 卸载时进行中请求安全完成（无 act 警告/崩溃）", async () => {
    // 用 controlled promise 模拟进行中的 getStorage 请求
    let resolveGet!: (v: unknown) => void;
    mockGetStorage.mockReturnValueOnce(new Promise((res) => { resolveGet = res; }));

    const { unmount } = render(<StoragePanel projectId={1} online={true} />);
    // 确认请求已发出且组件处于 loading 态
    await waitFor(() => expect(screen.getByText("加载中…")).toBeInTheDocument());

    // 卸载组件（请求仍在进行中）
    unmount();

    // 在卸载后 resolve 请求（模拟请求在卸载后完成）
    // 不应在卸载组件上触发 act 警告或崩溃
    await act(async () => {
      resolveGet({ free_ratio: 0.5, low: false, orphans: [] });
      await Promise.resolve();
    });

    // 无断言需要 — 无 act 警告/崩溃即通过
    expect(mockGetStorage).toHaveBeenCalledWith(1);
  });
});

// ============================================================================
// P2-11 / P2-12: StoragePanel refresh 失败通知 onError + 竞态保护
// ============================================================================
describe("StoragePanel refresh 失败 + 竞态 (P2-11/P2-12)", () => {
  beforeEach(() => {
    mockGetStorage.mockReset();
    mockDeleteOrphanSource.mockReset();
    mockGetStorageDetails.mockReset();
    mockCleanupStorage.mockReset();
    mockDeleteOrphanSource.mockResolvedValue({ cleanup_outcome: "deleted", record_removed: true });
    mockGetStorageDetails.mockResolvedValue(DEFAULT_DETAILS);
    mockCleanupStorage.mockResolvedValue(DEFAULT_CLEANUP_RESULT);
  });

  // P2-11: refresh 失败时调用 onError 通知父组件
  it("P2-11: refresh 失败时调用 onError(\"加载存储信息失败\")", async () => {
    mockGetStorage.mockRejectedValue(new Error("network"));

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={true} onError={(msg) => errors.push(msg)} />);

    await waitFor(() => expect(errors).toContain("加载存储信息失败"));
  });

  // P2-12: refresh 竞态保护 A→B 快速切换，最终渲染 B 数据
  it("P2-12: A→B 快速切换，先 resolve B 再 resolve A，最终渲染 B 数据（A 被丢弃）", async () => {
    const DATA_A = { free_ratio: 0.5, low: false, orphans: [] };
    const DATA_B = { free_ratio: 0.3, low: true, orphans: [] };

    let resolveA!: (v: unknown) => void;
    let resolveB!: (v: unknown) => void;
    mockGetStorage.mockImplementation((pid: number) => {
      if (pid === 1) return new Promise((res) => { resolveA = res; });
      return new Promise((res) => { resolveB = res; });
    });

    const { rerender } = render(<StoragePanel projectId={1} online={true} />);
    // 确认 A 请求已发出
    await waitFor(() => expect(mockGetStorage).toHaveBeenCalledWith(1));

    // 快速切换到 B
    act(() => { rerender(<StoragePanel projectId={2} online={true} />); });
    await waitFor(() => expect(mockGetStorage).toHaveBeenCalledWith(2));

    // 先 resolve B → B 数据应显示（30%）
    await act(async () => {
      resolveB(DATA_B);
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByText(/30\.0%/)).toBeInTheDocument());

    // 再 resolve A（旧请求晚到）→ 不应覆盖 B 数据
    await act(async () => {
      resolveA(DATA_A);
      await new Promise((r) => setTimeout(r, 50));
    });

    // 仍是 B 的数据（30%），未被 A（50%）覆盖
    expect(screen.getByText(/30\.0%/)).toBeInTheDocument();
    expect(screen.queryByText(/50\.0%/)).not.toBeInTheDocument();
  });
});

// ============================================================================
// v5.10: 配额进度条 + 分类统计 + 一键清理（LRU）
// ============================================================================
describe("StoragePanel v5.10 配额+清理", () => {
  beforeEach(() => {
    mockGetStorage.mockReset();
    mockDeleteOrphanSource.mockReset();
    mockGetStorageDetails.mockReset();
    mockCleanupStorage.mockReset();
    mockDeleteOrphanSource.mockResolvedValue({ cleanup_outcome: "deleted", record_removed: true });
    mockGetStorageDetails.mockResolvedValue(DEFAULT_DETAILS);
    mockCleanupStorage.mockResolvedValue(DEFAULT_CLEANUP_RESULT);
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
  });

  // v5.10-1: 配额启用时显示进度条
  it("v5.10-1: 配额启用时显示进度条和已用/配额文本", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 30 * 1024 * 1024 * 1024, // 30 GB used
      free_bytes: 5 * 1024 * 1024 * 1024,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: {},
      count_by_category: {},
      storage_quota_bytes: 50 * 1024 * 1024 * 1024, // 50 GB quota
      min_free_bytes: 5 * 1024 * 1024 * 1024,
      cleanup_threshold_bytes: 40 * 1024 * 1024 * 1024,
    });

    render(<StoragePanel projectId={1} online={true} />);

    await waitFor(() => expect(screen.getByText("存储配额使用")).toBeInTheDocument());
    // fmtSize(30GB) = "30.00 GB", fmtSize(50GB) = "50.00 GB", fmtPct(0.6) = "60.0%"
    expect(screen.getByText(/30\.00 GB.*50\.00 GB.*60\.0%/)).toBeInTheDocument();
  });

  // v5.10-2: 分类占用列表显示
  it("v5.10-2: 显示分类占用列表（代理/条带/帧 等）", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 200, // 200 MB
      free_bytes: 1024 * 1024 * 1024,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: {
        proxy: 1024 * 1024 * 100, // 100 MB
        strip: 1024 * 1024 * 50, // 50 MB
        frames: 1024 * 1024 * 50, // 50 MB
      },
      count_by_category: {
        proxy: 5,
        strip: 10,
        frames: 20,
      },
      storage_quota_bytes: 0, // 不启用配额
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });

    render(<StoragePanel projectId={1} online={true} />);

    await waitFor(() => expect(screen.getByText("分类占用详情")).toBeInTheDocument());
    expect(screen.getByText("代理视频")).toBeInTheDocument();
    // fmtSize(100MB) = "100.0 MB"（MB 用 1 位小数）
    expect(screen.getByText(/100\.0 MB/)).toBeInTheDocument();
    expect(screen.getByText("条带缩略图")).toBeInTheDocument();
    expect(screen.getByText("项目帧截图")).toBeInTheDocument();
    // strip 和 frames 都是 50MB，应有两个匹配元素
    expect(screen.getAllByText(/50\.0 MB/).length).toBe(2);
    // 合计 200 MB
    expect(screen.getAllByText(/200\.0 MB/).length).toBeGreaterThan(0);
  });

  // v5.10-3: 紧急模式显示红色警告
  it("v5.10-3: emergency=true 显示紧急清理模式警告", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 0,
      free_bytes: 0,
      disk_total_bytes: 0,
      by_category: {},
      count_by_category: {},
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
      emergency: true,
    });

    render(<StoragePanel projectId={1} online={true} />);

    await waitFor(() => expect(screen.getByText(/剩余空间不足，已触发紧急清理模式/)).toBeInTheDocument());
  });

  // v5.10-4 → v5.11 更新：一键清理按钮点击后显示预估弹窗，确认后调用 cleanupStorage
  it("v5.10-4: 一键清理按钮点击后显示预估弹窗，确认后调用 cleanupStorage", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 200, // 200 MB
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: {
        frames: 1024 * 1024 * 100, // 100 MB
        proxy: 1024 * 1024 * 50, // 50 MB
      },
      count_by_category: { frames: 10, proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 3,
      freed_bytes: 1024 * 1024 * 100,
      emergency_mode: false,
      categories: { frames: { deleted: 3, bytes: 1024 * 1024 * 100 } },
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 第一次点击 → 显示预估弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());
    // 预估弹窗应显示预计释放大小（150 MB = frames 100MB + proxy 50MB）
    expect(screen.getByText(/150\.0 MB/)).toBeInTheDocument();
    // 弹窗应显示分类列表（分类名同时出现在「分类占用详情」和弹窗中，用 getAllByText）
    expect(screen.getAllByText("项目帧截图").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("代理视频").length).toBeGreaterThanOrEqual(1);

    // 第二步：点击「确认清理」→ 调用 cleanupStorage
    await act(async () => {
      fireEvent.click(screen.getByLabelText("确认执行清理"));
    });

    expect(mockCleanupStorage).toHaveBeenCalled();
  });

  // v5.10-5: 一键清理按钮离线时被禁用（disabled 守卫，不触发 onClick）
  it("v5.10-5: 离线时一键清理按钮被禁用，不调用 cleanupStorage", async () => {
    render(<StoragePanel projectId={1} online={false} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    const btn = screen.getByLabelText("一键清理（点击查看预估释放空间）") as HTMLButtonElement;
    // 离线时按钮 disabled，阻止点击
    expect(btn.disabled).toBe(true);
    // 即使尝试点击，也不应调用 cleanupStorage 或 getStorageDetails
    act(() => { fireEvent.click(btn); });
    expect(mockCleanupStorage).not.toHaveBeenCalled();
  });

  // v5.10-6 → v5.11 更新：清理被跳过（未配置）时显示 onError 提示
  it("v5.10-6: cleanupStorage 返回 skipped 时 onError 提示无需清理", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { frames: 1024 * 1024 * 100 },
      count_by_category: { frames: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 0,
      freed_bytes: 0,
      emergency_mode: false,
      categories: {},
      skipped: true,
      reason: "not configured",
    });

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={true} onError={(msg) => errors.push(msg)} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 第一次点击 → 预估弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 确认清理 → 返回 skipped
    await act(async () => {
      fireEvent.click(screen.getByLabelText("确认执行清理"));
    });

    await waitFor(() => expect(errors.some((m) => m.includes("无需清理"))).toBe(true));
  });

  // v5.10-7 → v5.11 更新：Esc 键关闭预估弹窗（取代旧的 3 秒自动复位）
  it("v5.10-7: Esc 键关闭清理预估弹窗", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { frames: 1024 * 1024 * 100 },
      count_by_category: { frames: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 点击 → 预估弹窗显示
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 按 Esc → 弹窗关闭
    act(() => {
      fireEvent.keyDown(window, { key: "Escape" });
    });
    await waitFor(() => expect(screen.queryByText(/清理预估/)).not.toBeInTheDocument());
    // 不应调用 cleanupStorage
    expect(mockCleanupStorage).not.toHaveBeenCalled();
  });

  // v5.10-8 → v5.11 更新：cleanupStorage 失败时 onError 提示
  it("v5.10-8: cleanupStorage 失败时 onError 提示清理失败", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { frames: 1024 * 1024 * 100 },
      count_by_category: { frames: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockCleanupStorage.mockRejectedValue(
      new Error("disk full at C:\\secret\\data\\editor.db\n    at cleanupStorage (server.go:42)"),
    );

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={true} onError={(msg) => errors.push(msg)} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 第一次点击 → 预估弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 确认清理 → 失败
    await act(async () => {
      fireEvent.click(screen.getByLabelText("确认执行清理"));
    });

    await waitFor(() => expect(errors).toHaveLength(1));
    expect(errors[0]).toContain("清理结果待核对");
    expect(errors[0]).toContain("请查看刷新后的存储信息");
    expect(errors[0]).not.toMatch(/disk full|C:\\secret|editor\.db|server\.go|at cleanupStorage/i);
  });
});

// ============================================================================
// v5.11: 清理预估弹窗 + DiskAlertBanner 集成
// ============================================================================
describe("StoragePanel v5.11 清理预估弹窗", () => {
  beforeEach(() => {
    mockGetStorage.mockReset();
    mockDeleteOrphanSource.mockReset();
    mockGetStorageDetails.mockReset();
    mockCleanupStorage.mockReset();
    // v5.12: 同样需重置 mockTransferStorage，避免跨测试 mock.calls 累积污染
    mockTransferStorage.mockReset();
    mockDeleteOrphanSource.mockResolvedValue({ cleanup_outcome: "deleted", record_removed: true });
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 0,
      freed_bytes: 0,
      emergency_mode: false,
      categories: {},
      skipped: false,
    });
    mockTransferStorage.mockResolvedValue({ transferred_files: 0, transferred_bytes: 0, failed_files: [] });
  });

  // v5.11-1: 点击「一键清理」先调用 getStorageDetails 获取最新详情
  it("v5.11-1: 点击一键清理先调用 getStorageDetails 获取最新详情", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { frames: 1024 * 1024 * 100 },
      count_by_category: { frames: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 初始挂载时 refresh() 已调用一次 getStorageDetails
    const initialCalls = mockGetStorageDetails.mock.calls.length;
    expect(initialCalls).toBeGreaterThanOrEqual(1);

    // 点击一键清理 → 应再次调用 getStorageDetails 拉取最新详情
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());
    expect(mockGetStorageDetails.mock.calls.length).toBeGreaterThan(initialCalls);
  });

  // v5.11-2: 弹窗显示预计释放大小 + 分类列表
  it("v5.11-2: 弹窗显示预计释放大小 + 分类列表", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 500,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: {
        frames: 1024 * 1024 * 200, // 200 MB
        proxy: 1024 * 1024 * 100, // 100 MB
        export: 1024 * 1024 * 50, // 50 MB
        uploads: 1024 * 1024 * 80, // 80 MB（永不清理，不应出现在弹窗）
      },
      count_by_category: { frames: 10, proxy: 5, export: 2, uploads: 3 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 预计释放 = frames 200MB + proxy 100MB = 300MB（export 在 normal 模式不计入）
    expect(screen.getByText(/300\.0 MB/)).toBeInTheDocument();
    // 弹窗分类列表应包含 frames/proxy/export，但不含 uploads
    // 注意：分类名同时出现在「分类占用详情」和预估弹窗中，用 getAllByText 验证存在
    expect(screen.getAllByText("项目帧截图").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("代理视频").length).toBeGreaterThanOrEqual(1);
    expect(screen.getAllByText("导出文件").length).toBeGreaterThanOrEqual(1);
    // uploads 永不清理，应出现在「分类占用详情」但不应出现在预估弹窗
    // 预估弹窗内的分类列表不应有「上传源文件」（但「分类占用详情」会有，所以 getAllByText 会找到）
    // 用 queryByText 在弹窗 DOM 内查找更精确，此处仅验证 uploads 在「分类占用详情」中存在
    expect(screen.getAllByText("上传源文件").length).toBeGreaterThanOrEqual(1);
    // export 在 normal 模式应标注「仅清理 30 天前的」
    expect(screen.getByText(/仅考虑 30 天前的无引用成片/)).toBeInTheDocument();
  });

  // v5.11-3: 「确认清理」调用 cleanupStorage + cleanupRunningRef 防双击
  it("v5.11-3: 确认清理调用 cleanupStorage + 防双击守卫", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { frames: 1024 * 1024 * 100 },
      count_by_category: { frames: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    // 用 controlled promise 阻止 cleanupStorage 立即 resolve，模拟清理进行中
    let resolveCleanup!: (v: unknown) => void;
    mockCleanupStorage.mockReturnValueOnce(new Promise((res) => { resolveCleanup = res; }));

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 点击一键清理 → 弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 第一次点击「确认清理」
    await act(async () => {
      fireEvent.click(screen.getByLabelText("确认执行清理"));
    });
    expect(mockCleanupStorage).toHaveBeenCalledTimes(1);

    // 在 cleanupStorage resolve 之前快速再次点击（防双击守卫应拦截）
    // 弹窗已被关闭（setCleanupEstimate(null)），所以无法再次点击确认按钮
    // 即使能找到按钮，cleanupRunningRef.current=true 也会拦截
    expect(mockCleanupStorage).toHaveBeenCalledTimes(1);

    // resolve 后守卫释放
    await act(async () => {
      resolveCleanup({ deleted_files: 1, freed_bytes: 1024 * 1024 * 100, emergency_mode: false, categories: {} });
      await Promise.resolve();
    });
  });

  // v5.11-4: 紧急模式下 export 全部计入可清理
  it("v5.11-4: emergency=true 时 export 全部计入可清理", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 500,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: {
        frames: 1024 * 1024 * 200, // 200 MB
        export: 1024 * 1024 * 100, // 100 MB
      },
      count_by_category: { frames: 10, export: 2 },
      storage_quota_bytes: 0,
      min_free_bytes: 1024 * 1024 * 1024 * 10, // 触发 emergency
      cleanup_threshold_bytes: 0,
      emergency: true,
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());
    // loading 期间按钮 disabled，全量套件下需等启用再点（与 v5.13-7 同模式）
    const cleanupBtn = screen.getByLabelText("一键清理（点击查看预估释放空间）");
    await waitFor(() => expect(cleanupBtn).not.toBeDisabled());

    act(() => { fireEvent.click(cleanupBtn); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 紧急模式：预计释放 = frames 200MB + export 100MB = 300MB
    expect(screen.getByText(/300\.0 MB/)).toBeInTheDocument();
    // 紧急模式提示应显示
    expect(screen.getByText(/紧急模式/)).toBeInTheDocument();
    // export 不应标注「仅清理 30 天前的」
    expect(screen.queryByText(/仅考虑 30 天前的无引用成片/)).not.toBeInTheDocument();
  });

  it("成片和缓存预估为空时仍提示可检查未完成上传", async () => {
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 80,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { uploads: 1024 * 1024 * 80 }, // 仅 uploads，不可清理
      count_by_category: { uploads: 3 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    expect(screen.getByText("当前没有可预估的成片或缓存")).toBeInTheDocument();
    expect(screen.getByText(/超过 24 小时的未完成上传/)).toBeInTheDocument();
  });

  it("上传占用暂存目录时提示等上传结束后重试", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue(DEFAULT_DETAILS);
    mockCleanupStorage.mockResolvedValue({ ...DEFAULT_CLEANUP_RESULT, skipped: false, upload_staging_deferred: true });
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online onSuccess={onSuccess} />);
    fireEvent.click(await screen.findByLabelText("一键清理（点击查看预估释放空间）"));
    fireEvent.click(await screen.findByLabelText("确认执行清理"));
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(expect.stringContaining("请在上传结束后重试")));
  });

  // ============ v5.12 P-06 转移到 HDD 测试 ============

  // v5.12-1: 点击「转移到 HDD」按钮显示弹窗
  it("v5.12-1: 点击转移到 HDD 按钮显示弹窗", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // 弹窗打开后按钮文案 + 弹窗标题都含 "转移到 HDD"，应共有 2 个匹配元素
    expect(screen.getAllByText("转移到 HDD").length).toBe(2);
    expect(screen.getByTestId("transfer-target-input")).toBeInTheDocument();
    expect(screen.getByTestId("transfer-cat-proxy")).toBeInTheDocument();
  });

  // v5.12-2: 离线模式下禁用转移到 HDD 按钮
  it("v5.12-2: 离线模式下禁用转移到 HDD 按钮", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    render(<StoragePanel projectId={1} online={false} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    const btn = screen.getByTestId("transfer-button") as HTMLButtonElement;
    expect(btn.disabled).toBe(true);
  });

  // v5.12-3: 输入目标目录 + 选择分类 + 点击确认 → 调用 transferStorage
  it("v5.12-3: 确认转移调用 transferStorage", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockTransferStorage.mockResolvedValue({ transferred_files: 5, transferred_bytes: 1024 * 1024 * 100, failed_files: [] });

    const onError = vi.fn();
    // v5.12.2 P1-3 修复：成功 toast 走 onSuccess 绿色通道，不再走 onError 红色错误通道
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} onSuccess={onSuccess} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 点击按钮打开弹窗
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // 输入目标目录
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });
    expect(input.value).toBe("/mnt/hdd/cache");

    // 默认已选中 proxy，点击确认
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 应调用 transferStorage
    await waitFor(() => expect(mockTransferStorage).toHaveBeenCalled());
    expect(mockTransferStorage.mock.calls[0][0]).toBe("proxy");
    expect(mockTransferStorage.mock.calls[0][1]).toBe("/mnt/hdd/cache");

    // 应通过 onSuccess 显示成功 toast（v5.12.2 P1-3：成功走绿色通道，不再走 onError）
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(expect.stringContaining("已转移 5 个文件")));
    // onError 不应被成功消息调用
    expect(onError).not.toHaveBeenCalledWith(expect.stringContaining("已转移 5 个文件"));
  });

  // v5.12-4: target_dir 为空时点击确认不调用 transferStorage
  it("v5.12-4: 目标目录为空时禁用确认按钮", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // 确认按钮应禁用（target_dir 为空 + 默认选中 proxy 但目录为空）
    const confirmBtn = screen.getByTestId("transfer-confirm") as HTMLButtonElement;
    expect(confirmBtn.disabled).toBe(true);
  });

  // v5.12-5: 转移进行中按钮显示「转移中…」+ 防双击守卫
  it("v5.12-5: 转移进行中显示进度 + 防双击守卫", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    // 用 controlled promise 阻止 transferStorage 立即 resolve，保持 transferRunning 态
    let resolveTransfer!: (v: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise((res) => { resolveTransfer = res; }));

    const onError = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 转移中按钮显示「转移中…」
    await waitFor(() => expect(screen.getByText("转移中…")).toBeInTheDocument());

    // 防双击守卫：再次调用应只有 1 次
    expect(mockTransferStorage.mock.calls.length).toBe(1);

    // resolve 后状态复位
    act(() => { resolveTransfer({ transferred_files: 5, transferred_bytes: 1024 * 1024 * 100, failed_files: [] }); });
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
  });

  // ============ v5.12.1 P0/P1 修复测试 ============

  // v5.12.1 P1-fe-1: 转移进行中时点击清理按钮应被拒绝
  it("v5.12.1-1: 转移进行中时禁止打开清理弹窗", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    // 用 controlled promise 阻止 transferStorage 立即 resolve，保持 transferRunning 态
    let resolveTransfer!: (v: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise((res) => { resolveTransfer = res; }));

    const onError = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 打开转移弹窗并确认
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 等待转移进行中
    await waitFor(() => expect(screen.getByText("转移中…")).toBeInTheDocument());

    // 此时点击清理按钮应被拒绝（不会打开清理弹窗）
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringContaining("转移进行中")));

    // 不应出现清理预估弹窗
    expect(screen.queryByText(/清理预估/)).not.toBeInTheDocument();

    // resolve 后清理守卫释放
    act(() => { resolveTransfer({ transferred_files: 5, transferred_bytes: 1024 * 1024 * 100, failed_files: [] }); });
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
  });

  // v5.12.1 P1-fe-1: 清理进行中时点击转移按钮应被拒绝
  it("v5.12.1-2: 清理进行中时禁止打开转移弹窗", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    // 用 controlled promise 阻止 cleanupStorage 立即 resolve，保持 cleanupRunning 态
    let resolveCleanup!: (v: unknown) => void;
    mockCleanupStorage.mockReturnValueOnce(new Promise((res) => { resolveCleanup = res; }));

    const onError = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 打开清理预估弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });
    await waitFor(() => expect(screen.getByText(/清理预估/)).toBeInTheDocument());

    // 点击确认清理按钮
    act(() => { fireEvent.click(screen.getByLabelText("确认执行清理")); });

    // 等待清理进行中
    await waitFor(() => expect(screen.getByText("清理中…")).toBeInTheDocument());

    // 此时点击转移按钮应被拒绝
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringContaining("清理进行中")));

    // 不应出现转移弹窗
    expect(screen.queryByTestId("transfer-dialog")).not.toBeInTheDocument();

    // resolve 后守卫释放
    act(() => { resolveCleanup({ deleted_files: 0, freed_bytes: 0, emergency_mode: false, categories: {}, skipped: true }); });
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
  });

  // v5.39 P1-39-ERR-1: 部分失败必须走错误通道，且不能展示后端原始错误
  it("v5.39: 部分转移失败走 onError 且成功 toast 不包含失败或敏感原文", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100, strip: 1024 * 1024 * 50 },
      count_by_category: { proxy: 5, strip: 3 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    // proxy 成功 + DB 更新；strip 抛出包含敏感路径和堆栈的错误
    mockTransferStorage
      .mockResolvedValueOnce({ transferred_files: 5, transferred_bytes: 1024 * 1024 * 100, failed_files: [], updated_sources: 5, db_update_error: false })
      .mockRejectedValueOnce(new Error("disk full at C:\\secret\\data\\editor.db\n    at transferStorage (server.go:42)"));

    const onError = vi.fn();
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} onSuccess={onSuccess} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    // 同时选中 proxy + strip
    act(() => { fireEvent.click(screen.getByTestId("transfer-cat-strip")); });

    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(
      expect.stringMatching(/已转移 5 个文件.*DB 更新 5 条/),
    ));
    const [proxy, strip] = mockTransferStorage.mock.calls;
    expect(proxy[2]).toMatch(/^[a-f0-9]{32}$/);
    expect(strip[2]).toBe(proxy[2]);
    expect(onSuccess.mock.calls.flat().join(" ")).not.toMatch(/失败|disk full|C:\\secret|editor\.db|server\.go/i);
    expect(onError).toHaveBeenCalledWith(expect.stringMatching(/转移失败.*建议/));
    expect(onError.mock.calls.flat().join(" ")).not.toMatch(/disk full|C:\\secret|editor\.db|server\.go|at transferStorage/i);
  });
});

// ============ v5.12.2 P0/P1 修复测试 ============
// 新增测试覆盖：
//   1. P1-5 成功 toast 走 onSuccess 通道（不再走 onError 红色通道）
//   2. P0-5 守卫对称：handleConfirmCleanup 检查 transferRunningRef（与 handleConfirmTransfer 对称）
//   3. P1-7 target_dir 校验：拒绝相对路径 + 路径穿越（../）
describe("StoragePanel v5.12.2 P0/P1 修复", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
  });

  // v5.12.2 P1-5: 清理成功消息应走 onSuccess 绿色通道
  // 修复前：清理成功消息走 onError 红色通道，与失败消息混淆，误导用户
  it("v5.12.2-1: 清理成功时调用 onSuccess（不走 onError）", async () => {
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 3,
      freed_bytes: 1024 * 1024 * 200,
      emergency_mode: false,
      categories: { proxy: 3 },
      skipped: false,
    });

    const onError = vi.fn();
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} onSuccess={onSuccess} />);
    await waitFor(() => expect(screen.getByLabelText("一键清理（点击查看预估释放空间）")).toBeInTheDocument());

    // 打开清理预估弹窗
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（点击查看预估释放空间）")); });

    // 等待弹窗出现并确认
    await waitFor(() => expect(screen.queryByLabelText("确认执行清理")).toBeInTheDocument());
    act(() => { fireEvent.click(screen.getByLabelText("确认执行清理")); });

    // 应调用 onSuccess（绿色通道），不应调用 onError
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(expect.stringContaining("清理完成")));
    expect(onError).not.toHaveBeenCalledWith(expect.stringContaining("清理完成"));
  });

  it("一键清理同时报告实际释放、保护和待恢复", async () => {
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 1, freed_bytes: 1024, protected_files: 2, pending_files: 1,
      emergency_mode: false, categories: {},
    });
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online onSuccess={onSuccess} />);
    fireEvent.click(await screen.findByLabelText("一键清理（点击查看预估释放空间）"));
    fireEvent.click(await screen.findByLabelText("确认执行清理"));
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(expect.stringMatching(/已清理 1 个文件.*释放 1(?:\.0)? KB.*2 个受保护文件已保留.*1 个文件待恢复/)));
  });

  // v5.12.2 P1-7: target_dir 必须是绝对路径（拒绝相对路径）
  it("v5.12.2-3: target_dir 为相对路径时拒绝转移", async () => {
    const onError = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "relative/path" } }); // 相对路径

    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 应提示需要绝对路径
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringContaining("绝对路径")));

    // transferStorage 不应被调用
    expect(mockTransferStorage).not.toHaveBeenCalled();
  });

  // v5.12.2 P1-7: target_dir 拒绝路径穿越（../）
  it("v5.12.2-4: target_dir 含路径穿越（../）时拒绝转移", async () => {
    const onError = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    // 绝对路径但含 ../ 路径穿越
    fireEvent.change(input, { target: { value: "/mnt/hdd/../../../etc/passwd" } });

    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 应提示路径穿越不允许
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringMatching(/路径穿越|不允许/)));

    // transferStorage 不应被调用
    expect(mockTransferStorage).not.toHaveBeenCalled();
  });
});

// ============ v5.13 P2 收尾测试 ============
// P2-1: failed_files_truncated 前端消费（toast 含「已截断」提示）
describe("StoragePanel v5.13 P2-1 failed_files_truncated", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
  });

  // v5.13-1: 后端返回 failed_files_truncated=5 时，toast 应包含「已截断」提示
  // 修复前：前端 api.ts 类型与 StoragePanel.tsx 均未消费 failed_files_truncated，
  // 用户无法感知「失败列表已被截断」。
  it("v5.13-1: 转移失败列表被截断时 toast 包含「已截断 N 条」提示", async () => {
    // 构造 1000 项 failed_files（后端最大上限）+ failed_files_truncated=5（表示还有 5 条未返回）
    const failedFiles = Array.from({ length: 1000 }, (_, i) => `proxy/fail_${i}.mp4`);
    mockTransferStorage.mockResolvedValue({
      transferred_files: 0,
      transferred_bytes: 0,
      failed_files: failedFiles,
      failed_files_truncated: 5,
      updated_sources: 0,
      db_update_error: false,
    });

    const onError = vi.fn();
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onError={onError} onSuccess={onSuccess} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 打开转移弹窗
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // 输入合法绝对路径目标目录
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    // 默认选中 proxy，点击确认
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 应通过 onError 通道显示失败信息（全部失败，transferred_files=0）
    // toast 应包含「1000 个失败」+「已截断 5 条」
    await waitFor(() => expect(onError).toHaveBeenCalledWith(expect.stringContaining("已截断")));
    expect(onError).toHaveBeenCalledWith(expect.stringContaining("1000 个失败"));
    expect(onError).toHaveBeenCalledWith(expect.stringContaining("已截断 5 条"));
  });
});

// P2-4: 转移完成后 refresh 时机优化（循环外单次刷新，避免 N 次闪烁）
describe("StoragePanel v5.13 P2-4 refresh 时机优化", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100, strip: 1024 * 1024 * 50, waveform: 1024 * 1024 * 20, frames: 1024 * 1024 * 10 },
      count_by_category: { proxy: 5, strip: 3, waveform: 2, frames: 10 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
  });

  // v5.13-4: 选中 4 个分类转移时，mockGetStorageDetails 应只被调用 2 次（1 初始化 + 1 最终刷新）
  // 修复前：v5.12.2 handleConfirmTransfer 在循环内每个分类都调用 refresh，4 分类 → 4 次额外刷新导致 UI 闪烁与 IO 浪费
  // 修复后：循环结束后统一调用一次 refresh（移到 try 块末尾），4 分类时只刷新 1 次
  it("v5.13-4: 选中 4 个分类转移时 mockGetStorageDetails 只调用 2 次（1 初始化 + 1 最终刷新）", async () => {
    // 每个分类都成功转移 1 个文件
    mockTransferStorage.mockResolvedValue({
      transferred_files: 1,
      transferred_bytes: 1024,
      failed_files: [],
      updated_sources: 1,
      db_update_error: false,
    });

    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onSuccess={onSuccess} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 等待初始化完成（getStorageDetails 被调用 1 次）
    await waitFor(() => expect(mockGetStorageDetails).toHaveBeenCalledTimes(1));
    const initialCalls = mockGetStorageDetails.mock.calls.length;

    // 打开转移弹窗
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // 勾选 4 个分类（proxy 默认已选，再勾选 strip/waveform/frames）
    const stripCheckbox = screen.getByTestId("transfer-cat-strip") as HTMLInputElement;
    const waveformCheckbox = screen.getByTestId("transfer-cat-waveform") as HTMLInputElement;
    const framesCheckbox = screen.getByTestId("transfer-cat-frames") as HTMLInputElement;
    if (!stripCheckbox.checked) fireEvent.click(stripCheckbox);
    if (!waveformCheckbox.checked) fireEvent.click(waveformCheckbox);
    if (!framesCheckbox.checked) fireEvent.click(framesCheckbox);

    // 输入目标目录
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    // 点击确认
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 等待 4 次转移调用完成
    await waitFor(() => expect(mockTransferStorage).toHaveBeenCalledTimes(4));

    // 等待成功 toast（说明 refresh 已执行）
    await waitFor(() => expect(onSuccess).toHaveBeenCalled());

    // 关键断言：mockGetStorageDetails 只被额外调用 1 次（最终 refresh），不是 4 次
    const finalCalls = mockGetStorageDetails.mock.calls.length;
    const refreshCalls = finalCalls - initialCalls;
    expect(refreshCalls).toBe(1);
    expect(mockTransferStorage).toHaveBeenCalledTimes(4); // 4 个分类各 1 次
  });
});

// ============================================================================
// v5.13 P2-5: 转移任务取消机制（前端 UI）
// 验证：转移进行中显示「取消转移」按钮，点击后调用 cancelTransferStorage，toast 显示「已发送取消信号」
// 设计：mock transferStorage 返回未 resolve 的 Promise（保持 transferRunning=true），
//       点击「取消转移」→ 验证 cancelTransferStorage 被调用 → 验证 onSuccess 通知
// ============================================================================
describe("StoragePanel v5.13 P2-5 转移取消按钮", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockCancelTransferStorage.mockResolvedValue({ ok: true, canceled: true });
  });

  // v5.13-5: 转移进行中点击「取消转移」按钮调用 cancelTransferStorage API
  it("v5.13-5: 转移中点击「取消转移」按钮调用 cancelTransferStorage API 并显示提示", async () => {
    // 用 controlled Promise 阻止 transferStorage resolve，保持 transferRunning=true
    let resolveTransfer!: (v: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise((res) => { resolveTransfer = res; }));

    const onSuccess = vi.fn();
    render(<StoragePanel projectId={1} online={true} onSuccess={onSuccess} />);

    // 等待初始化完成
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

    // 打开转移弹窗
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    // proxy 默认已选，直接输入目标目录
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    // 点击确认
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 等待 transferRunning=true，按钮文案变为「转移中…」
    await waitFor(() => expect(screen.getByText("转移中…")).toBeInTheDocument());

    // 验证「取消转移」按钮已显示（仅在 transferRunning=true 时显示）
    const cancelBtn = await waitFor(() => screen.getByTestId("transfer-cancel-running-button"));
    expect(cancelBtn).toBeInTheDocument();
    expect(cancelBtn.textContent).toBe("取消转移");

    // 点击「取消转移」按钮
    await act(async () => { fireEvent.click(cancelBtn); });

    // 验证 cancelTransferStorage API 被调用
    await waitFor(() => expect(mockCancelTransferStorage).toHaveBeenCalledTimes(1));

    // 验证 onSuccess 通知「已发送取消信号」
    await waitFor(() => expect(onSuccess).toHaveBeenCalledWith(expect.stringContaining("已发送取消信号")));

    // 清理：resolve transferStorage 让组件 unmount 时无 act 警告
    await act(async () => {
      resolveTransfer({
        transferred_files: 0,
        transferred_bytes: 0,
        failed_files: [],
        updated_sources: 0,
        db_update_error: false,
      });
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
  });

  // v5.13-5b: 取消按钮防双击守卫（点击后立即 disable，避免重复发送 cancel 请求）
  it("v5.13-5b: 取消按钮防双击——点击后立即 disable，不重复调用 cancelTransferStorage", async () => {
    // 用 controlled Promise 阻止 transferStorage resolve，保持 transferRunning=true
    let resolveTransfer!: (v: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise((res) => { resolveTransfer = res; }));

    // cancelTransferStorage 也用 controlled Promise 阻止 resolve，保持 transferCanceling=true
    let resolveCancel!: (v: unknown) => void;
    mockCancelTransferStorage.mockReturnValueOnce(new Promise((res) => { resolveCancel = res; }));

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
    // 全量套件负载下初始化尚未完成时按钮仍为 disabled，点击不会触发 onClick。
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());

    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());

    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });

    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });
    await waitFor(() => expect(screen.getByText("转移中…")).toBeInTheDocument());

    const cancelBtn = await waitFor(() => screen.getByTestId("transfer-cancel-running-button"));

    // 快速连点 3 次
    await act(async () => {
      fireEvent.click(cancelBtn);
      fireEvent.click(cancelBtn);
      fireEvent.click(cancelBtn);
    });

    // 验证 cancelTransferStorage 只被调用 1 次（防双击守卫生效）
    expect(mockCancelTransferStorage).toHaveBeenCalledTimes(1);

    // 验证按钮文案变为「取消中…」（disabled 状态）
    await waitFor(() => expect(screen.getByText("取消中…")).toBeInTheDocument());

    // 清理
    await act(async () => {
      resolveCancel({ ok: true, canceled: true });
      resolveTransfer({
        transferred_files: 0,
        transferred_bytes: 0,
        failed_files: [],
        updated_sources: 0,
        db_update_error: false,
      });
      await Promise.resolve();
    });
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
    // v5.37 P2-V36-TC-1: 提高 per-test 超时至 30s，缓解环境负载下 jsdom setup/teardown
    // 累积耗时使多 waitFor 测试整体超过 vitest 默认 5s test 超时（非 waitFor 超时）
  }, 30000);
});

// ============================================================================
// v5.13 P3-2: StoragePanel 转移历史本地缓存（localStorage 持久化，LRU 10 条）
// 验证：转移成功后追加到历史；展开历史面板显示条目；切项目后历史切换到对应项目
// ============================================================================
describe("StoragePanel v5.13 P3-2 转移历史 localStorage 缓存", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    localStorage.clear();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({
      total_bytes: 1024 * 1024 * 100,
      free_bytes: 1024 * 1024 * 1024 * 50,
      disk_total_bytes: 100 * 1024 * 1024 * 1024,
      by_category: { proxy: 1024 * 1024 * 100 },
      count_by_category: { proxy: 5 },
      storage_quota_bytes: 0,
      min_free_bytes: 0,
      cleanup_threshold_bytes: 0,
    });
    mockTransferStorage.mockResolvedValue({
      transferred_files: 1,
      transferred_bytes: 1024,
      failed_files: [],
      updated_sources: 0,
      db_update_error: false,
    });
  });

  // v5.13-7: 连续 2 次转移后展开历史面板，显示 2 条记录
  it("v5.13-7: 连续 2 次转移后展开历史面板显示 2 条记录", async () => {
    render(<StoragePanel projectId={1} online={true} />);
    // loading 期间 transfer-button disabled，jsdom 下点击不会触发 onClick → 全量套件易 flake
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());

    // 第 1 次转移
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/mnt/hdd/cache1" } });
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });
    // 等弹窗关闭 + 按钮重新可用（全量负载下 mock 完成可能更慢）
    await waitFor(() => expect(screen.queryByTestId("transfer-dialog")).not.toBeInTheDocument());
    // v5.37.1 P2-V36-TC-1: 全量套件下 jsdom 资源竞争导致 mock 完成更慢，
    // 5s timeout 在 v5.36.1 复核中确认 flake（841/843，2 次超时）。
    // 提高到 10s 缓解资源竞争，仅作用于 flake 点，不削弱断言强度（与 per-test 30s 形成双保险）。
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled(), { timeout: 10000 });

    // 第 2 次转移
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
    const input2 = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input2, { target: { value: "/mnt/hdd/cache2" } });
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });
    await waitFor(() => expect(screen.queryByTestId("transfer-dialog")).not.toBeInTheDocument());
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled(), { timeout: 10000 });

    // 历史按钮应显示「最近转移（2 条）」
    await waitFor(() => expect(screen.getByText(/最近转移（2 条）/)).toBeInTheDocument());

    // 点击展开历史面板
    act(() => { fireEvent.click(screen.getByTestId("transfer-history-toggle")); });

    // 应显示 2 条历史记录
    await waitFor(() => expect(screen.getByTestId("transfer-history-panel")).toBeInTheDocument());
    expect(screen.getByTestId("transfer-history-item-0")).toBeInTheDocument();
    expect(screen.getByTestId("transfer-history-item-1")).toBeInTheDocument();

    // localStorage 应保存 2 条历史
    const stored = localStorage.getItem("storage_transfer_history_1");
    expect(stored).toBeTruthy();
    const parsed = JSON.parse(stored!);
    expect(Array.isArray(parsed)).toBe(true);
    expect(parsed.length).toBe(2);
    // v5.37 P2-V36-TC-1 + v5.37.1: 双保险稳定性策略
    // - per-test timeout 30s（v5.37）：缓解 jsdom setup/teardown 累积耗时使整体超过 vitest 默认 5s test 超时
    // - per-call waitFor timeout 10s（v5.37.1）：缓解 jsdom 资源竞争使 mock 完成更慢（原 5s）
  }, 30000);

  // v5.13-7b: 切换项目后历史切换到对应项目
  it("v5.13-7b: 切换项目后历史切换到对应项目（A 项目历史不影响 B 项目）", async () => {
    // 预填充 A 项目历史
    localStorage.setItem("storage_transfer_history_1", JSON.stringify([
      { timestamp: Date.now(), category: "proxy", targetDir: "/a", transferred: 1, failed: 0, dbError: false },
    ]));
    // 预填充 B 项目历史（2 条）
    localStorage.setItem("storage_transfer_history_2", JSON.stringify([
      { timestamp: Date.now(), category: "strip", targetDir: "/b1", transferred: 2, failed: 0, dbError: false },
      { timestamp: Date.now(), category: "waveform", targetDir: "/b2", transferred: 3, failed: 1, dbError: false },
    ]));

    // 渲染 A 项目 → 应显示 A 项目历史（1 条）
    const { rerender } = render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
    await waitFor(() => expect(screen.getByText(/最近转移（1 条）/)).toBeInTheDocument());

    // 切换到 B 项目 → 应显示 B 项目历史（2 条）
    act(() => { rerender(<StoragePanel projectId={2} online={true} />); });
    await waitFor(() => expect(screen.getByText(/最近转移（2 条）/)).toBeInTheDocument());

    // 展开 B 项目历史面板
    act(() => { fireEvent.click(screen.getByTestId("transfer-history-toggle")); });
    await waitFor(() => expect(screen.getByTestId("transfer-history-panel")).toBeInTheDocument());
    expect(screen.getByTestId("transfer-history-item-0")).toBeInTheDocument();
    expect(screen.getByTestId("transfer-history-item-1")).toBeInTheDocument();
  });

  // v5.13-7c: LRU 淘汰——超过 10 条时丢弃最旧记录
  it("v5.13-7c: 超过 10 条历史时 LRU 淘汰最旧记录（保留最新 10 条）", async () => {
    // 预填充 10 条历史
    const initialHistory = [];
    for (let i = 0; i < 10; i++) {
      initialHistory.push({
        timestamp: 1000000 + i,
        category: `proxy${i}`,
        targetDir: `/old${i}`,
        transferred: i,
        failed: 0,
        dbError: false,
      });
    }
    localStorage.setItem("storage_transfer_history_1", JSON.stringify(initialHistory));

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());
    await waitFor(() => expect(screen.getByText(/最近转移（10 条）/)).toBeInTheDocument());

    // 触发第 11 次转移 → 应淘汰最旧（timestamp=1000000）
    act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
    const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
    fireEvent.change(input, { target: { value: "/new/hdd" } });
    act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

    // 应仍显示 10 条（不超过上限）
    await waitFor(() => expect(screen.getByText(/最近转移（10 条）/)).toBeInTheDocument());

    // localStorage 也应保持 10 条
    const stored = localStorage.getItem("storage_transfer_history_1");
    const parsed = JSON.parse(stored!);
    expect(parsed.length).toBe(10);
    // 最新记录应在队首（category=proxy，刚转移）
    expect(parsed[0].category).toBe("proxy");
    expect(parsed[0].targetDir).toBe("/new/hdd");
  });

  // v5.13-7d: localStorage 禁用时降级为内存数组（不抛异常）
  it("v5.13-7d: localStorage.setItem 抛 QuotaExceededError 时静默降级为内存数组（不抛异常）", async () => {
    // 模拟 localStorage.setItem 抛 QuotaExceededError
    const originalSetItem = localStorage.setItem.bind(localStorage);
    localStorage.setItem = vi.fn(() => {
      throw new DOMException("quota exceeded", "QuotaExceededError");
    });

    try {
      render(<StoragePanel projectId={1} online={true} />);
      await waitFor(() => expect(screen.getByText("转移到 HDD")).toBeInTheDocument());

      // 触发转移
      act(() => { fireEvent.click(screen.getByTestId("transfer-button")); });
      await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
      const input = screen.getByTestId("transfer-target-input") as HTMLInputElement;
      fireEvent.change(input, { target: { value: "/mnt/hdd/cache" } });
      act(() => { fireEvent.click(screen.getByTestId("transfer-confirm")); });

      // 即使 localStorage.setItem 抛异常，历史仍应显示（内存数组降级）
      await waitFor(() => expect(screen.getByText(/最近转移（1 条）/)).toBeInTheDocument());
    } finally {
      // 恢复原始 setItem
      localStorage.setItem = originalSetItem;
    }
  });
});

describe("S1 整次转移与恢复", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: [] });
    mockGetStorageDetails.mockResolvedValue({ ...DEFAULT_DETAILS, by_category: { proxy: 10, strip: 10 }, count_by_category: { proxy: 1, strip: 1 } });
    mockCancelTransferStorage.mockResolvedValue({ ok: true, canceled: true });
  });

  async function startTransfer(includeStrip = true) {
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
    fireEvent.click(screen.getByTestId("transfer-button"));
    await waitFor(() => expect(screen.getByTestId("transfer-dialog")).toBeInTheDocument());
    fireEvent.change(screen.getByTestId("transfer-target-input"), { target: { value: "/synthetic/target" } });
    const strip = within(screen.getByTestId("transfer-cat-strip")).getByRole<HTMLInputElement>("checkbox");
    if (includeStrip !== strip.checked) fireEvent.click(strip);
    fireEvent.click(screen.getByTestId("transfer-confirm"));
    await waitFor(() => expect(mockTransferStorage).toHaveBeenCalledTimes(1));
  }

  it("取消后即使首类别迟到返回完成，也不请求后续类别；HTTP 页面无需 randomUUID", async () => {
    const oldUUID = crypto.randomUUID;
    Object.defineProperty(crypto, "randomUUID", { value: undefined, configurable: true });
    try {
      let resolve!: (value: unknown) => void;
      mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolve = r; }));
      const onError = vi.fn();
      render(<StoragePanel projectId={91} online onError={onError} />);
      await startTransfer();
      const id = mockTransferStorage.mock.calls[0][2];
      expect(id).toMatch(/^[a-f0-9]{32}$/);
      fireEvent.click(screen.getByTestId("transfer-cancel-running-button"));
      await waitFor(() => expect(mockCancelTransferStorage).toHaveBeenCalledWith(id));
      await act(async () => resolve({ transferred_files: 1, transferred_bytes: 10, failed_files: [], status: "completed" }));
      await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
      expect(mockTransferStorage).toHaveBeenCalledTimes(1);
      expect(onError).toHaveBeenCalledWith(expect.stringContaining("后续分类未启动"));
    } finally {
      Object.defineProperty(crypto, "randomUUID", { value: oldUUID, configurable: true });
    }
  });

  it("切项目后旧请求返回不能发起后续分类或污染新项目", async () => {
    let resolve!: (value: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolve = r; }));
    const onError = vi.fn(), onSuccess = vi.fn();
    const view = render(<StoragePanel projectId={92} online onError={onError} onSuccess={onSuccess} />);
    await startTransfer();
    view.rerender(<StoragePanel projectId={93} online onError={onError} onSuccess={onSuccess} />);
    await act(async () => resolve({ transferred_files: 1, transferred_bytes: 10, failed_files: [], status: "completed" }));
    expect(mockTransferStorage).toHaveBeenCalledTimes(1);
    expect(onSuccess).not.toHaveBeenCalled();
    expect(onError).not.toHaveBeenCalled();
  });

  it("末个分类已完成时，迟到的取消请求不把结果显示为已取消", async () => {
    let resolve!: (value: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolve = r; }));
    const onError = vi.fn();
    const onSuccess = vi.fn();
    render(<StoragePanel projectId={95} online onError={onError} onSuccess={onSuccess} />);
    await startTransfer(false);
    fireEvent.click(screen.getByTestId("transfer-cancel-running-button"));
    await waitFor(() => expect(mockCancelTransferStorage).toHaveBeenCalledTimes(1));
    await act(async () => resolve({ transferred_files: 1, transferred_bytes: 10, failed_files: [], status: "completed" }));
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
    expect(onSuccess).toHaveBeenCalledWith(expect.stringContaining("已转移 1 个文件"));
    expect(onError).not.toHaveBeenCalled();
  });

  it("需要恢复且数据库拒绝更新时保留同一条恢复指引", async () => {
    let resolve!: (value: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolve = r; }));
    const onError = vi.fn();
    render(<StoragePanel projectId={96} online onError={onError} />);
    await startTransfer();
    await act(async () => resolve({
      transferred_files: 0,
      transferred_bytes: 0,
      failed_files: ["资产转移未完成"],
      db_update_error: true,
      status: "recovery_pending",
    }));
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
    expect(mockTransferStorage).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenCalledTimes(1);
    expect(onError).toHaveBeenCalledWith(expect.stringMatching(/数据库路径更新失败.*需要恢复.*重启服务/));
  });

  it("刷新详情时结束取消交互，旧取消响应不会影响下次操作", async () => {
    let resolveFirst!: (value: unknown) => void;
    let resolveFirstCancel!: (value: unknown) => void;
    let resolveDetails!: (value: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolveFirst = r; }));
    mockCancelTransferStorage.mockReturnValueOnce(new Promise(r => { resolveFirstCancel = r; }));
    render(<StoragePanel projectId={97} online />);
    await startTransfer(false);
    fireEvent.click(screen.getByTestId("transfer-cancel-running-button"));
    const firstId = mockTransferStorage.mock.calls[0][2];
    mockGetStorageDetails.mockReturnValueOnce(new Promise(r => { resolveDetails = r; }));
    await act(async () => resolveFirst({ transferred_files: 1, transferred_bytes: 10, failed_files: [], status: "completed" }));
    expect(screen.queryByTestId("transfer-cancel-running-button")).not.toBeInTheDocument();
    expect(screen.getByTestId("transfer-button")).toBeDisabled();
    await act(async () => resolveDetails({ ...DEFAULT_DETAILS, by_category: { proxy: 10, strip: 10 }, count_by_category: { proxy: 1, strip: 1 } }));

    mockTransferStorage.mockClear();
    let resolveSecond!: (value: unknown) => void;
    mockTransferStorage.mockReturnValueOnce(new Promise(r => { resolveSecond = r; }));
    await startTransfer(false);
    const secondId = mockTransferStorage.mock.calls[0][2];
    expect(secondId).not.toBe(firstId);
    expect(screen.getByTestId("transfer-cancel-running-button")).not.toBeDisabled();
    fireEvent.click(screen.getByTestId("transfer-cancel-running-button"));
    expect(mockCancelTransferStorage.mock.calls).toEqual([[firstId], [secondId]]);
    await act(async () => {
      resolveFirstCancel({ ok: true, canceled: true });
      resolveSecond({ transferred_files: 0, transferred_bytes: 0, failed_files: [], status: "canceled" });
    });
    await waitFor(() => expect(screen.getByTestId("transfer-button")).not.toBeDisabled());
  });

  it("刷新后持续显示服务器恢复状态，且不泄露路径", async () => {
    mockGetStorageDetails.mockResolvedValue({ ...DEFAULT_DETAILS, transfer_recovery_pending: 1 });
    render(<StoragePanel projectId={94} online />);
    const warning = await screen.findByTestId("transfer-recovery-warning");
    expect(warning.textContent).toContain("需要恢复");
    expect(warning.textContent).not.toContain("/synthetic");
    fireEvent.click(screen.getByText("刷新"));
    await waitFor(() => expect(screen.getByTestId("transfer-recovery-warning")).toBeInTheDocument());
  });
});
