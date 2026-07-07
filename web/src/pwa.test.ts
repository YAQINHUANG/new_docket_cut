// PWA 配置测试（切片41）
// 验证 manifest.json 和 index.html 的 PWA 配置正确性
// 对抗性审核 P0-4：动态资源（/api/ /files/ /exports/）绝不缓存

import { describe, it, expect } from "vitest";
// Vite 支持用 ?raw 后缀以字符串形式导入文件内容
import manifestJson from "../public/manifest.json?raw";
import swSource from "../public/sw.js?raw";
import indexHtml from "../index.html?raw";

const manifest = JSON.parse(manifestJson);

describe("PWA manifest (切片41)", () => {
  it("manifest.json 包含必要字段", () => {
    expect(manifest.name).toBeTruthy();
    expect(manifest.short_name).toBeTruthy();
    expect(manifest.display).toBe("standalone");
    expect(manifest.start_url).toBeTruthy();
    expect(manifest.scope).toBeTruthy();
    expect(Array.isArray(manifest.icons)).toBe(true);
    expect(manifest.icons.length).toBeGreaterThanOrEqual(2);
  });

  it("manifest 包含 maskable 图标（Android 自适应图标）", () => {
    const maskable = manifest.icons.find((i: { purpose?: string }) => i.purpose === "maskable");
    expect(maskable).toBeDefined();
  });

  it("manifest 图标尺寸包含 192 和 512", () => {
    const sizes = manifest.icons.map((i: { sizes: string }) => i.sizes);
    expect(sizes).toContain("192x192");
    expect(sizes).toContain("512x512");
  });
});

describe("Service Worker 路由策略（对抗性审核 P0-4）", () => {
  it("SW 不缓存 /api/ 动态资源（防切换项目看到旧数据）", () => {
    expect(swSource).toMatch(/url\.pathname\.startsWith\(['"]\/api\/['"]\)/);
    expect(swSource).toContain("NetworkOnly");
  });

  it("SW 不缓存 /files/ 视频代理资源", () => {
    expect(swSource).toMatch(/url\.pathname\.startsWith\(['"]\/files\/['"]\)/);
  });

  it("SW 不缓存 /exports/ 导出文件（删除后不应可访问）", () => {
    expect(swSource).toMatch(/url\.pathname\.startsWith\(['"]\/exports\/['"]\)/);
  });

  it("WS 升级请求直接放行（P1-7：不被 SW 拦截）", () => {
    expect(swSource).toMatch(/ws:\/\//);
    expect(swSource).toMatch(/wss:\/\//);
  });

  it("SW skipWaiting + clients.claim 实现立即更新（P1-5）", () => {
    expect(swSource).toContain("skipWaiting");
    expect(swSource).toContain("clients.claim");
  });

  it("SW activate 清理旧缓存（P1-5 版本管理）", () => {
    expect(swSource).toContain("caches.keys");
    expect(swSource).toContain("caches.delete");
  });

  it("SW 只处理 GET 请求（POST/DELETE/PUT 透传）", () => {
    expect(swSource).toMatch(/req\.method\s*[!=]==?\s*['"]GET['"]/);
  });
});

describe("index.html PWA 配置", () => {
  it("链接 manifest.json", () => {
    expect(indexHtml).toMatch(/<link[^>]*rel=["']manifest["']/);
    expect(indexHtml).toContain("/manifest.json");
  });

  it("iOS Safari PWA meta 标签（P2-5：iOS 不识别 manifest）", () => {
    expect(indexHtml).toContain("apple-mobile-web-app-capable");
    expect(indexHtml).toContain("apple-mobile-web-app-status-bar-style");
    expect(indexHtml).toContain("apple-touch-icon");
  });

  it("注册 Service Worker", () => {
    expect(indexHtml).toContain("serviceWorker");
    expect(indexHtml).toContain("/sw.js");
  });

  it("theme-color meta（状态栏配色）", () => {
    expect(indexHtml).toContain("theme-color");
  });

  it("viewport 包含 viewport-fit=cover（刘海屏适配）", () => {
    expect(indexHtml).toContain("viewport-fit=cover");
  });
});
