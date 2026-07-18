// StoragePanel 组件测试 (P0-2 必须项)
// 覆盖：加载态、磁盘比例显示、低空间警告、二次确认、删除 API、409 冲突、离线守卫、卸载安全
import { render, screen, fireEvent, waitFor, act } from "@testing-library/react";
import { describe, it, expect, vi, beforeEach } from "vitest";

// 用 vi.hoisted 声明可在 vi.mock factory 中引用的可配置 mock
// v5.10: 新增 getStorageDetails / cleanupStorage mock
const { mockGetStorage, mockDeleteOrphanSource, mockGetStorageDetails, mockCleanupStorage } = vi.hoisted(() => ({
  mockGetStorage: vi.fn(),
  mockDeleteOrphanSource: vi.fn(),
  mockGetStorageDetails: vi.fn(),
  mockCleanupStorage: vi.fn(),
}));

vi.mock("./api", () => ({
  getStorage: mockGetStorage,
  deleteOrphanSource: mockDeleteOrphanSource,
  getStorageDetails: mockGetStorageDetails,
  cleanupStorage: mockCleanupStorage,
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
    mockDeleteOrphanSource.mockResolvedValue({ ok: true });
    mockGetStorageDetails.mockResolvedValue(DEFAULT_DETAILS);
    mockCleanupStorage.mockResolvedValue(DEFAULT_CLEANUP_RESULT);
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

  // d. 点击清理按钮触发二次确认（3 秒复位）
  it("d. 点击清理按钮触发二次确认，3 秒后自动复位", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });

      render(<StoragePanel projectId={1} online={true} />);
      await waitFor(() => expect(screen.getByText("清理")).toBeInTheDocument());

      // 第一次点击 → 进入确认态，按钮变为"确认清理"
      act(() => { fireEvent.click(screen.getByLabelText("清理孤儿素材")); });
      expect(screen.getByText("确认清理")).toBeInTheDocument();

      // 推进 3 秒 → 自动复位回"清理"
      act(() => { vi.advanceTimersByTime(3000); });
      expect(screen.getByText("清理")).toBeInTheDocument();
      expect(screen.queryByText("确认清理")).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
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
    expect(mockDeleteOrphanSource).toHaveBeenCalledWith(1, 10);
  });

  // f. 409 冲突错误显示提示
  it("f. 409 冲突错误触发 onError 提示「该素材已被片段引用，无法清理」", async () => {
    mockGetStorage.mockResolvedValue({ free_ratio: 0.5, low: false, orphans: ORPHANS });
    mockDeleteOrphanSource.mockRejectedValue(new Error("delete orphan source failed: 409"));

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
    mockDeleteOrphanSource.mockResolvedValue({ ok: true });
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
    mockDeleteOrphanSource.mockResolvedValue({ ok: true });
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

  // v5.10-4: 一键清理按钮二次确认 + 调用 cleanupStorage API
  it("v5.10-4: 一键清理按钮二次确认后调用 cleanupStorage", async () => {
    mockCleanupStorage.mockResolvedValue({
      deleted_files: 3,
      freed_bytes: 1024 * 1024 * 100,
      emergency_mode: false,
      categories: { frames: { deleted: 3, bytes: 1024 * 1024 * 100 } },
    });

    render(<StoragePanel projectId={1} online={true} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 第一次点击 → 确认态
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（LRU 自动清理可重新生成的文件）")); });
    expect(screen.getByText("确认执行清理？")).toBeInTheDocument();

    // 第二次点击 → 执行清理
    await act(async () => {
      fireEvent.click(screen.getByLabelText("再次点击确认执行 LRU 清理"));
    });

    // 应调用 cleanupStorage（无参数）
    expect(mockCleanupStorage).toHaveBeenCalled();
  });

  // v5.10-5: 一键清理按钮离线时被禁用（disabled 守卫，不触发 onClick）
  it("v5.10-5: 离线时一键清理按钮被禁用，不调用 cleanupStorage", async () => {
    render(<StoragePanel projectId={1} online={false} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    const btn = screen.getByLabelText("一键清理（LRU 自动清理可重新生成的文件）") as HTMLButtonElement;
    // 离线时按钮 disabled，阻止点击
    expect(btn.disabled).toBe(true);
    // 即使尝试点击，也不应调用 cleanupStorage
    act(() => { fireEvent.click(btn); });
    expect(mockCleanupStorage).not.toHaveBeenCalled();
  });

  // v5.10-6: 清理被跳过（未配置）时显示 onError 提示
  it("v5.10-6: cleanupStorage 返回 skipped 时 onError 提示无需清理", async () => {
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

    // 第一次点击 → 确认态
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（LRU 自动清理可重新生成的文件）")); });

    // 第二次点击 → 执行清理（返回 skipped）
    await act(async () => {
      fireEvent.click(screen.getByLabelText("再次点击确认执行 LRU 清理"));
    });

    await waitFor(() => expect(errors.some((m) => m.includes("无需清理"))).toBe(true));
  });

  // v5.10-7: 一键清理二次确认 3 秒自动复位
  it("v5.10-7: 一键清理二次确认 3 秒后自动复位", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      render(<StoragePanel projectId={1} online={true} />);
      await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

      // 第一次点击 → 确认态
      act(() => { fireEvent.click(screen.getByLabelText("一键清理（LRU 自动清理可重新生成的文件）")); });
      expect(screen.getByText("确认执行清理？")).toBeInTheDocument();

      // 推进 3 秒 → 自动复位
      act(() => { vi.advanceTimersByTime(3000); });
      expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument();
      expect(screen.queryByText("确认执行清理？")).not.toBeInTheDocument();
    } finally {
      vi.useRealTimers();
    }
  });

  // v5.10-8: cleanupStorage 失败时 onError 提示
  it("v5.10-8: cleanupStorage 失败时 onError 提示清理失败", async () => {
    mockCleanupStorage.mockRejectedValue(new Error("disk error"));

    const errors: string[] = [];
    render(<StoragePanel projectId={1} online={true} onError={(msg) => errors.push(msg)} />);
    await waitFor(() => expect(screen.getByText("一键清理（LRU）")).toBeInTheDocument());

    // 第一次点击 → 确认态
    act(() => { fireEvent.click(screen.getByLabelText("一键清理（LRU 自动清理可重新生成的文件）")); });

    // 第二次点击 → 执行清理（失败）
    await act(async () => {
      fireEvent.click(screen.getByLabelText("再次点击确认执行 LRU 清理"));
    });

    await waitFor(() => expect(errors.some((m) => m.includes("清理失败"))).toBe(true));
  });
});
