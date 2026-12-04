import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import {
  login,
  listProjects,
  browse,
  setTransform,
  setAspect,
  copyAttrs,
  replaceSource,
  getProject,
  listAIPlans,
  generateAIPlan,
  getAIPlanStatus,
  applyAIPlan,
  rejectAIPlan,
  parsePlanItems,
  getAISuggestion,
  acceptAISuggestion,
  rejectAISuggestion,
  getAdoptionRate,
  cutClip,
  pasteClipCrossProject,
  connectProgress,
  openProject,
  closeProject,
  relinkSource,
  deleteOrphanSource,
  getStorage,
  cleanupStorage,
  transferStorage,
  setApiBase,
  isApiBaseConfigured,
  normalizeApiBase,
  _resetApiBaseForTest,
  initApiBaseFromStorage,
  proxyMediaURL,
  uploadSource,
  setSpeed,
  renameProject,
  deleteProject,
  deleteExport,
  deleteAllExports,
  fetchWithTimeout,
} from "./api";

// 构造同时具备 text()/json() 的 Response mock，匹配真实 Response 行为
function resMock(body: unknown, ok = true) {
  const text = JSON.stringify(body);
  return { ok, text: async () => text, json: async () => body };
}

// 切片51：每个测试前后重置 apiBase，防止模块级状态在测试间污染
beforeEach(() => {
  _resetApiBaseForTest();
});
afterEach(() => {
  _resetApiBaseForTest();
});

describe("api", () => {
  it("login posts credentials", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ username: "admin" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await login("admin", "pw");
    expect(r.username).toBe("admin");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/login",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("listProjects returns array", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(resMock({ projects: [{ id: 1, name: "P" }] })),
    );
    const r = await listProjects();
    expect(r[0].name).toBe("P");
  });
});

describe("api extended", () => {
  it("browse fetches entries", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          resMock({ entries: [{ name: "v.mp4", is_dir: false }] }),
        ),
    );
    const r = await browse("/media");
    expect(r.length).toBe(1);
    expect(r[0].name).toBe("v.mp4");
  });
});

describe("api transform", () => {
  it("setTransform sends PATCH with transform body", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await setTransform(1, 2, {
      tx: 0.1,
      ty: 0,
      scale: 2,
      rotation: 90,
      fit_mode: "custom",
      flip_h: false,
      flip_v: false,
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/transform",
      expect.objectContaining({
        method: "PATCH",
        credentials: "include",
        body: JSON.stringify({
          tx: 0.1,
          ty: 0,
          scale: 2,
          rotation: 90,
          fit_mode: "custom",
          flip_h: false,
          flip_v: false,
        }),
      }),
    );
  });

  it("setAspect sends PUT with ratio", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await setAspect(1, "9:16");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/aspect",
      expect.objectContaining({
        method: "PUT",
        credentials: "include",
        body: JSON.stringify({ ratio: "9:16" }),
      }),
    );
  });

  it("copyAttrs sends POST with target clip ids", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await copyAttrs(1, 2, [3, 4]);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/copy-attrs-to",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ target_clip_ids: [3, 4] }),
      }),
    );
  });

  it("replaceSource sends POST with source id", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await replaceSource(1, 2, 99);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/replace",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ source_id: 99 }),
      }),
    );
  });

  it("getProject fetches project details", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(resMock({ id: 1, name: "P", aspect_ratio: "16:9" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await getProject(1);
    expect(r.aspect_ratio).toBe("16:9");
    // 切片51：GET 请求统一加 credentials: "include"
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  // 审核 P0 测试修复：补全 setSpeed/renameProject/deleteProject credentials 断言
  it("setSpeed PATCH 包含 credentials: include", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ clips: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await setSpeed(1, 2, 1.5);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/speed",
      expect.objectContaining({
        method: "PATCH",
        credentials: "include",
        body: JSON.stringify({ speed: 1.5 }),
      }),
    );
  });

  it("renameProject PUT 包含 credentials: include", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await renameProject(1, "new-name", "42");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/rename",
      expect.objectContaining({
        method: "PUT",
        credentials: "include",
        headers: expect.objectContaining({ "X-History-Epoch": "42" }),
        body: JSON.stringify({ name: "new-name" }),
      }),
    );
  });

  it("deleteProject DELETE 包含 credentials: include", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await deleteProject(1);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1",
      expect.objectContaining({ method: "DELETE", credentials: "include" }),
    );
  });

  const target = { id: 7, file: "/files/export/7.mp4" };
  it.each([
    { call: () => deleteExport(target), url: "/api/exports/7", body: { confirm: true, file: target.file } },
    { call: () => deleteAllExports(7, [target]), url: "/api/projects/7/exports", body: { confirm: true, targets: [target] } },
  ])("导出删除发送已确认目标并保留 $url 的逐条结果", async ({ call, url, body }) => {
    const result = { results: [{ export_id: 7, outcome: "pending", reason: "completion_unconfirmed" }] };
    const fetchMock = vi.fn().mockResolvedValue(resMock(result));
    vi.stubGlobal("fetch", fetchMock);
    await expect(call()).resolves.toEqual(result);
    expect(fetchMock).toHaveBeenCalledWith(
      url,
      expect.objectContaining({ method: "DELETE", credentials: "include", body: JSON.stringify(body) }),
    );
  });
});

