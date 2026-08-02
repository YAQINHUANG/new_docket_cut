import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

const scriptPath = join(dirname(fileURLToPath(import.meta.url)), "browser-smoke-v539.mjs");
const source = readFileSync(scriptPath, "utf8");

describe("v5.39 浏览器验收脚本契约", () => {
  it("必须自主管理服务并验证当前构建资产", () => {
    expect(source).toContain("startManagedServer");
    expect(source).toContain("stopManagedServer");
    expect(source).toContain("verifyCurrentAssets");
  });

  it("必须监听请求和 WebSocket，并使用条件等待", () => {
    expect(source).toContain('page.on("request"');
    expect(source).toContain('page.on("websocket"');
    expect(source).toContain("waitForTabReady");
    expect(source).not.toContain("page.waitForTimeout(200)");
  });

  it("素材页必须等待素材列表数据就绪后再测量控件", () => {
    expect(source).toContain("selectAllVideos");
    expect(source).toContain('page.getByRole("button", { name: UI.selectAllVideos, exact: true }).waitFor');
    expect(source).not.toContain("(loadingText) => !document.body.innerText.includes(loadingText)");
  });
});
