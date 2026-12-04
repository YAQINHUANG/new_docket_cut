// v5.35.1 性能采集脚本 — 独立复核真机浏览器性能指标
// 采集：首屏加载 / FCP / 主题切换响应时间
import { chromium } from "playwright";
import fs from "node:fs";
import path from "node:path";

const BASE = "http://localhost:8080";
const OUT_DIR = path.resolve(process.cwd(), "..", "docs", "test-results-browser-v535");
fs.mkdirSync(OUT_DIR, { recursive: true });

const CHROMIUM_PATH =
  "D:\\Users\\{user}\\AppData\\Local\\ms-playwright\\chromium-1228\\chrome-win64\\chrome.exe";

async function main() {
  const browser = await chromium.launch({ headless: true, executablePath: CHROMIUM_PATH });
  const results = {};

  // 1. 首屏加载性能（冷加载，移动端视口 384x792）
  const ctx1 = await browser.newContext({ viewport: { width: 384, height: 792 } });
  const page1 = await ctx1.newPage();
  const resp = await page1.goto(BASE, { waitUntil: "networkidle" });

  const navTiming = await page1.evaluate(() => {
    const t = performance.getEntriesByType("navigation")[0];
    return {
      ttfb: Math.round(t.responseStart - t.requestStart),
      domInteractive: Math.round(t.domInteractive),
      domContentLoaded: Math.round(t.domContentLoadedEventEnd),
      loadComplete: Math.round(t.loadEventEnd),
    };
  });
  const fcp = await page1.evaluate(() => {
    const e = performance.getEntriesByName("first-contentful-paint")[0];
    return e ? Math.round(e.startTime) : null;
  });
  const transferSize = resp.request().sizes().transferSize;
  results.coldLoad = { ...navTiming, fcp, transferSizeKB: Math.round(transferSize / 1024) };
  await ctx1.close();

  // 2. 主题切换响应时间（登录页 ThemeToggle）
  const ctx2 = await browser.newContext({ viewport: { width: 384, height: 792 } });
  const page2 = await ctx2.newPage();
  await page2.goto(BASE, { waitUntil: "networkidle" });

  // 等待页面稳定
  await page2.waitForTimeout(500);

  // 查找主题切换按钮并采集切换时间
  const switchTimes = [];
  for (let i = 0; i < 10; i++) {
    const t = await page2.evaluate(() => {
      // 查找主题切换按钮（SettingsPanel 中的 ThemeToggle 或带 aria-pressed 的按钮）
      const btn = document.querySelector("button[aria-pressed]");
      if (!btn) return null;
      const t0 = performance.now();
      btn.click();
      return new Promise((resolve) => {
        const obs = new MutationObserver(() => {
          resolve(performance.now() - t0);
          obs.disconnect();
        });
        obs.observe(document.documentElement, { attributes: true, attributeFilter: ["data-theme"] });
        setTimeout(() => resolve(null), 500);
      });
    });
    if (t !== null) switchTimes.push(Math.round(t * 10) / 10);
    await page2.waitForTimeout(150);
  }

  results.themeSwitch = {
    samples: switchTimes.length,
    times: switchTimes,
    avg: switchTimes.length > 0 ? Math.round((switchTimes.reduce((a, b) => a + b, 0) / switchTimes.length) * 10) / 10 : null,
    max: switchTimes.length > 0 ? Math.round(Math.max(...switchTimes) * 10) / 10 : null,
  };
  await ctx2.close();

  // 3. 内存使用（登录页状态）
  const ctx3 = await browser.newContext({ viewport: { width: 384, height: 792 } });
  const page3 = await ctx3.newPage();
  await page3.goto(BASE, { waitUntil: "networkidle" });
  await page3.waitForTimeout(1000);
  const mem = await page3.evaluate(() => {
    const m = performance.memory;
    return m ? {
      usedJSMB: (m.usedJSHeapSize / 1048576).toFixed(2),
      totalJSMB: (m.totalJSHeapSize / 1048576).toFixed(2),
      limitMB: (m.jsHeapSizeLimit / 1048576).toFixed(0),
    } : null;
  });
  results.memory = mem;
  await ctx3.close();

  await browser.close();

  // 输出
  const report = {
    timestamp: new Date().toISOString(),
    baseline: "v5.35 (26467fe)",
    reviewVersion: "v5.35.1",
    results,
  };

  const outPath = path.join(OUT_DIR, "perf-v535.1.json");
  fs.writeFileSync(outPath, JSON.stringify(report, null, 2));

  console.log("=== v5.35.1 性能采集结果 ===");
  console.log("");
  console.log("1. 首屏加载（冷加载，384x792 移动端视口）:");
  console.log(`   TTFB: ${results.coldLoad.ttfb}ms`);
  console.log(`   DOM Interactive: ${results.coldLoad.domInteractive}ms`);
  console.log(`   DOMContentLoaded: ${results.coldLoad.domContentLoaded}ms`);
  console.log(`   FCP: ${results.coldLoad.fcp !== null ? results.coldLoad.fcp + "ms" : "N/A"}`);
  console.log(`   Load Complete: ${results.coldLoad.loadComplete}ms`);
  console.log(`   Transfer Size: ${results.coldLoad.transferSizeKB} KB`);
  console.log("");
  console.log("2. 主题切换响应时间:");
  console.log(`   样本数: ${results.themeSwitch.samples}`);
  if (results.themeSwitch.samples > 0) {
    console.log(`   各次: ${results.themeSwitch.times.join(", ")} ms`);
    console.log(`   平均: ${results.themeSwitch.avg}ms`);
    console.log(`   最大: ${results.themeSwitch.max}ms`);
  } else {
    console.log("   (未找到主题切换按钮，跳过)");
  }
  console.log("");
  console.log("3. 内存使用（登录页稳态）:");
  console.log(`   JS Heap Used: ${results.memory ? results.memory.usedJSMB + " MB" : "N/A"}`);
  console.log(`   JS Heap Total: ${results.memory ? results.memory.totalJSMB + " MB" : "N/A"}`);
  console.log(`   Heap Limit: ${results.memory ? results.memory.limitMB + " MB" : "N/A"}`);
  console.log("");
  console.log(`报告已保存: ${outPath}`);
}

main().catch((e) => {
  console.error("性能采集失败:", e.message);
  process.exit(1);
});