describe("api AI plans (L-06)", () => {
  it("listAIPlans GET /ai-plans returns array", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        resMock({
          plans: [
            {
              id: 7,
              project_id: 1,
              plan_json: "{}",
              status: "pending",
              created_at: "",
            },
          ],
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    const r = await listAIPlans(1);
    expect(r.length).toBe(1);
    expect(r[0].id).toBe(7);
    // 切片51：GET 请求统一加 credentials: "include"
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("generateAIPlan POST /ai-plans/generate", async () => {
    // v5.20 P2-Perf-1: 异步任务化，POST 立即返回 {id, status:'generating'}
    const fetchMock = vi
      .fn()
      .mockResolvedValue(resMock({ id: 9, status: "generating" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await generateAIPlan(1);
    expect(r.id).toBe(9);
    expect(r.status).toBe("generating");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans/generate",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("getAIPlanStatus GET /ai-plans/:pid returns AIPlan", async () => {
    // v5.20 P2-Perf-1: 轮询异步生成进度
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        resMock({
          id: 9,
          project_id: 1,
          plan_json: '{"items":[]}',
          status: "pending",
          created_at: "t",
        }),
      );
    vi.stubGlobal("fetch", fetchMock);
    const r = await getAIPlanStatus(1, 9);
    expect(r.id).toBe(9);
    expect(r.status).toBe("pending");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans/9",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("applyAIPlan POST /ai-plans/:pid/apply", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ skipped: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await applyAIPlan(1, 9);
    expect(r.skipped).toEqual([]);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans/9/apply",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("rejectAIPlan POST /ai-plans/:pid/reject", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await rejectAIPlan(1, 9);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans/9/reject",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("parsePlanItems 解析正常 plan_json", () => {
    const items = parsePlanItems(
      '{"version":1,"items":[{"action":"split","clip_index":0,"at_sec":1.5}]}',
    );
    expect(items.length).toBe(1);
    expect(items[0].action).toBe("split");
    expect(items[0].clip_index).toBe(0);
    expect(items[0].at_sec).toBe(1.5);
  });

  it("parsePlanItems 失败时返回空数组", () => {
    expect(parsePlanItems("not json")).toEqual([]);
    expect(parsePlanItems('{"version":1}')).toEqual([]);
  });
});

describe("api AI suggestion (L-05)", () => {
  it("getAISuggestion GET /ai-suggestion?clip_id=X 返回建议", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      resMock({
        suggestion_id: 12,
        type: "suggest_split",
        at_sec: 1.23,
        message: "建议在此处分割",
      }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const r = await getAISuggestion(1, 9);
    expect(r.suggestion_id).toBe(12);
    expect(r.type).toBe("suggest_split");
    expect(r.at_sec).toBe(1.23);
    // 切片51：GET 请求统一加 credentials: "include"
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-suggestion?clip_id=9",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("acceptAISuggestion POST /ai-suggestion/:sid/accept", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await acceptAISuggestion(1, 12);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-suggestion/12/accept",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("rejectAISuggestion POST /ai-suggestion/:sid/reject", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await rejectAISuggestion(1, 12);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-suggestion/12/reject",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("getAdoptionRate GET /ai-suggestion/adoption 返回采纳率", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      resMock({
        total: 10,
        accepted: 4,
        rejected: 3,
        pending: 3,
        rate: 0.4,
      }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const r = await getAdoptionRate(1);
    expect(r.total).toBe(10);
    expect(r.accepted).toBe(4);
    expect(r.rejected).toBe(3);
    expect(r.pending).toBe(3);
    expect(r.rate).toBe(0.4);
    // 切片51：GET 请求统一加 credentials: "include"
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-suggestion/adoption",
      expect.objectContaining({ credentials: "include" }),
    );
  });
});

// O-08 剪切/跨项目粘贴
describe("api cut/cross-project paste", () => {
  it("cutClip 调用 deleteClip API（剪切=复制到剪贴板+删除）", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ clips: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await cutClip(3, 7);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/3/clips/7/delete",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("pasteClipCrossProject POST /clips/paste 带 target_project_id + quick_hash", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ clips: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await pasteClipCrossProject(5, {
      target_project_id: 1,
      quick_hash: "abc",
      in_frame: 0,
      out_frame: 0,
      after_clip_id: 10,
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/5/clips/paste",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({
          target_project_id: 1,
          quick_hash: "abc",
          in_frame: 0,
          out_frame: 0,
          after_clip_id: 10,
        }),
      }),
    );
  });
});

