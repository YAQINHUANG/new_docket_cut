import { describe, it, expect, vi } from "vitest";
import { login, listProjects, browse, setTransform, setAspect, copyAttrs, replaceSource, getProject,
  listAIPlans, generateAIPlan, applyAIPlan, rejectAIPlan, parsePlanItems,
  getAISuggestion, acceptAISuggestion, rejectAISuggestion, getAdoptionRate } from "./api";

// 构造同时具备 text()/json() 的 Response mock，匹配真实 Response 行为
function resMock(body: unknown, ok = true) {
  const text = JSON.stringify(body);
  return { ok, text: async () => text, json: async () => body };
}

describe("api", () => {
  it("login posts credentials", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ username: "admin" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await login("admin", "pw");
    expect(r.username).toBe("admin");
    expect(fetchMock).toHaveBeenCalledWith("/api/login", expect.objectContaining({ method: "POST" }));
  });

  it("listProjects returns array", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(resMock({ projects: [{ id: 1, name: "P" }] })));
    const r = await listProjects();
    expect(r[0].name).toBe("P");
  });
});

describe("api extended", () => {
  it("browse fetches entries", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(resMock({ entries: [{ name: "v.mp4", is_dir: false }] })));
    const r = await browse("/media");
    expect(r.length).toBe(1);
    expect(r[0].name).toBe("v.mp4");
  });
});

describe("api transform", () => {
  it("setTransform sends PATCH with transform body", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await setTransform(1, 2, { tx: 0.1, ty: 0, scale: 2, rotation: 90, fit_mode: "custom", flip_h: false, flip_v: false });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/transform",
      expect.objectContaining({ method: "PATCH", body: JSON.stringify({ tx: 0.1, ty: 0, scale: 2, rotation: 90, fit_mode: "custom", flip_h: false, flip_v: false }) }),
    );
  });

  it("setAspect sends PUT with ratio", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await setAspect(1, "9:16");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/aspect",
      expect.objectContaining({ method: "PUT", body: JSON.stringify({ ratio: "9:16" }) }),
    );
  });

  it("copyAttrs sends POST with target clip ids", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await copyAttrs(1, 2, [3, 4]);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/copy-attrs-to",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ target_clip_ids: [3, 4] }) }),
    );
  });

  it("replaceSource sends POST with source id", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({}));
    vi.stubGlobal("fetch", fetchMock);
    await replaceSource(1, 2, 99);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/replace",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ source_id: 99 }) }),
    );
  });

  it("getProject fetches project details", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ id: 1, name: "P", aspect: "16:9" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await getProject(1);
    expect(r.aspect).toBe("16:9");
    expect(fetchMock).toHaveBeenCalledWith("/api/projects/1");
  });
});

describe("api AI plans (L-06)", () => {
  it("listAIPlans GET /ai-plans returns array", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ plans: [{ id: 7, project_id: 1, plan_json: "{}", status: "pending", created_at: "" }] }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await listAIPlans(1);
    expect(r.length).toBe(1);
    expect(r[0].id).toBe(7);
    expect(fetchMock).toHaveBeenCalledWith("/api/projects/1/ai-plans");
  });

  it("generateAIPlan POST /ai-plans/generate", async () => {
    const fetchMock = vi.fn().mockResolvedValue(resMock({ id: 9, project_id: 1, plan_json: '{"items":[]}', status: "pending", created_at: "t" }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await generateAIPlan(1);
    expect(r.id).toBe(9);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/ai-plans/generate",
      expect.objectContaining({ method: "POST" }),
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
    const items = parsePlanItems('{"version":1,"items":[{"action":"split","clip_index":0,"at_sec":1.5}]}');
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
    const fetchMock = vi.fn().mockResolvedValue(resMock({
      suggestion_id: 12,
      type: "suggest_split",
      at_sec: 1.23,
      message: "建议在此处分割",
    }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await getAISuggestion(1, 9);
    expect(r.suggestion_id).toBe(12);
    expect(r.type).toBe("suggest_split");
    expect(r.at_sec).toBe(1.23);
    expect(fetchMock).toHaveBeenCalledWith("/api/projects/1/ai-suggestion?clip_id=9");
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
    const fetchMock = vi.fn().mockResolvedValue(resMock({
      total: 10, accepted: 4, rejected: 3, pending: 3, rate: 0.4,
    }));
    vi.stubGlobal("fetch", fetchMock);
    const r = await getAdoptionRate(1);
    expect(r.total).toBe(10);
    expect(r.accepted).toBe(4);
    expect(r.rejected).toBe(3);
    expect(r.pending).toBe(3);
    expect(r.rate).toBe(0.4);
    expect(fetchMock).toHaveBeenCalledWith("/api/projects/1/ai-suggestion/adoption");
  });
});
