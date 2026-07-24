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

// 切片44 P2 打磨项：SW 缓存治理修正
describe("Service Worker P2 打磨项（切片44）", () => {
  it("P2-1: activate 保留一个非当前缓存作为上一版本退化方案（不盲删全部）", () => {
    // 应有注释说明保留策略（避免旧页面懒加载 chunk 404）
    expect(swSource).toMatch(/保留|退化|fallback/i);
    // 不应再出现"过滤后直接链式全部 delete"的旧模式
    expect(swSource).not.toMatch(
      /\.filter\(\(k\)\s*=>\s*k\s*!==\s*CACHE_NAME\)\s*\.map\(\(k\)\s*=>\s*caches\.delete\(k\)\)/,
    );
    // 应有长度判断，避免仅有一个旧缓存时也被删除
    expect(swSource).toMatch(/\.length\s*>\s*1/);
    // 应使用 slice 保留一个旧缓存
    expect(swSource).toMatch(/slice\(/);
  });

  it("P2-2: CacheFirst catch 块无 if (cached) 死代码", () => {
    // 定位 CacheFirst 区段（STATIC_ASSET_RE.test 到 index.html NetworkFirst 之间）
    const cacheFirstStart = swSource.indexOf("STATIC_ASSET_RE.test");
    expect(cacheFirstStart).toBeGreaterThan(-1);
    const cacheFirstEnd = swSource.indexOf("// index.html", cacheFirstStart);
    expect(cacheFirstEnd).toBeGreaterThan(cacheFirstStart);
    const cacheFirstSection = swSource.slice(cacheFirstStart, cacheFirstEnd);
    // 修复前：2 处 if (cached) return cached（外层早返回有效 + catch 块死代码）
    // 修复后：仅 1 处（外层早返回），catch 块死代码已删除
    const matches =
      cacheFirstSection.match(/if\s*\(cached\)\s*return\s*cached/g) ?? [];
    expect(matches).toHaveLength(1);
  });

  it("P2-3: trimCache 注释说明 cache.keys() 顺序未定义（非严格 LRU）", () => {
    expect(swSource).toMatch(/非严格\s*LRU|顺序未定义|keys\(\)\s*顺序/);
  });

  // v5.19 P1-2 回归：旧测试硬编码 v5.6-pwa- 前缀导致 CACHE_NAME 漂移 13 版本未被发现。
  // v5.29 P2-V28-TC-3: allowedPrefixes 改为动态生成最近 5 个版本，自动清理旧版本，防止列表无限膨胀。
  it("v5.19 P1-2: CACHE_NAME 与产品版本同步（不得停在旧版本）", () => {
    // v5.29 P2-V28-TC-3: 动态生成最近 5 个版本前缀（当前 v5.29-v5.33），自动清理旧版本
    const currentVersion = 33; // 当前版本号（v5.33）
    const keepRecent = 5; // 保留最近 5 个版本
    const allowedPrefixes = Array.from({ length: keepRecent }, (_, i) => `v5.${currentVersion - i}-pwa-`);
    const matched = allowedPrefixes.some((p) =>
      new RegExp(`const CACHE_NAME\\s*=\\s*['"]${p.replace(/\./g, "\\.")}`).test(swSource),
    );
    expect(matched).toBe(true);
    // 验证 allowedPrefixes 长度不超过 keepRecent（防回归）
    expect(allowedPrefixes.length).toBe(keepRecent);
    // 排除明显漂移的旧版本（v5.6 漂移 13 版本）
    expect(swSource).not.toMatch(/CACHE_NAME\s*=\s*['"]v5\.6-pwa-/);
    expect(swSource).not.toMatch(/CACHE_NAME\s*=\s*['"]v2\.9-pwa-/);
    expect(swSource).not.toMatch(/CACHE_NAME\s*=\s*['"]v5\.5-pwa-/);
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