// ============================================================================
// P1-D: WebSocket 重连固定 3s → 改为指数退避(1s→2s→4s→...→30s 上限)+ MAX_RETRY=10
// ============================================================================
describe("api connectProgress 指数退避 (P1-D)", () => {
  // FakeWebSocket：记录所有实例，便于在测试中手动触发 onopen/onclose 钩子
  interface FakeWS {
    url: string;
    onopen: (() => void) | null;
    onclose: ((event?: { code: number }) => void) | null;
    onerror: (() => void) | null;
    onmessage: ((e: { data: string }) => void) | null;
    close: () => void;
  }
  let instances: FakeWS[];
  let timeoutCalls: Array<{ cb: () => void; delay: number }>;
  // eslint-disable-next-line @typescript-eslint/no-explicit-any
  let setTimeoutSpy: any;

  beforeEach(() => {
    instances = [];
    timeoutCalls = [];
    // mock setTimeout：捕获 delay 参数但不自动执行，便于断言退避序列并手动推进重连
    // 返回递增的非零 timer ID，模拟真实 setTimeout 行为，使 cleanup 的 if(reconnectTimer) 为真
    let timerId = 1;
    setTimeoutSpy = vi
      .spyOn(globalThis, "setTimeout")
      .mockImplementation(
        (handler: TimerHandler, timeout?: number) => {
          // TimerHandler 可能是 string，仅在 function 时记录 cb 以便手动推进重连
          const cb = (
            typeof handler === "function" ? handler : () => {}
          ) as () => void;
          timeoutCalls.push({ cb, delay: timeout ?? 0 });
          return timerId++ as unknown as ReturnType<typeof setTimeout>;
        },
      );
    vi.stubGlobal(
      "WebSocket",
      class {
        url = "";
        onopen: (() => void) | null = null;
        onclose: ((event?: { code: number }) => void) | null = null;
        onerror: (() => void) | null = null;
        onmessage: ((e: { data: string }) => void) | null = null;
        constructor(url: string) {
          this.url = url;
          instances.push(this as unknown as FakeWS);
        }
        close() {}
      },
    );
  });

  afterEach(() => {
    setTimeoutSpy?.mockRestore?.();
    vi.unstubAllGlobals();
  });

  it("onclose 后重连延迟按指数退避 1000→2000→4000", () => {
    const stop = connectProgress(1, () => {});
    // 首次连接已同步创建第 1 个 WS
    expect(instances.length).toBe(1);

    // 第 1 次 onclose → delay = 1000 * 2^0 = 1000
    instances[0].onclose!();
    expect(timeoutCalls.length).toBe(1);
    expect(timeoutCalls[0].delay).toBe(1000);

    // 手动执行重连 cb → connect() 创建第 2 个 WS
    timeoutCalls[0].cb();
    expect(instances.length).toBe(2);

    // 第 2 次 onclose → delay = 1000 * 2^1 = 2000
    instances[1].onclose!();
    expect(timeoutCalls.length).toBe(2);
    expect(timeoutCalls[1].delay).toBe(2000);

    // 手动执行重连 cb → connect() 创建第 3 个 WS
    timeoutCalls[1].cb();
    expect(instances.length).toBe(3);

    // 第 3 次 onclose → delay = 1000 * 2^2 = 4000
    instances[2].onclose!();
    expect(timeoutCalls.length).toBe(3);
    expect(timeoutCalls[2].delay).toBe(4000);

    stop();
  });

  it("onopen 成功后 retryCount 重置为 0，下次 onclose delay 回到 1000", () => {
    const stop = connectProgress(1, () => {});

    // 第 1 次失败：delay = 1000
    instances[0].onclose!();
    expect(timeoutCalls[0].delay).toBe(1000);

    // 重连 → 第 2 个 WS
    timeoutCalls[0].cb();
    expect(instances.length).toBe(2);

    // 第 2 次连接先 onopen 成功（retryCount 重置为 0），再 onclose 失败
    instances[1].onopen!();
    instances[1].onclose!();

    // 因 retryCount 已重置，delay 应回到 1000（而非 2000）
    expect(timeoutCalls.length).toBe(2);
    expect(timeoutCalls[1].delay).toBe(1000);

    stop();
  });

  it("达到 MAX_RETRY=10 后不再创建新连接且不再调度 setTimeout", () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    const exhausted = vi.fn();
    const stop = connectProgress(1, () => {}, undefined, undefined, false, exhausted);

    // 连续失败 10 次，每次 onclose 后执行重连 cb（最后一次除外）
    for (let i = 0; i < 10; i++) {
      instances[i].onclose!();
      expect(timeoutCalls.length).toBe(i + 1);
      // 退避延迟：前几次指数增长，2^5 起被钳制到 30000 上限
      expect(timeoutCalls[i].delay).toBe(
        Math.min(1000 * Math.pow(2, i), 30000),
      );
      if (i < 9) {
        timeoutCalls[i].cb();
        expect(instances.length).toBe(i + 2);
      }
    }

    // 第 10 次 onclose 后 retryCount=10，执行重连 cb 时 connect() 提前 return，不创建新 WS
    expect(exhausted).not.toHaveBeenCalled();
    timeoutCalls[9].cb();
    expect(exhausted).toHaveBeenCalledTimes(1);
    expect(instances.length).toBe(10);
    // 不应再调度新的 setTimeout（connect 未创建 WS 也就不会触发 onclose）
    expect(timeoutCalls.length).toBe(10);

    // 切片84：达到 MAX_RETRY 时输出诊断 warn（不含 pid/source_id）
    // 切片85 P2-5：加强断言强度 toHaveBeenCalledTimes(1)（验证恰好 1 次，而非至少 1 次）
    expect(warnSpy).toHaveBeenCalledWith(
      "WS reconnect gave up after",
      10,
      "attempts",
    );
    expect(warnSpy).toHaveBeenCalledTimes(1);
    warnSpy.mockRestore();

    stop();
  });

  it("首次策略拒绝单独回报，不进入断线重试", () => {
    const warnSpy = vi.spyOn(console, "warn").mockImplementation(() => {});
    const authFailed = vi.fn();
    const exhausted = vi.fn();
    const stop = connectProgress(1, () => {}, undefined, authFailed, false, exhausted);
    instances[0].onclose!({ code: 1008 });
    expect(authFailed).toHaveBeenCalledTimes(1);
    expect(exhausted).not.toHaveBeenCalled();
    expect(timeoutCalls).toHaveLength(0);
    stop();
    warnSpy.mockRestore();
  });

  it("cleanup 设置 closed=true 阻止后续重连，并 clearTimeout 清除待重连 timer", () => {
    // spy clearTimeout 以验证 cleanup 清除了待重连 timer
    const clearTimeoutSpy = vi.spyOn(globalThis, "clearTimeout");

    const stop = connectProgress(1, () => {});
    // 首次连接已同步创建第 1 个 WS
    expect(instances.length).toBe(1);

    // 触发 onclose → 调度 setTimeout 重连（待重连 timer 已挂起）
    instances[0].onclose!();
    expect(timeoutCalls.length).toBe(1);
    expect(clearTimeoutSpy).not.toHaveBeenCalled();

    // 调用 cleanup → closed=true + clearTimeout(reconnectTimer)
    stop();
    expect(clearTimeoutSpy).toHaveBeenCalled();

    // 手动执行待重连 cb → connect() 检查 closed=true 提前 return，不创建新 WS
    timeoutCalls[0].cb();
    expect(instances.length).toBe(1); // 没有创建新 WS

    // 不应再调度新的 setTimeout（connect 未创建 WS 也就不会触发 onclose）
    expect(timeoutCalls.length).toBe(1);

    clearTimeoutSpy.mockRestore();
  });
});

