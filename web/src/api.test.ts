import { describe, it, expect, vi } from "vitest";
import { login, listProjects } from "./api";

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
