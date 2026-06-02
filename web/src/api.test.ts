import { describe, it, expect, vi } from "vitest";
import { login, listProjects, browse, setTransform, setAspect, copyAttrs, replaceSource, getProject } from "./api";

describe("api", () => {
  it("login posts credentials", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ username: "admin" }) });
    vi.stubGlobal("fetch", fetchMock);
    const r = await login("admin", "pw");
    expect(r.username).toBe("admin");
    expect(fetchMock).toHaveBeenCalledWith("/api/login", expect.objectContaining({ method: "POST" }));
  });

  it("listProjects returns array", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: async () => ({ projects: [{ id: 1, name: "P" }] }) }));
    const r = await listProjects();
    expect(r[0].name).toBe("P");
  });
});

describe("api extended", () => {
  it("browse fetches entries", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue({ ok: true, json: async () => ({ entries: [{ name: "v.mp4", is_dir: false }] }) }));
    const r = await browse("/media");
    expect(r.length).toBe(1);
    expect(r[0].name).toBe("v.mp4");
  });
});

describe("api transform", () => {
  it("setTransform sends PATCH with transform body", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetchMock);
    await setTransform(1, 2, { tx: 0.1, ty: 0, scale: 2, rotation: 90, fit_mode: "custom", flip_h: false, flip_v: false });
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/transform",
      expect.objectContaining({ method: "PATCH", body: JSON.stringify({ tx: 0.1, ty: 0, scale: 2, rotation: 90, fit_mode: "custom", flip_h: false, flip_v: false }) }),
    );
  });

  it("setAspect sends PUT with ratio", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetchMock);
    await setAspect(1, "9:16");
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/aspect",
      expect.objectContaining({ method: "PUT", body: JSON.stringify({ ratio: "9:16" }) }),
    );
  });

  it("copyAttrs sends POST with target clip ids", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetchMock);
    await copyAttrs(1, 2, [3, 4]);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/copy-attrs-to",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ target_clip_ids: [3, 4] }) }),
    );
  });

  it("replaceSource sends POST with source id", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({}) });
    vi.stubGlobal("fetch", fetchMock);
    await replaceSource(1, 2, 99);
    expect(fetchMock).toHaveBeenCalledWith(
      "/api/projects/1/clips/2/replace",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ source_id: 99 }) }),
    );
  });

  it("getProject fetches project details", async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ id: 1, name: "P", aspect: "16:9" }) });
    vi.stubGlobal("fetch", fetchMock);
    const r = await getProject(1);
    expect(r.aspect).toBe("16:9");
    expect(fetchMock).toHaveBeenCalledWith("/api/projects/1");
  });
});