// ============================================================================
// F-06 会话冲突：openProject 返回 holder；closeProject 释放会话锁
// F-07 源重链：relinkSource POST 新路径
// ============================================================================
describe("api openProject/closeProject/relinkSource (F-06/F-07)", () => {
  it("F-06: openProject 成功返回 ok:true", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await openProject(1);
    expect(r.ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/open",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("F-06: openProject 409 仅采用安全的设备名称和开始时间", async () => {
    const started = "2026-11-30T04:00:00Z";
    const fetchMock = vi.fn().mockResolvedValue(new Response(
      JSON.stringify({ holder: "unexpected-server-value", started_at: started }),
      { status: 409 },
    ));
    vi.stubGlobal("fetch", fetchMock);
    const r = await openProject(1);
    expect(r.holder).toBe("另一台设备");
    expect(r.started_at).toBe(started);
    expect(r.ok).toBe(false);
  });

  it("F-06: closeProject POST /projects/:id/close", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await closeProject(1);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/close",
      expect.objectContaining({ method: "POST" }),
    );
  });

  it("F-07: relinkSource POST /projects/:pid/sources/:sid/relink with new_path", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await relinkSource(1, 5, "/media/new.mp4");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/sources/5/relink",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ new_path: "/media/new.mp4" }),
      }),
    );
  });
});

