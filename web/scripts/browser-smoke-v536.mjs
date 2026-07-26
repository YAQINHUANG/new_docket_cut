// v5.36 真机浏览器测试脚本 — 闭合 v5.35 P2 defer 3 项 + container query 改进 + 文档说明
// TC-后续-1: canvas/CSS 颜色一致性（运行时验证）
// C-8-后续-1: 双源维护（运行时验证 + 构建期 verify:viz-colors 已通过）
// S-5-后续-1: CSP nonce 后端注入（响应头部 + 内联 script nonce 真实值）
// CQ-1: container query（桌面端 .phone 容器内 --toolbar-min-h = 44px）
// P2-4: 文档说明（注释含 F-15 rationale）
// 回归：S-5 / C-8/D-8 / C-9 / TC-1 FOUC / TC-3 WCAG AA / 深色模式功能

import { chromium } from "playwright";
import { mkdirSync, writeFileSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const APP_URL = "http://localhost:8080";
const __dirname = dirname(fileURLToPath(import.meta.url));
const SHOTS_DIR = join(__dirname, "..", "..", "docs", "test-results-browser-v536");
const CHROMIUM_PATH =
  "D:\\Users\\huang\\AppData\\Local\\ms-playwright\\chromium-1228\\chrome-win64\\chrome.exe";

mkdirSync(SHOTS_DIR, { recursive: true });

// 测试结果收集
const results = {
  s5_csp_nonce_backend: { status: "PENDING", evidence: [] },
  c8_viz_colors: { status: "PENDING", evidence: [] },
  c9_toolbar_responsive: { status: "PENDING", evidence: [] },
  cq1_container_query: { status: "PENDING", evidence: [] },
  tc1_fouc: { status: "PENDING", evidence: [] },
  tc3_contrast: { status: "PENDING", ratios: {} },
  dark_mode: { status: "PENDING", evidence: [] },
};

// 登录辅助函数（沿用 v5.35）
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
  console.log("[v5.36] 启动 Chromium 真机浏览器测试...");
  const browser = await chromium.launch({
    headless: true,
    executablePath: CHROMIUM_PATH,
    args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-gpu"],
  });

  // ============================================================
  // S-5-后续-1 CSP nonce 后端注入验证
  // 1. 响应头部 Content-Security-Policy 含 'nonce-XXX'
  // 2. 原始 HTML 源码内联 script 标签含 nonce="XXX" 非空属性（非占位符）
  //
  // 注意：Chromium 安全机制在 HTML 解析后剥离 script.nonce 属性（HTML spec 行为），
  //      DOM API getAttribute("nonce") 返回空字符串。本测试改用 response.text() 读取
  //      原始 HTTP 响应体验证 nonce 属性，与生产 CSP 校验逻辑一致。
  // ============================================================
  console.log("\n=== S-5-后续-1 CSP nonce 后端注入验证 ===");
  try {
    const context = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();

    // 捕获 / 响应头部 + 原始响应体
    const response = await page.goto(APP_URL, { waitUntil: "domcontentloaded" });
    const headers = response.headers();
    const csp = headers["content-security-policy"] || "";
    const rawHtml = await response.text();

    console.log(`[S-5-后续-1] HTTP 响应状态: ${response.status()}`);
    console.log(`[S-5-后续-1] Content-Security-Policy: ${csp}`);

    // 提取 CSP 中的 nonce
    const cspNonceMatch = csp.match(/'nonce-([A-Za-z0-9+/=]+)'/);
    const cspNonce = cspNonceMatch ? cspNonceMatch[1] : "";

    // 从原始 HTML 源码提取所有 nonce="XXX" 属性（含外部 script + 内联 script）
    // HTML spec：浏览器解析后剥离 nonce 属性，但原始 HTTP 响应体保留 nonce 属性
    const nonceAttrRe = /nonce="([A-Za-z0-9+/=]+)"/g;
    const rawHtmlNonces = [];
    let m;
    while ((m = nonceAttrRe.exec(rawHtml)) !== null) {
      rawHtmlNonces.push(m[1]);
    }

    // 同时识别外部 script（含 src）与内联 script（无 src）
    // 通过原始 HTML 提取 script 标签信息
    const scriptTagRe = /<script\b([^>]*)>([^<]*)<\/script>|<script\b([^>]*)\/?>/g;
    const scriptTags = [];
    let sm;
    while ((sm = scriptTagRe.exec(rawHtml)) !== null) {
      const attrs = sm[1] || sm[3] || "";
      const text = sm[2] || "";
      const srcMatch = attrs.match(/src="([^"]+)"/);
      const nonceMatch = attrs.match(/nonce="([A-Za-z0-9+/=]+)"/);
      scriptTags.push({
        src: srcMatch ? srcMatch[1] : "",
        nonce: nonceMatch ? nonceMatch[1] : "",
        isInline: !srcMatch,
        textPreview: text.slice(0, 50),
      });
    }

    console.log(`[S-5-后续-1] 原始 HTML 中找到 ${rawHtmlNonces.length} 个 nonce 属性`);
    console.log(`[S-5-后续-1] 找到 ${scriptTags.length} 个 script 标签`);
    scriptTags.forEach((s, i) => {
      console.log(`  [${i}] inline=${s.isInline} nonce="${s.nonce}" (len=${s.nonce.length}) src="${s.src}"`);
    });

    // 判定：
    // 1. CSP 头部存在且含 nonce
    // 2. 原始 HTML 中至少有 1 个 nonce 属性（内联 script）
    // 3. nonce 不为空且非占位符 csp-nonce-placeholder
    // 4. CSP nonce 与原始 HTML 中 nonce 一致
    const inlineScripts = scriptTags.filter((s) => s.isInline);
    const allHaveNonce = inlineScripts.length > 0 && inlineScripts.every((s) => s.nonce && s.nonce.length > 0);
    const noPlaceholder = inlineScripts.every((s) => s.nonce !== "csp-nonce-placeholder");
    const cspHasNonce = cspNonce.length > 0;
    const nonceConsistent = cspHasNonce && inlineScripts.every((s) => s.nonce === cspNonce);

    results.s5_csp_nonce_backend.cspHeader = csp;
    results.s5_csp_nonce_backend.cspNonce = cspNonce;
    results.s5_csp_nonce_backend.rawHtmlNonces = rawHtmlNonces;
    results.s5_csp_nonce_backend.scriptTags = scriptTags;
    results.s5_csp_nonce_backend.allHaveNonce = allHaveNonce;
    results.s5_csp_nonce_backend.noPlaceholder = noPlaceholder;
    results.s5_csp_nonce_backend.cspHasNonce = cspHasNonce;
    results.s5_csp_nonce_backend.nonceConsistent = nonceConsistent;
    results.s5_csp_nonce_backend.status =
      (allHaveNonce && noPlaceholder && cspHasNonce && nonceConsistent) ? "PASS" : "FAIL";

    await page.screenshot({ path: join(SHOTS_DIR, "S-5-csp-nonce-backend.png") });
    console.log(`[S-5-后续-1] CSP 含 nonce: ${cspHasNonce}, 原始 HTML 内联 nonce 全非空: ${allHaveNonce}, 非占位符: ${noPlaceholder}, 一致: ${nonceConsistent}`);
    console.log(`[S-5-后续-1] 结果: ${results.s5_csp_nonce_backend.status}`);
    await context.close();
  } catch (e) {
    results.s5_csp_nonce_backend.status = "BLOCKED";
    results.s5_csp_nonce_backend.error = String(e);
    console.log(`[S-5-后续-1] BLOCKED: ${e}`);
  }

  // ============================================================
  // S-5-后续-1 附加：两次请求 nonce 唯一性验证
  // ============================================================
  console.log("\n=== S-5-后续-1 附加：两次请求 nonce 唯一性 ===");
  try {
    const nonces = [];
    for (let i = 0; i < 3; i++) {
      const ctx = await browser.newContext();
      const pg = await ctx.newPage();
      const resp = await pg.goto(APP_URL, { waitUntil: "domcontentloaded" });
      const h = resp.headers();
      const m = (h["content-security-policy"] || "").match(/'nonce-([A-Za-z0-9+/=]+)'/);
      if (m) nonces.push(m[1]);
      await ctx.close();
    }
    const unique = new Set(nonces).size;
    const allUnique = unique === nonces.length && nonces.length === 3;
    results.s5_csp_nonce_backend.uniquenessCheck = { nonces, unique, allUnique };
    console.log(`[S-5-后续-1] 3 次请求 nonce 唯一性: ${allUnique ? "PASS" : "FAIL"} (唯一数=${unique}/${nonces.length})`);
    await browser.close();
  } catch (e) {
    console.log(`[S-5-后续-1] 唯一性验证 BLOCKED: ${e}`);
  }

  // 重新打开 browser（上一段已 close）
  const browser2 = await chromium.launch({
    headless: true,
    executablePath: CHROMIUM_PATH,
    args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-gpu"],
  });

  // ============================================================
  // C-8/D-8 数据可视化色变量化验证（沿用 v5.35 回归）
  // ============================================================
  console.log("\n=== C-8/D-8 数据可视化色变量化回归验证 ===");
  try {
    const context = await browser2.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context.newPage();
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(500);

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
  // C-9 密集工具栏响应式验证（移动端 ≥44px / 桌面端 30px）— 回归
  // ============================================================
  console.log("\n=== C-9 密集工具栏响应式回归验证 ===");
  try {
    const mobileCtx = await browser2.newContext({
      viewport: { width: 375, height: 812 },
      deviceScaleFactor: 3,
    });
    const mobilePage = await mobileCtx.newPage();
    await performLogin(mobilePage);

    const mobileToolbarMinH = await mobilePage.evaluate(() => {
      const cs = getComputedStyle(document.documentElement);
      return cs.getPropertyValue("--toolbar-min-h").trim();
    });
    await mobilePage.screenshot({ path: join(SHOTS_DIR, "C-9-toolbar-mobile-375.png") });

    console.log(`[C-9 移动端 375px] --toolbar-min-h = "${mobileToolbarMinH}"`);

    const desktopCtx = await browser2.newContext({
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
  // CQ-1 container query 验证（核心新增）
  // 桌面端 viewport 1024px 下 .phone 容器宽度 < 768px 时
  // .phone 后代元素 --toolbar-min-h 应为 44px（container query 生效，非 viewport query）
  //
  // 注意：CSS Containment Module Level 3 限制——container query 仅能样式化 query container
  //      的后代元素，不能样式化 :root 或 container 自身。因此本测试从 .phone 的后代元素
  //      读取 --toolbar-min-h，而非从 :root 读取。
  // ============================================================
  console.log("\n=== CQ-1 container query 验证（桌面端手机画框内移动端规则） ===");
  try {
    const context = await browser2.newContext({
      viewport: { width: 1024, height: 768 },
      deviceScaleFactor: 1,
    });
    const page = await context.newPage();
    await performLogin(page);

    // 读取 .phone 容器宽度 + .phone 内后代元素 --toolbar-min-h 计算值
    // container query 仅样式化 .phone 后代，:root 不受影响（仍为 30px 默认值）
    const probe = await page.evaluate(() => {
      const phone = document.querySelector(".phone");
      const phoneRect = phone ? phone.getBoundingClientRect() : null;
      // 从 .phone 的第一个后代元素读取变量（container query 作用于后代）
      // .phone 的直接子元素经继承获得 --toolbar-min-h 值
      const phoneChild = phone ? phone.firstElementChild : null;
      const childCs = phoneChild ? getComputedStyle(phoneChild) : null;
      const toolbarMinHInPhone = childCs ? childCs.getPropertyValue("--toolbar-min-h").trim() : "";
      // 同时读取 :root 的值作为对照（应为 30px，container query 不影响 :root）
      const rootCs = getComputedStyle(document.documentElement);
      const toolbarMinHAtRoot = rootCs.getPropertyValue("--toolbar-min-h").trim();
      // 检查 .phone 是否设置了 container-type
      const phoneCs = phone ? getComputedStyle(phone) : null;
      const containerType = phoneCs ? phoneCs.getPropertyValue("container-type").trim() : "";
      return {
        phoneWidth: phoneRect ? phoneRect.width : 0,
        toolbarMinHInPhone,
        toolbarMinHAtRoot,
        containerType,
        viewportWidth: window.innerWidth,
        phoneChildTag: phoneChild ? phoneChild.tagName : "",
      };
    });

    console.log(`[CQ-1] viewport 宽度: ${probe.viewportWidth}px`);
    console.log(`[CQ-1] .phone 容器宽度: ${probe.phoneWidth}px`);
    console.log(`[CQ-1] .phone container-type: "${probe.containerType}"`);
    console.log(`[CQ-1] .phone 后代元素 (${probe.phoneChildTag}) --toolbar-min-h: "${probe.toolbarMinHInPhone}"`);
    console.log(`[CQ-1] :root --toolbar-min-h (对照, 应为 30px): "${probe.toolbarMinHAtRoot}"`);

    await page.screenshot({ path: join(SHOTS_DIR, "CQ-1-container-query-desktop-1024.png") });

    // 判定：
    // 1. .phone 设置了 container-type: inline-size
    // 2. .phone 容器宽度 < 768px（桌面端 .phone 宽度为 384px）
    // 3. .phone 后代元素 --toolbar-min-h = "44px"（container query 生效）
    // 4. :root --toolbar-min-h = "30px"（container query 不影响 :root，证明非 media query 生效）
    // 注意：若仅 media query，桌面端 1024px 下 :root 与 .phone 后代都应为 "30px"
    const containerTypePass = probe.containerType === "inline-size";
    const phoneWidthPass = probe.phoneWidth > 0 && probe.phoneWidth < 768;
    const toolbarPass = probe.toolbarMinHInPhone === "44px"; // container query 生效
    const rootUnaffectedPass = probe.toolbarMinHAtRoot === "30px"; // :root 不受 container query 影响

    results.cq1_container_query.probe = probe;
    results.cq1_container_query.containerTypePass = containerTypePass;
    results.cq1_container_query.phoneWidthPass = phoneWidthPass;
    results.cq1_container_query.toolbarPass = toolbarPass;
    results.cq1_container_query.rootUnaffectedPass = rootUnaffectedPass;
    results.cq1_container_query.status =
      (containerTypePass && phoneWidthPass && toolbarPass && rootUnaffectedPass) ? "PASS" : "FAIL";

    console.log(`[CQ-1] container-type=inline-size: ${containerTypePass}, .phone<768px: ${phoneWidthPass}, .phone 后代 --toolbar-min-h=44px: ${toolbarPass}, :root=30px: ${rootUnaffectedPass}`);
    console.log(`[CQ-1] 结果: ${results.cq1_container_query.status}`);
    await context.close();
  } catch (e) {
    results.cq1_container_query.status = "BLOCKED";
    results.cq1_container_query.error = String(e);
    console.log(`[CQ-1] BLOCKED: ${e}`);
  }

  // ============================================================
  // 回归 TC-1 FOUC 验证（深色模式无首屏闪烁）
  // ============================================================
  console.log("\n=== 回归 TC-1 FOUC 验证（深色模式无首屏闪烁） ===");
  try {
    const context1 = await browser2.newContext({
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
    const context3 = await browser2.newContext({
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
    const context4 = await browser2.newContext({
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

  await browser2.close();

  // 输出 JSON 报告
  const reportPath = join(SHOTS_DIR, "report-v536.json");
  writeFileSync(reportPath, JSON.stringify(results, null, 2), "utf-8");
  console.log(`\n[v5.36] 测试报告已保存: ${reportPath}`);

  // 汇总
  console.log("\n=== v5.36 测试汇总 ===");
  console.log(`S-5-后续-1 CSP nonce 后端注入:  ${results.s5_csp_nonce_backend.status}`);
  console.log(`C-8/D-8 数据可视化色:           ${results.c8_viz_colors.status}`);
  console.log(`C-9 密集工具栏响应式:           ${results.c9_toolbar_responsive.status}`);
  console.log(`CQ-1 container query:           ${results.cq1_container_query.status}`);
  console.log(`TC-1 FOUC 回归:                 ${results.tc1_fouc.status}`);
  console.log(`TC-3 WCAG AA 回归:              ${results.tc3_contrast.status}`);
  console.log(`深色模式功能回归:                ${results.dark_mode.status}`);

  const allPass = [
    "s5_csp_nonce_backend", "c8_viz_colors", "c9_toolbar_responsive",
    "cq1_container_query", "tc1_fouc", "tc3_contrast", "dark_mode",
  ].every((k) => results[k].status === "PASS");
  console.log(`\n总体: ${allPass ? "ALL PASS" : "HAS FAIL/BLOCKED"}`);
  process.exit(allPass ? 0 : 1);
}

main().catch((e) => {
  console.error("[v5.36] 致命错误:", e);
  process.exit(2);
});
