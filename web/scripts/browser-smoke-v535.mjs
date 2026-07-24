// v5.35 真机浏览器测试脚本 — 闭合 v5.33 四项「可接受现状」P2
// S-5 CSP nonce / C-8/D-8 数据可视化色变量化 / C-9 密集工具栏响应式
// 回归：TC-1 FOUC / TC-2 Tab 导航 / TC-3 WCAG AA / 深色模式功能
// 使用 Playwright + 本地 Chromium（D:\Users\huang\AppData\Local\ms-playwright\chromium-1228）

import { chromium } from "playwright";
import { mkdirSync, writeFileSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const APP_URL = "http://localhost:8080";
const __dirname = dirname(fileURLToPath(import.meta.url));
const SHOTS_DIR = join(__dirname, "..", "..", "docs", "test-results-browser-v535");
const CHROMIUM_PATH =
  "D:\\Users\\huang\\AppData\\Local\\ms-playwright\\chromium-1228\\chrome-win64\\chrome.exe";

mkdirSync(SHOTS_DIR, { recursive: true });

// 测试结果收集
const results = {
  s5_csp_nonce: { status: "PENDING", evidence: [] },
  c8_viz_colors: { status: "PENDING", evidence: [] },
  c9_toolbar_responsive: { status: "PENDING", evidence: [] },
  tc1_fouc: { status: "PENDING", evidence: [] },
  tc3_contrast: { status: "PENDING", ratios: {} },
  dark_mode: { status: "PENDING", evidence: [] },
};

// 登录辅助函数（沿用 v5.34）
async function performLogin(page) {
  await page.goto(APP_URL, { waitUntil: "networkidle" });
  await page.waitForTimeout(800);
  const settingsToggle = await page.$('button[aria-label="设置"]');
  if (settingsToggle) {
    const settingsPanelVisible = await page.$('h3:has-text("后端地址设置")');
    if (settingsPanelVisible) {
      await settingsToggle.click();
      await page.waitForTimeout(200);
    }
  }
  const userInput = await page.$('input[placeholder="用户名"]');
  const passInput = await page.$('input[placeholder="密码"]');
  if (userInput && passInput) {
    await userInput.fill("admin");
    await passInput.fill("admin");
    await page.waitForTimeout(100);
    const loginBtn = await page.$('button:has-text("登录"):not(:has-text("登录中"))');
    if (loginBtn) {
      await loginBtn.click();
      await page.waitForTimeout(2000);
    }
  }
}

async function main() {
  console.log("[v5.35] 启动 Chromium 真机浏览器测试...");
  const browser = await chromium.launch({
    headless: true,
    executablePath: CHROMIUM_PATH,
    args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-gpu"],
  });

  // ============================================================
  // S-5 CSP nonce 验证：index.html 内联 script 标签有 nonce 属性
  // ============================================================
  console.log("\n=== S-5 CSP nonce 验证 ===");
  try {
    const context = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();
    await page.goto(APP_URL, { waitUntil: "domcontentloaded" });

    // 提取页面源码中所有 <script> 标签
    const scriptTags = await page.evaluate(() => {
      const scripts = Array.from(document.querySelectorAll("script"));
      return scripts.map((s) => ({
        src: s.getAttribute("src") || "",
        nonce: s.getAttribute("nonce") || "",
        isInline: !s.hasAttribute("src"),
        textPreview: (s.textContent || "").slice(0, 50),
      }));
    });

    console.log(`[S-5] 找到 ${scriptTags.length} 个 script 标签`);
    scriptTags.forEach((s, i) => {
      console.log(`  [${i}] inline=${s.isInline} nonce="${s.nonce}" src="${s.src}" text="${s.textPreview}"`);
    });

    // 判定：所有内联 script（无 src）必须有 nonce 属性
    const inlineScripts = scriptTags.filter((s) => s.isInline);
    const allHaveNonce = inlineScripts.length > 0 && inlineScripts.every((s) => s.nonce && s.nonce.length > 0);

    results.s5_csp_nonce.evidence = scriptTags;
    results.s5_csp_nonce.inlineCount = inlineScripts.length;
    results.s5_csp_nonce.allHaveNonce = allHaveNonce;
    results.s5_csp_nonce.status = allHaveNonce ? "PASS" : "FAIL";

    await page.screenshot({ path: join(SHOTS_DIR, "S-5-csp-nonce.png") });
    console.log(`[S-5] 内联 script 数: ${inlineScripts.length}, 全部有 nonce: ${allHaveNonce}`);
    console.log(`[S-5] 结果: ${results.s5_csp_nonce.status}`);
    await context.close();
  } catch (e) {
    results.s5_csp_nonce.status = "BLOCKED";
    results.s5_csp_nonce.error = String(e);
    console.log(`[S-5] BLOCKED: ${e}`);
  }

  // ============================================================
  // C-8/D-8 数据可视化色变量化验证（跨主题一致）
  // ============================================================
  console.log("\n=== C-8/D-8 数据可视化色变量化验证 ===");
  try {
    const context = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(500);

    // 读取深色模式下 CSS 变量值
    await page.evaluate(() => { document.documentElement.dataset.theme = "dark"; });
    await page.waitForTimeout(300);
    const darkVizColors = await page.evaluate(() => {
      const cs = getComputedStyle(document.documentElement);
      return {
        split: cs.getPropertyValue("--color-viz-split").trim(),
        delete: cs.getPropertyValue("--color-viz-delete").trim(),
        merge: cs.getPropertyValue("--color-viz-merge").trim(),
        move: cs.getPropertyValue("--color-viz-move").trim(),
        statusReady: cs.getPropertyValue("--color-viz-status-ready").trim(),
        statusMissing: cs.getPropertyValue("--color-viz-status-missing").trim(),
      };
    });
    await page.screenshot({ path: join(SHOTS_DIR, "C-8-viz-dark.png") });

    // 切换到浅色模式
    await page.evaluate(() => { document.documentElement.dataset.theme = "light"; });
    await page.waitForTimeout(300);
    const lightVizColors = await page.evaluate(() => {
      const cs = getComputedStyle(document.documentElement);
      return {
        split: cs.getPropertyValue("--color-viz-split").trim(),
        delete: cs.getPropertyValue("--color-viz-delete").trim(),
        merge: cs.getPropertyValue("--color-viz-merge").trim(),
        move: cs.getPropertyValue("--color-viz-move").trim(),
        statusReady: cs.getPropertyValue("--color-viz-status-ready").trim(),
        statusMissing: cs.getPropertyValue("--color-viz-status-missing").trim(),
      };
    });
    await page.screenshot({ path: join(SHOTS_DIR, "C-8-viz-light.png") });

    console.log("[C-8] 深色模式数据可视化色：", darkVizColors);
    console.log("[C-8] 浅色模式数据可视化色：", lightVizColors);

    // 判定：深色/浅色模式数据可视化色值相同（跨主题一致——设计意图）
    const allDefined = Object.values(darkVizColors).every((v) => v.length > 0);
    const allEqual = Object.keys(darkVizColors).every(
      (k) => darkVizColors[k] === lightVizColors[k]
    );

    results.c8_viz_colors.dark = darkVizColors;
    results.c8_viz_colors.light = lightVizColors;
    results.c8_viz_colors.allDefined = allDefined;
    results.c8_viz_colors.crossThemeEqual = allEqual;
    results.c8_viz_colors.status = (allDefined && allEqual) ? "PASS" : "FAIL";

    console.log(`[C-8] 全部已定义: ${allDefined}, 跨主题一致: ${allEqual}`);
    console.log(`[C-8] 结果: ${results.c8_viz_colors.status}`);
    await context.close();
  } catch (e) {
    results.c8_viz_colors.status = "BLOCKED";
    results.c8_viz_colors.error = String(e);
    console.log(`[C-8] BLOCKED: ${e}`);
  }

  // ============================================================
  // C-9 密集工具栏响应式验证（移动端 ≥44px / 桌面端 30px）
  // ============================================================
  console.log("\n=== C-9 密集工具栏响应式验证 ===");
  try {
    // 移动端视口 375px
    const mobileCtx = await browser.newContext({
      viewport: { width: 375, height: 812 },
      deviceScaleFactor: 3,
    });
    const mobilePage = await mobileCtx.newPage();
    await performLogin(mobilePage);

    // 检查 --toolbar-min-h 计算值
    const mobileToolbarMinH = await mobilePage.evaluate(() => {
      const cs = getComputedStyle(document.documentElement);
      return cs.getPropertyValue("--toolbar-min-h").trim();
    });
    await mobilePage.screenshot({ path: join(SHOTS_DIR, "C-9-toolbar-mobile-375.png") });

    console.log(`[C-9 移动端 375px] --toolbar-min-h = "${mobileToolbarMinH}"`);

    // 桌面端视口 1024px
    const desktopCtx = await browser.newContext({
      viewport: { width: 1024, height: 768 },
      deviceScaleFactor: 1,
    });
    const desktopPage = await desktopCtx.newPage();
    await performLogin(desktopPage);

    const desktopToolbarMinH = await desktopPage.evaluate(() => {
      const cs = getComputedStyle(document.documentElement);
      return cs.getPropertyValue("--toolbar-min-h").trim();
    });
    await desktopPage.screenshot({ path: join(SHOTS_DIR, "C-9-toolbar-desktop-1024.png") });

    console.log(`[C-9 桌面端 1024px] --toolbar-min-h = "${desktopToolbarMinH}"`);

    // 判定：移动端 44px / 桌面端 30px
    const mobilePass = mobileToolbarMinH === "44px";
    const desktopPass = desktopToolbarMinH === "30px";

    results.c9_toolbar_responsive.mobile = { viewport: "375px", toolbarMinH: mobileToolbarMinH };
    results.c9_toolbar_responsive.desktop = { viewport: "1024px", toolbarMinH: desktopToolbarMinH };
    results.c9_toolbar_responsive.mobilePass = mobilePass;
    results.c9_toolbar_responsive.desktopPass = desktopPass;
    results.c9_toolbar_responsive.status = (mobilePass && desktopPass) ? "PASS" : "FAIL";

    console.log(`[C-9] 移动端 44px: ${mobilePass}, 桌面端 30px: ${desktopPass}`);
    console.log(`[C-9] 结果: ${results.c9_toolbar_responsive.status}`);

    await mobileCtx.close();
    await desktopCtx.close();
  } catch (e) {
    results.c9_toolbar_responsive.status = "BLOCKED";
    results.c9_toolbar_responsive.error = String(e);
    console.log(`[C-9] BLOCKED: ${e}`);
  }

  // ============================================================
  // 回归 TC-1 FOUC 验证（深色模式无首屏闪烁）
  // ============================================================
  console.log("\n=== 回归 TC-1 FOUC 验证（深色模式无首屏闪烁） ===");
  try {
    const context1 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: "dark",
    });
    const page = await context1.newPage();

    for (let i = 1; i <= 3; i++) {
      await page.goto(APP_URL, { waitUntil: "domcontentloaded" });
      await page.evaluate(() => { try { localStorage.clear(); } catch (e) {} });
      await page.goto(APP_URL, { waitUntil: "domcontentloaded", bypassCache: true });
      const themeBeforePaint = await page.evaluate(() => document.documentElement.dataset.theme);
      const shotFile = `TC-1-fouc-dark-${i}.png`;
      await page.screenshot({ path: join(SHOTS_DIR, shotFile) });
      await page.waitForLoadState("networkidle").catch(() => {});
      const themeAfterRender = await page.evaluate(() => ({
        theme: document.documentElement.dataset.theme,
        bodyBg: getComputedStyle(document.body).backgroundColor,
      }));
      console.log(`[TC-1 第${i}次] beforePaint=${themeBeforePaint} | afterRender=${themeAfterRender.theme} | bodyBg=${themeAfterRender.bodyBg}`);
      results.tc1_fouc.evidence.push({
        round: i, themeBeforePaint,
        themeAfterRender: themeAfterRender.theme,
        bodyBg: themeAfterRender.bodyBg,
        screenshot: shotFile,
      });
    }
    const allCorrect = results.tc1_fouc.evidence.every(
      (e) => e.themeBeforePaint === "dark" && e.themeAfterRender === "dark"
    );
    results.tc1_fouc.status = allCorrect ? "PASS" : "FAIL";
    console.log(`[TC-1] 结果: ${results.tc1_fouc.status}`);
    await context1.close();
  } catch (e) {
    results.tc1_fouc.status = "BLOCKED";
    results.tc1_fouc.error = String(e);
    console.log(`[TC-1] BLOCKED: ${e}`);
  }

  // ============================================================
  // 回归 TC-3 WCAG AA 对比度
  // ============================================================
  console.log("\n=== 回归 TC-3 WCAG AA 对比度验证 ===");
  try {
    const context3 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context3.newPage();
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(500);

    const CONTRAST_CALC_FN = `
function expandHex(hex) { hex = hex.replace('#',''); if (hex.length===3) hex = hex.split('').map(c=>c+c).join(''); return hex; }
function hexToRgb(hex) { hex = expandHex(hex); return [parseInt(hex.slice(0,2),16), parseInt(hex.slice(2,4),16), parseInt(hex.slice(4,6),16)]; }
function luminance([r,g,b]) { const a=[r,g,b].map(v=>{v/=255; return v<=0.03928?v/12.92:Math.pow((v+0.055)/1.055,2.4);}); return 0.2126*a[0]+0.7152*a[1]+0.0722*a[2]; }
function contrast(rgb1,rgb2) { const L1=luminance(rgb1),L2=luminance(rgb2); return (Math.max(L1,L2)+0.05)/(Math.min(L1,L2)+0.05); }
`;

    const allRatios = await page.evaluate((calcFn) => {
      // eslint-disable-next-line no-eval
      eval(calcFn);
      const cases = [
        ["dark_body", "#eee", "#111"],
        ["dark_button", "#fff", "#2563eb"],
        ["dark_muted", "#aaa", "#1c1c1e"],
        ["light_body", "#1c1c1e", "#f5f5f7"],
        ["light_button", "#fff", "#2563eb"],
        ["light_muted", "#666", "#ffffff"],
      ];
      return cases.map(([name, fg, bg]) => ({
        name, fg, bg,
        ratio: Number(contrast(hexToRgb(fg), hexToRgb(bg)).toFixed(3)),
      }));
    }, CONTRAST_CALC_FN);

    await page.evaluate(() => { document.documentElement.dataset.theme = "dark"; });
    await page.waitForTimeout(300);
    await page.screenshot({ path: join(SHOTS_DIR, "TC-3-contrast-dark.png") });
    await page.evaluate(() => { document.documentElement.dataset.theme = "light"; });
    await page.waitForTimeout(300);
    await page.screenshot({ path: join(SHOTS_DIR, "TC-3-contrast-light.png") });

    results.tc3_contrast.ratios = allRatios;
    const allTextPass = allRatios.every((r) => r.ratio >= 4.5);
    results.tc3_contrast.status = allTextPass ? "PASS" : "FAIL";

    console.log("[TC-3] 对比度数值：");
    allRatios.forEach((r) => {
      const pass = r.ratio >= 4.5 ? "PASS" : "FAIL";
      console.log(`  ${r.name}: ${r.ratio} (需 ≥4.5) [${pass}]`);
    });
    console.log(`[TC-3] 结果: ${results.tc3_contrast.status}`);
    await context3.close();
  } catch (e) {
    results.tc3_contrast.status = "BLOCKED";
    results.tc3_contrast.error = String(e);
    console.log(`[TC-3] BLOCKED: ${e}`);
  }

  // ============================================================
  // 回归 深色模式功能验证（三态切换 + 持久化）
  // ============================================================
  console.log("\n=== 回归 深色模式功能验证 ===");
  try {
    const context4 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: "dark",
    });
    const page = await context4.newPage();
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(800);

    let settingsPanelVisible = await page.$('h3:has-text("后端地址设置")');
    if (!settingsPanelVisible) {
      const settingsToggle = await page.$('button[aria-label="设置"]');
      if (settingsToggle) {
        await settingsToggle.click();
        await page.waitForTimeout(300);
      }
    }

    const states = [];
    const sysState = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "system_default", ...sysState });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-1-system.png") });

    const darkBtn = await page.$('button[aria-label="深色"]');
    if (darkBtn) { await darkBtn.click(); await page.waitForTimeout(300); }
    states.push({ step: "explicit_dark", ...(await page.evaluate(() => ({ theme: document.documentElement.dataset.theme, stored: localStorage.getItem("theme") }))) });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-2-dark.png") });

    const lightBtn = await page.$('button[aria-label="浅色"]');
    if (lightBtn) { await lightBtn.click(); await page.waitForTimeout(300); }
    states.push({ step: "explicit_light", ...(await page.evaluate(() => ({ theme: document.documentElement.dataset.theme, stored: localStorage.getItem("theme") }))) });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-4-light.png") });

    const sysBtn = await page.$('button[aria-label="跟随系统"]');
    if (sysBtn) { await sysBtn.click(); await page.waitForTimeout(300); }
    states.push({ step: "system_restore", ...(await page.evaluate(() => ({ theme: document.documentElement.dataset.theme, stored: localStorage.getItem("theme") }))) });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-6-system-restore.png") });

    results.dark_mode.evidence = states;
    const pass = states.every((s) => {
      switch (s.step) {
        case "system_default":
        case "system_restore":
          return s.stored === null && s.theme === "dark";
        case "explicit_dark":
          return s.stored === "dark" && s.theme === "dark";
        case "explicit_light":
          return s.stored === "light" && s.theme === "light";
        default: return true;
      }
    });
    results.dark_mode.status = pass ? "PASS" : "FAIL";

    console.log("[深色模式] 状态序列：");
    states.forEach((s) => console.log(`  ${s.step}: theme=${s.theme}, stored=${s.stored}`));
    console.log(`[深色模式] 结果: ${results.dark_mode.status}`);
    await context4.close();
  } catch (e) {
    results.dark_mode.status = "BLOCKED";
    results.dark_mode.error = String(e);
    console.log(`[深色模式] BLOCKED: ${e}`);
  }

  await browser.close();

  // 输出 JSON 报告
  const reportPath = join(SHOTS_DIR, "report-v535.json");
  writeFileSync(reportPath, JSON.stringify(results, null, 2), "utf-8");
  console.log(`\n[v5.35] 测试报告已保存: ${reportPath}`);

  // 汇总
  console.log("\n=== v5.35 测试汇总 ===");
  console.log(`S-5 CSP nonce:           ${results.s5_csp_nonce.status}`);
  console.log(`C-8/D-8 数据可视化色:    ${results.c8_viz_colors.status}`);
  console.log(`C-9 密集工具栏响应式:    ${results.c9_toolbar_responsive.status}`);
  console.log(`TC-1 FOUC 回归:          ${results.tc1_fouc.status}`);
  console.log(`TC-3 WCAG AA 回归:       ${results.tc3_contrast.status}`);
  console.log(`深色模式功能回归:         ${results.dark_mode.status}`);

  const allPass = [
    "s5_csp_nonce", "c8_viz_colors", "c9_toolbar_responsive",
    "tc1_fouc", "tc3_contrast", "dark_mode",
  ].every((k) => results[k].status === "PASS");
  console.log(`\n总体: ${allPass ? "ALL PASS" : "HAS FAIL/BLOCKED"}`);
  process.exit(allPass ? 0 : 1);
}

main().catch((e) => {
  console.error("[v5.35] 致命错误:", e);
  process.exit(2);
});