// ============================================================================
// P0-2: 存储管理 API — deleteOrphanSource + getStorage
// ============================================================================
describe("api storage (P0-2)", () => {
  it("deleteOrphanSource 提交原素材路径，保留后端结果", async () => {
    const path = "/media/example.mp4";
    const result = { cleanup_outcome: "protected", record_removed: false };
    const fetchMock = vi.fn().mockResolvedValue(resMock(result));
    vi.stubGlobal("fetch", fetchMock);
    await expect(deleteOrphanSource(1, 5, path)).resolves.toEqual(result);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/orphans/5",
      expect.objectContaining({
        method: "DELETE", credentials: "include",
        body: JSON.stringify({ confirm: true, path }),
      }),
    );
  });

  it("deleteOrphanSource 409 错误保留结构化 HTTP 状态", async () => {
    // 409 响应：ok=false, status=409；j() 解析后端 {"error":"..."}，无 error 时回退到 "HTTP 409"
    const fetchMock = vi
      .fn()
      .mockResolvedValue({
        ok: false,
        status: 409,
        text: async () => JSON.stringify({}),
        json: async () => ({}),
      });
    vi.stubGlobal("fetch", fetchMock);
    const error = await deleteOrphanSource(1, 5, "/media/example.mp4").catch(
      (caught: unknown) => caught,
    );
    expect(error).toMatchObject({ status: 409 });
  });

  it("getStorage(pid?) 返回 {free_ratio, low, orphans?}", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(resMock({ free_ratio: 0.5, low: false, orphans: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await getStorage(1);
    expect(r.free_ratio).toBe(0.5);
    expect(r.low).toBe(false);
    expect(r.orphans).toEqual([]);
    // 切片51：GET 请求统一加 credentials: "include"
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/storage?project_id=1",
      expect.objectContaining({ credentials: "include" }),
    );
  });
});

// ============================================================================
// 切片51：apiBase 注入 + credentials + URL helper（11 个新测试）
// ============================================================================
describe("api apiBase 注入 (切片51)", () => {
  it("isApiBaseConfigured 区分空 base 与已配置 base", () => {
    expect(isApiBaseConfigured()).toBe(false);
    setApiBase("https://127.0.0.1");
    expect(isApiBaseConfigured()).toBe(true);
  });

  it("normalizeApiBase 原生只接受 HTTPS，PWA 仍接受 HTTP", () => {
    expect(normalizeApiBase("http://x.com", true)).toBeNull();
    expect(normalizeApiBase("https://x.com:8443/", true)).toBe(
      "https://x.com:8443",
    );
    expect(normalizeApiBase("http://x.com", false)).toBe("http://x.com");
  });

  it("setApiBase 修改后 fetch 使用新 base URL", async () => {
    setApiBase("http://x.com");
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "http://x.com/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("apiUrl 默认空字符串返回原路径", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("setApiBase 自动去除尾斜杠（无双斜杠）", async () => {
    setApiBase("http://x.com/");
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "http://x.com/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("setApiBase 拒绝非 http/https 协议（apiBase 仍为空）", async () => {
    setApiBase("ftp://x.com");
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("setApiBase 拒绝含 query/fragment 的 URL（apiBase 仍为空）", async () => {
    setApiBase("http://x.com?foo=bar");
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  it("post helper 包含 credentials: include", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ username: "admin" }));
    vi.stubGlobal("fetch", fetchMock);
    await login("admin", "pw");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/login",
      expect.objectContaining({ credentials: "include", method: "POST" }),
    );
  });

  it("proxyMediaURL 正确拼接 apiBase", () => {
    setApiBase("http://x.com");
    expect(proxyMediaURL(5, "480")).toBe("http://x.com/files/proxy/5_480.mp4");
    expect(proxyMediaURL(5)).toBe("http://x.com/files/proxy/5.mp4");
  });

  it("proxyMediaURL 默认空 apiBase 返回相对路径", () => {
    expect(proxyMediaURL(5, "480")).toBe("/files/proxy/5_480.mp4");
    expect(proxyMediaURL(5)).toBe("/files/proxy/5.mp4");
  });

  it("initApiBaseFromStorage localStorage 抛异常时静默降级不抛错", () => {
    // 模拟 Safari 私密浏览模式 localStorage 被禁用
    const spy = vi
      .spyOn(Storage.prototype, "getItem")
      .mockImplementation(() => {
        throw new Error("localStorage disabled");
      });
    expect(() => initApiBaseFromStorage()).not.toThrow();
    spy.mockRestore();
  });

  it("测试间 apiBase 不污染（afterEach 重置保证）", async () => {
    // 此测试运行时 apiBase 应为 ""（由 beforeEach/afterEach 重置保证）
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
  });

  // 审核 P1 测试修复：setApiBase 含 path 时归整为 origin
  it("setApiBase 含 path 时归整为 origin (审核 P1 测试修复)", async () => {
    setApiBase("http://x.com/some/path/");
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "http://x.com/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
    vi.unstubAllGlobals();
  });

  // 审核 P1 测试修复：initApiBaseFromStorage 读取已存储值
  it("initApiBaseFromStorage 读取已存储值并调用 setApiBase (审核 P1 测试修复)", async () => {
    localStorage.setItem("apiBase", "http://stored.com");
    initApiBaseFromStorage();
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "http://stored.com/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
    vi.unstubAllGlobals();
    localStorage.removeItem("apiBase");
  });

  it("initApiBaseFromStorage 无存储值时保持 apiBase 空 (审核 P1 测试修复)", async () => {
    localStorage.removeItem("apiBase");
    initApiBaseFromStorage();
    const fetchMock = vi.fn().mockResolvedValue(resMock({ projects: [] }));
    vi.stubGlobal("fetch", fetchMock);
    await listProjects();
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects",
      expect.objectContaining({ credentials: "include" }),
    );
    vi.unstubAllGlobals();
  });
});

// ============================================================================
// 切片51：WebSocket URL 构造（空 apiBase 回退 location.origin / 使用 apiBase）
// ============================================================================
describe("api connectProgress WS URL (切片51)", () => {
  interface FakeWS {
    url: string;
    onopen: (() => void) | null;
    onclose: (() => void) | null;
    onerror: (() => void) | null;
    onmessage: ((e: { data: string }) => void) | null;
    close: () => void;
  }
  let instances: FakeWS[];

  beforeEach(() => {
    _resetApiBaseForTest();
    instances = [];
    vi.stubGlobal(
      "WebSocket",
      class {
        url = "";
        onopen: (() => void) | null = null;
        onclose: (() => void) | null = null;
        onerror: (() => void) | null = null;
        onmessage: ((e: { data: string }) => void) | null = null;
        constructor(url: string) {
          this.url = url;
          instances.push(this as unknown as FakeWS);
        }
        close() {}
      },
    );
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    _resetApiBaseForTest();
  });

  it("WebSocket URL 空 apiBase 回退 location.origin", () => {
    const stop = connectProgress(1, () => {});
    // 派生 wsBase：http→ws / https→wss
    const expectedWsBase = location.origin.replace(/^http/, "ws");
    expect(instances[0].url).toBe(`${expectedWsBase}/ws/progress?project_id=1`);
    stop();
  });

  it("WebSocket URL 使用 apiBase 时正确构造", () => {
    setApiBase("http://x.com");
    const stop = connectProgress(1, () => {});
    expect(instances[0].url).toBe("ws://x.com/ws/progress?project_id=1");
    stop();
  });

  it("WebSocket URL apiBase 含端口时保留端口 (审核 P1 测试修复)", () => {
    setApiBase("http://x.com:8080");
    const stop = connectProgress(1, () => {});
    expect(instances[0].url).toBe("ws://x.com:8080/ws/progress?project_id=1");
    stop();
  });

  it("WebSocket URL https 含端口转 wss (审核 P1 测试修复)", () => {
    setApiBase("https://x.com:8443");
    const stop = connectProgress(1, () => {});
    expect(instances[0].url).toBe("wss://x.com:8443/ws/progress?project_id=1");
    stop();
  });
});

// ============================================================================
// 审核 P0 测试修复：uploadSource XHR withCredentials + URL 拼接 + 进度回调
// ============================================================================
describe("uploadSource (审核 P0 测试修复)", () => {
  // 用 class 形式 mock XMLHttpRequest，使 new XMLHttpRequest() 可被调用；
  // 构造函数将实例存入 lastXhr，便于测试断言与触发回调（实例属性而非共享对象）
  interface XHRInstance {
    withCredentials: boolean;
    upload: { onprogress: ((e: ProgressEvent) => void) | null };
    status: number;
    responseText: string;
    open: ReturnType<typeof vi.fn>;
    send: ReturnType<typeof vi.fn>;
    setRequestHeader: ReturnType<typeof vi.fn>;
    onload: (() => void) | null;
    onerror: (() => void) | null;
  }
  let lastXhr: XHRInstance;

  function installXHRMock() {
    vi.stubGlobal(
      "XMLHttpRequest",
      class {
        withCredentials = false;
        upload = { onprogress: null as ((e: ProgressEvent) => void) | null };
        status = 0;
        responseText = "";
        open = vi.fn();
        send = vi.fn();
        setRequestHeader = vi.fn();
        onload: (() => void) | null = null;
        onerror: (() => void) | null = null;
        constructor() {
          lastXhr = this as unknown as XHRInstance;
        }
      },
    );
  }

  beforeEach(() => {
    _resetApiBaseForTest();
  });

  it("uploadSource 设置 xhr.withCredentials=true 并 POST 到 apiUrl", async () => {
    installXHRMock();

    const promise = uploadSource(1, new File(["x"], "v.mp4"));

    expect(lastXhr.withCredentials).toBe(true); // 关键断言
    expect(lastXhr.open).toHaveBeenCalledWith(
      "POST",
      "/api/projects/1/sources/upload",
    );

    // 模拟成功响应
    lastXhr.status = 200;
    lastXhr.responseText = JSON.stringify({
      id: 5,
      status: "ready",
      proxy_path: "p",
      duration_sec: 1,
      path: "x",
    });
    lastXhr.onload?.();

    const result = await promise;
    expect(result.id).toBe(5);
  });

  it("uploadSource onprogress 回调正确计算百分比", async () => {
    installXHRMock();

    const onProgress = vi.fn();
    const promise = uploadSource(1, new File(["x"], "v.mp4"), onProgress);

    // 触发上传进度
    lastXhr.upload.onprogress?.({
      lengthComputable: true,
      loaded: 50,
      total: 100,
    } as ProgressEvent);
    expect(onProgress).toHaveBeenCalledWith(50);

    lastXhr.status = 200;
    lastXhr.responseText = JSON.stringify({
      id: 5,
      status: "ready",
      proxy_path: "p",
      duration_sec: 1,
      path: "x",
    });
    lastXhr.onload?.();
    await promise;
  });

  it("uploadSource 非 2xx 状态 reject HTTP {status}", async () => {
    installXHRMock();

    const promise = uploadSource(1, new File(["x"], "v.mp4"));
    lastXhr.status = 401;
    lastXhr.onload?.();

    await expect(promise).rejects.toThrow("HTTP 401");
  });

  it("uploadSource setApiBase 后 URL 拼接新 base", async () => {
    setApiBase("http://x.com");
    installXHRMock();

    const promise = uploadSource(1, new File(["x"], "v.mp4"));
    expect(lastXhr.open).toHaveBeenCalledWith(
      "POST",
      "http://x.com/api/projects/1/sources/upload",
    );

    lastXhr.status = 200;
    lastXhr.responseText = JSON.stringify({
      id: 5,
      status: "ready",
      proxy_path: "p",
      duration_sec: 1,
      path: "x",
    });
    lastXhr.onload?.();
    await promise;
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });
});

// ============================================================================
// 切片89a：fetchWithTimeout 统一请求超时
// ============================================================================
describe("fetchWithTimeout (切片89a)", () => {
  const originalAbortSignalTimeout = AbortSignal.timeout;

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    if (originalAbortSignalTimeout) {
      AbortSignal.timeout = originalAbortSignalTimeout;
    } else {
      // eslint-disable-next-line @typescript-eslint/no-explicit-any
      delete (AbortSignal as any).timeout;
    }
  });

  it("fetchWithTimeout 超时 reject TimeoutError", async () => {
    vi.useFakeTimers();
    const fetchMock = vi.fn((_url: string, init?: RequestInit) => {
      return new Promise<Response>((_resolve, reject) => {
        init?.signal?.addEventListener("abort", () => {
          const err = new DOMException(
            "The operation timed out.",
            "TimeoutError",
          );
          reject(err);
        });
      });
    });
    vi.stubGlobal("fetch", fetchMock);

    const promise = fetchWithTimeout("/api/test", {}, 1000);
    const assertion = expect(promise).rejects.toMatchObject({
      name: "TimeoutError",
    });
    await vi.advanceTimersByTimeAsync(1000);
    await assertion;
  });

  it("大文件转移在超过 130 秒后仍能完成", async () => {
    vi.useFakeTimers();
    AbortSignal.timeout = (ms: number) => {
      const controller = new AbortController();
      setTimeout(() => controller.abort(), ms);
      return controller.signal;
    };
    const result = { transferred_files: 1, status: "completed" };
    const fetchMock = vi.fn((_url: string, init?: RequestInit) => new Promise((resolve, reject) => {
      init?.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
      setTimeout(() => resolve(resMock(result)), 140_000);
    }));
    vi.stubGlobal("fetch", fetchMock);
    const transfer = transferStorage("proxy", "/archive", "transfer-fixture").catch((error: unknown) => error);
    await vi.advanceTimersByTimeAsync(140_000);
    expect(await transfer).toEqual(result);
    expect(fetchMock).toHaveBeenCalledWith("/api/storage/transfer", expect.objectContaining({
      method: "POST", credentials: "include",
      body: JSON.stringify({ category: "proxy", target_dir: "/archive", operation_id: "transfer-fixture" }),
    }));
  });

  it("重链能收到 30 秒锁等待后的繁忙提示", async () => {
    vi.useFakeTimers();
    AbortSignal.timeout = (ms: number) => {
      const controller = new AbortController();
      setTimeout(() => controller.abort(), ms);
      return controller.signal;
    };
    const message = "数据目录繁忙，请稍后重试";
    vi.stubGlobal("fetch", vi.fn((_url: string, init?: RequestInit) => new Promise((resolve, reject) => {
      init?.signal?.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError")));
      setTimeout(() => resolve(new Response(JSON.stringify({ error: message, code: "staging_busy" }), { status: 409 })), 30_001);
    })));
    const assertion = expect(relinkSource(1, 5, "/media/new.mp4")).rejects.toMatchObject({ status: 409, message, code: "staging_busy" });
    await vi.advanceTimersByTimeAsync(30_001);
    await assertion;
  });

  it("fetchWithTimeout 正常响应不受影响", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const res = await fetchWithTimeout("/api/test", { credentials: "include" });
    const body = await res.json();
    expect(body.ok).toBe(true);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/test",
      expect.objectContaining({
        credentials: "include",
        signal: expect.any(AbortSignal),
      }),
    );
  });

  it("AbortSignal.timeout 不存在时降级为普通 fetch", async () => {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    delete (AbortSignal as any).timeout;
    const fetchMock = vi.fn().mockResolvedValue(resMock({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    await fetchWithTimeout("/api/test", { credentials: "include" });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/test",
      expect.objectContaining({ credentials: "include" }),
    );
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect(init.signal).toBeUndefined();
  });

  it("generateAIPlan 使用 10s 超时", async () => {
    // v5.20 P2-Perf-1: POST 仅预创建记录，10s 超时足够（原 90s 是同步等 LLM）
    const fetchMock = vi
      .fn()
      .mockResolvedValue(resMock({ id: 1, status: "generating" }));
    vi.stubGlobal("fetch", fetchMock);
    await generateAIPlan(1);
    const init = fetchMock.mock.calls[0][1] as RequestInit & {
      signal?: AbortSignal;
    };
    expect(init.signal).toBeDefined();
    if (init.signal && "reason" in init.signal) {
      expect(init.credentials).toBe("include");
    }
    // 通过 spy AbortSignal.timeout 验证 10000ms 参数
    const timeoutSpy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(new AbortController().signal);
    await generateAIPlan(1);
    expect(timeoutSpy).toHaveBeenCalledWith(10000);
    timeoutSpy.mockRestore();
  });

  it("post helper credentials: include 不被 fetchWithTimeout 破坏", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ username: "admin" }));
    vi.stubGlobal("fetch", fetchMock);
    await login("admin", "pw");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/login",
      expect.objectContaining({ credentials: "include", method: "POST" }),
    );
  });
});

// ============================================================================
// v5.11.1 对抗性审核修复：cleanupStorage 超时对齐测试（P1-FE-1）
// 后端 /api/storage/cleanup 超时为 120s（2*time.Minute），前端需对齐避免大仓库清理
// 时 30s 默认超时"假失败"。v5.10.1 设为 120s，v5.11.1 修复为 130s 避免边界竞态。
// ============================================================================
describe("api cleanupStorage 超时对齐 (v5.11.1 P1-FE-1)", () => {
  it("cleanupStorage 默认调用使用 130000ms 超时（避免与后端 120s 边界竞态）", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        resMock({ ok: true, deleted_files: 0, freed_bytes: 0 }),
      );
    vi.stubGlobal("fetch", fetchMock);
    const timeoutSpy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(new AbortController().signal);

    await cleanupStorage();

    // 验证 AbortSignal.timeout 被调用，参数为 130000ms
    expect(timeoutSpy).toHaveBeenCalledWith(130000);
    // 验证 fetch URL 与方法
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/storage/cleanup",
      expect.objectContaining({ method: "POST", credentials: "include" }),
    );

    timeoutSpy.mockRestore();
  });

  it("cleanupStorage 带 targetGB 时传递 target_gb 字段且仍使用 130000ms 超时", async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValue(
        resMock({ ok: true, deleted_files: 5, freed_bytes: 1000 }),
      );
    vi.stubGlobal("fetch", fetchMock);
    const timeoutSpy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(new AbortController().signal);

    await cleanupStorage(50);

    expect(timeoutSpy).toHaveBeenCalledWith(130000);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/storage/cleanup",
      expect.objectContaining({
        method: "POST",
        credentials: "include",
        body: JSON.stringify({ confirm: true, target_gb: 50 }),
      }),
    );

    timeoutSpy.mockRestore();
  });
});
