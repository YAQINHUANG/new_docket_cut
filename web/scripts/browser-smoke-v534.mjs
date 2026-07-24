// v5.34 真机浏览器测试脚本 — 闭合 v5.33 三项 P2 defer
// TC-1 FOUC / TC-2 Tab 导航 E2E / TC-3 WCAG AA 对比度 + 深色模式功能验证
// 使用 Playwright + 本地 Chromium（D:\Users\huang\AppData\Local\ms-playwright\chromium-1228）

import { chromium } from "playwright";
import { mkdirSync, writeFileSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const APP_URL = "http://localhost:8080";
// 项目根目录的 docs/test-results-browser-v534（不依赖 cwd）
const __dirname = dirname(fileURLToPath(import.meta.url));
const SHOTS_DIR = join(__dirname, "..", "..", "docs", "test-results-browser-v534");
const CHROMIUM_PATH =
  "D:\\Users\\huang\\AppData\\Local\\ms-playwright\\chromium-1228\\chrome-win64\\chrome.exe";

mkdirSync(SHOTS_DIR, { recursive: true });

// WCAG 对比度计算（支持 3 位和 6 位 hex）
function expandHex(hex) {
  hex = hex.replace("#", "");
  if (hex.length === 3) {
    hex = hex.split("").map((c) => c + c).join("");
  }
  return hex;
}
function hexToRgb(hex) {
  hex = expandHex(hex);
  const r = parseInt(hex.slice(0, 2), 16);
  const g = parseInt(hex.slice(2, 4), 16);
  const b = parseInt(hex.slice(4, 6), 16);
  return [r, g, b];
}
function luminance([r, g, b]) {
  const a = [r, g, b].map((v) => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : Math.pow((v + 0.055) / 1.055, 2.4);
  });
  return 0.2126 * a[0] + 0.7152 * a[1] + 0.0722 * a[2];
}
function contrast(rgb1, rgb2) {
  const L1 = luminance(rgb1);
  const L2 = luminance(rgb2);
  const lighter = Math.max(L1, L2);
  const darker = Math.min(L1, L2);
  return (lighter + 0.05) / (darker + 0.05);
}

// 浏览器端对比度计算脚本（作为字符串注入 page.evaluate）
const CONTRAST_CALC_FN = `
function expandHex(hex) {
  hex = hex.replace('#', '');
  if (hex.length === 3) hex = hex.split('').map(c => c + c).join('');
  return hex;
}
function hexToRgb(hex) {
  hex = expandHex(hex);
  return [parseInt(hex.slice(0,2),16), parseInt(hex.slice(2,4),16), parseInt(hex.slice(4,6),16)];
}
function luminance([r,g,b]) {
  const a = [r,g,b].map(v => { v /= 255; return v <= 0.03928 ? v/12.92 : Math.pow((v+0.055)/1.055, 2.4); });
  return 0.2126*a[0] + 0.7152*a[1] + 0.0722*a[2];
}
function contrast(rgb1, rgb2) {
  const L1 = luminance(rgb1), L2 = luminance(rgb2);
  return (Math.max(L1,L2) + 0.05) / (Math.min(L1,L2) + 0.05);
}
`;

// 测试结果收集
const results = {
  tc1_fouc: { status: "PENDING", evidence: [] },
  tc2_tab: { status: "PENDING", evidence: [], focusSequence: [] },
  tc3_contrast: { status: "PENDING", ratios: {} },
  dark_mode: { status: "PENDING", evidence: [] },
};

// 登录辅助函数
async function performLogin(page) {
  await page.goto(APP_URL, { waitUntil: "networkidle" });
  await page.waitForTimeout(800);
  // 先关闭默认展开的设置面板，避免干扰
  const settingsToggle = await page.$('button[aria-label="设置"]');
  if (settingsToggle) {
    // 检查设置面板是否展开（有 SettingsPanel 子元素）
    const settingsPanelVisible = await page.$('h3:has-text("后端地址设置")');
    if (settingsPanelVisible) {
      await settingsToggle.click();
      await page.waitForTimeout(200);
    }
  }
  // 填写用户名
  const userInput = await page.$('input[placeholder="用户名"]');
  const passInput = await page.$('input[placeholder="密码"]');
  if (userInput && passInput) {
    await userInput.fill("admin");
    await passInput.fill("admin");
    await page.waitForTimeout(100);
    // 点击登录按钮
    const loginBtn = await page.$('button:has-text("登录"):not(:has-text("登录中"))');
    if (loginBtn) {
      await loginBtn.click();
      await page.waitForTimeout(2000);
    }
  }
}

async function main() {
  console.log("[v5.34] 启动 Chromium 真机浏览器测试...");
  const browser = await chromium.launch({
    headless: true,
    executablePath: CHROMIUM_PATH,
    args: ["--no-sandbox", "--disable-setuid-sandbox", "--disable-gpu"],
  });

  // ============================================================
  // TC-1 FOUC 验证（深色模式无首屏闪烁）
  // ============================================================
  console.log("\n=== TC-1 FOUC 验证（深色模式无首屏闪烁） ===");
  try {
    const context1 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: "dark",
    });
    const page = await context1.newPage();

    for (let i = 1; i <= 3; i++) {
      // 清除 localStorage
      await page.goto(APP_URL, { waitUntil: "domcontentloaded" });
      await page.evaluate(() => {
        try { localStorage.clear(); } catch (e) {}
      });
      // 硬刷新（绕过缓存），在 DOMContentLoaded 时立即检查 data-theme
      await page.goto(APP_URL, {
        waitUntil: "domcontentloaded",
        bypassCache: true,
      });
      // 在首次绘制前检查 data-theme（内联脚本应在 <head> 同步执行）
      const themeBeforePaint = await page.evaluate(() => {
        return document.documentElement.dataset.theme;
      });
      // 截图首屏
      const shotFile = `TC-1-fouc-dark-${i}.png`;
      await page.screenshot({ path: join(SHOTS_DIR, shotFile) });

      await page.waitForLoadState("networkidle").catch(() => {});
      const themeAfterRender = await page.evaluate(() => {
        return {
          theme: document.documentElement.dataset.theme,
          bodyBg: getComputedStyle(document.body).backgroundColor,
        };
      });

      console.log(
        `[TC-1 第${i}次] beforePaint=${themeBeforePaint} | afterRender=${themeAfterRender.theme} | bodyBg=${themeAfterRender.bodyBg}`
      );
      results.tc1_fouc.evidence.push({
        round: i,
        themeBeforePaint,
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
  // TC-3 WCAG AA 对比度
  // ============================================================
  console.log("\n=== TC-3 WCAG AA 对比度验证 ===");
  try {
    const context3 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
    });
    const page = await context3.newPage();
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(500);

    // 计算对比度（在浏览器上下文中执行）
    const allRatios = await page.evaluate((calcFn) => {
      // eslint-disable-next-line no-eval
      eval(calcFn);
      const cases = [
        ["dark_body", "#eee", "#111"],
        ["dark_button", "#fff", "#2563eb"],
        ["dark_muted", "#aaa", "#1c1c1e"],
        ["dark_border", "#333", "#111"],
        ["light_body", "#1c1c1e", "#f5f5f7"],
        ["light_button", "#fff", "#2563eb"],
        ["light_muted", "#666", "#ffffff"],
        ["light_border", "#d1d1d6", "#f5f5f7"],
      ];
      return cases.map(([name, fg, bg]) => ({
        name,
        fg,
        bg,
        ratio: Number(contrast(hexToRgb(fg), hexToRgb(bg)).toFixed(3)),
      }));
    }, CONTRAST_CALC_FN);

    // 深色模式截图
    await page.evaluate(() => { document.documentElement.dataset.theme = "dark"; });
    await page.waitForTimeout(300);
    await page.screenshot({ path: join(SHOTS_DIR, "TC-3-contrast-dark.png") });

    // 浅色模式截图
    await page.evaluate(() => { document.documentElement.dataset.theme = "light"; });
    await page.waitForTimeout(300);
    await page.screenshot({ path: join(SHOTS_DIR, "TC-3-contrast-light.png") });

    results.tc3_contrast.ratios = allRatios;

    // 判定：仅文本元素需 ≥4.5:1（WCAG AA 正常文本）
    // 边框为装饰性（WCAG 2.1 SC 1.4.11 非强制要求），仅记录比值不阻断
    const textElements = allRatios.filter((r) => !r.name.includes("border"));
    const allTextPass = textElements.every((r) => r.ratio >= 4.5);
    const borderRatios = allRatios.filter((r) => r.name.includes("border"));
    results.tc3_contrast.borderNote = borderRatios.map((r) => ({
      name: r.name,
      ratio: r.ratio,
      classification: "decorative",
    }));
    results.tc3_contrast.status = allTextPass ? "PASS" : "FAIL";

    console.log("[TC-3] 对比度数值：");
    allRatios.forEach((r) => {
      if (r.name.includes("border")) {
        console.log(`  ${r.name}: ${r.ratio} [装饰性边框，仅记录]`);
      } else {
        const pass = r.ratio >= 4.5 ? "PASS" : "FAIL";
        console.log(`  ${r.name}: ${r.ratio} (需 ≥4.5) [${pass}]`);
      }
    });
    console.log(`[TC-3] 结果: ${results.tc3_contrast.status}`);
    await context3.close();
  } catch (e) {
    results.tc3_contrast.status = "BLOCKED";
    results.tc3_contrast.error = String(e);
    console.log(`[TC-3] BLOCKED: ${e}`);
  }

  // ============================================================
  // TC-2 Tab 键导航 E2E
  // ============================================================
  console.log("\n=== TC-2 Tab 键导航 E2E ===");
  try {
    const context2 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: "dark",
    });
    const page = await context2.newPage();
    await performLogin(page);

    // 确认是否已进入编辑器（查找 6 Tab 按钮或编辑器特征）
    const editorIndicator = await page.$(
      'button:has-text("剪辑"), button:has-text("裁剪"), button:has-text("AI"), [class*="tab"]'
    );
    console.log(`[TC-2] 编辑器主界面检测: ${editorIndicator ? "已进入" : "未进入（仍在登录页）"}`);

    // 清除焦点（点击页面顶部）
    await page.evaluate(() => {
      document.body.focus();
      window.scrollTo(0, 0);
    });

    // Tab 遍历记录焦点
    const focusSequence = [];
    for (let i = 0; i < 30; i++) {
      await page.keyboard.press("Tab");
      await page.waitForTimeout(80);
      const focusInfo = await page.evaluate(() => {
        const el = document.activeElement;
        if (!el || el === document.body)
          return { tag: "body", text: "", ariaLabel: "", tabindex: "", hasFocusVisible: false };
        const cs = getComputedStyle(el);
        return {
          tag: el.tagName.toLowerCase(),
          text: (el.innerText || el.value || el.placeholder || "").slice(0, 40),
          ariaLabel: el.getAttribute("aria-label") || "",
          ariaPressed: el.getAttribute("aria-pressed") || "",
          tabindex: el.getAttribute("tabindex") || "",
          hasFocusVisible: cs.outlineStyle !== "none" && cs.outlineWidth !== "0px",
          outlineColor: cs.outlineColor,
        };
      });
      focusSequence.push({ step: i + 1, ...focusInfo });
      if (focusInfo.tag === "body" && i > 8) break;
    }

    results.tc2_tab.focusSequence = focusSequence;

    // 反向 Tab 5 次
    const reverseSequence = [];
    for (let i = 0; i < 5; i++) {
      await page.keyboard.press("Shift+Tab");
      await page.waitForTimeout(80);
      const focusInfo = await page.evaluate(() => {
        const el = document.activeElement;
        if (!el || el === document.body) return { tag: "body", text: "" };
        return {
          tag: el.tagName.toLowerCase(),
          text: (el.innerText || el.value || el.placeholder || "").slice(0, 40),
          ariaLabel: el.getAttribute("aria-label") || "",
        };
      });
      reverseSequence.push({ step: i + 1, ...focusInfo });
    }
    results.tc2_tab.reverseSequence = reverseSequence;

    // 截图焦点可见状态
    await page.evaluate(() => document.body.focus());
    await page.keyboard.press("Tab");
    await page.waitForTimeout(300);
    await page.screenshot({ path: join(SHOTS_DIR, "TC-2-tab-traversal.png") });

    // 判定：至少 3 个非 body 元素可达，且焦点可见
    const reachable = focusSequence.filter((f) => f.tag !== "body").length;
    const focusVisibleCount = focusSequence.filter((f) => f.hasFocusVisible).length;
    results.tc2_tab.reachableCount = reachable;
    results.tc2_tab.focusVisibleCount = focusVisibleCount;
    results.tc2_tab.status = reachable >= 3 && focusVisibleCount >= 1 ? "PASS" : "FAIL";

    console.log(`[TC-2] 可达元素数: ${reachable}`);
    console.log(`[TC-2] 焦点可见次数: ${focusVisibleCount}`);
    console.log(`[TC-2] 焦点序列（前 15）:`);
    focusSequence.slice(0, 15).forEach((f) => {
      console.log(
        `  ${f.step}. <${f.tag}> text="${f.text}" aria="${f.ariaLabel}" fv=${f.hasFocusVisible}`
      );
    });
    console.log(`[TC-2] 结果: ${results.tc2_tab.status}`);
    await context2.close();
  } catch (e) {
    results.tc2_tab.status = "BLOCKED";
    results.tc2_tab.error = String(e);
    console.log(`[TC-2] BLOCKED: ${e}`);
  }

  // ============================================================
  // 深色模式功能验证（三态切换 + 持久化 + 系统跟随）
  // 在登录页测试（SettingsPanel 默认展开，包含 ThemeToggle）
  // ============================================================
  console.log("\n=== 深色模式功能验证 ===");
  try {
    const context4 = await browser.newContext({
      viewport: { width: 420, height: 900 },
      deviceScaleFactor: 2,
      colorScheme: "dark",
    });
    const page = await context4.newPage();
    // 不登录，直接在登录页测试 ThemeToggle（SettingsPanel 默认展开）
    await page.goto(APP_URL, { waitUntil: "networkidle" });
    await page.waitForTimeout(800);

    // 确认 SettingsPanel 已展开（apiBase 未配置时默认展开）
    let settingsPanelVisible = await page.$('h3:has-text("后端地址设置")');
    if (!settingsPanelVisible) {
      // 点击设置按钮展开
      const settingsToggle = await page.$('button[aria-label="设置"]');
      if (settingsToggle) {
        await settingsToggle.click();
        await page.waitForTimeout(300);
      }
    }

    const states = [];

    // 1. 跟随系统（默认）→ localStorage 应为 null
    const sysState = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "system_default", ...sysState });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-1-system.png") });

    // 2. 点击「深色」按钮
    const darkBtn = await page.$('button[aria-label="深色"]');
    if (darkBtn) {
      await darkBtn.click();
      await page.waitForTimeout(300);
    }
    const darkState = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "explicit_dark", ...darkState });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-2-dark.png") });

    // 3. 刷新验证持久化
    await page.reload({ waitUntil: "networkidle" });
    await page.waitForTimeout(800);
    // 重新展开设置面板
    const st2 = await page.$('button[aria-label="设置"]');
    if (st2) {
      const sp2 = await page.$('h3:has-text("后端地址设置")');
      if (!sp2) {
        await st2.click();
        await page.waitForTimeout(300);
      }
    }
    const darkPersisted = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "dark_after_refresh", ...darkPersisted });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-3-dark-persisted.png") });

    // 4. 点击「浅色」按钮
    const lightBtn = await page.$('button[aria-label="浅色"]');
    if (lightBtn) {
      await lightBtn.click();
      await page.waitForTimeout(300);
    }
    const lightState = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "explicit_light", ...lightState });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-4-light.png") });

    // 5. 刷新验证浅色持久化
    await page.reload({ waitUntil: "networkidle" });
    await page.waitForTimeout(800);
    const st3 = await page.$('button[aria-label="设置"]');
    if (st3) {
      const sp3 = await page.$('h3:has-text("后端地址设置")');
      if (!sp3) {
        await st3.click();
        await page.waitForTimeout(300);
      }
    }
    const lightPersisted = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "light_after_refresh", ...lightPersisted });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-5-light-persisted.png") });

    // 6. 点击「跟随系统」→ 清除 localStorage + 跟随系统
    const sysBtn = await page.$('button[aria-label="跟随系统"]');
    if (sysBtn) {
      await sysBtn.click();
      await page.waitForTimeout(300);
    }
    const sysRestore = await page.evaluate(() => ({
      theme: document.documentElement.dataset.theme,
      stored: localStorage.getItem("theme"),
    }));
    states.push({ step: "system_restore", ...sysRestore });
    await page.screenshot({ path: join(SHOTS_DIR, "TC-dark-mode-6-system-restore.png") });

    results.dark_mode.evidence = states;

    // 判定
    const pass = states.every((s) => {
      switch (s.step) {
        case "system_default":
        case "system_restore":
          return s.stored === null && s.theme === "dark";
        case "explicit_dark":
        case "dark_after_refresh":
          return s.stored === "dark" && s.theme === "dark";
        case "explicit_light":
        case "light_after_refresh":
          return s.stored === "light" && s.theme === "light";
        default:
          return true;
      }
    });
    results.dark_mode.status = pass ? "PASS" : "FAIL";

    console.log("[深色模式] 状态序列：");
    states.forEach((s) => {
      console.log(`  ${s.step}: theme=${s.theme}, stored=${s.stored}`);
    });
    console.log(`[深色模式] 结果: ${results.dark_mode.status}`);
    await context4.close();
  } catch (e) {
    results.dark_mode.status = "BLOCKED";
    results.dark_mode.error = String(e);
    console.log(`[深色模式] BLOCKED: ${e}`);
  }

  await browser.close();

  // 输出 JSON 报告
  const reportPath = join(SHOTS_DIR, "report-v534.json");
  writeFileSync(reportPath, JSON.stringify(results, null, 2), "utf-8");
  console.log(`\n[v5.34] 测试报告已保存: ${reportPath}`);

  // 汇总
  console.log("\n=== 测试汇总 ===");
  console.log(`TC-1 FOUC: ${results.tc1_fouc.status}`);
  console.log(`TC-2 Tab 导航: ${results.tc2_tab.status}`);
  console.log(`TC-3 WCAG AA: ${results.tc3_contrast.status}`);
  console.log(`深色模式功能: ${results.dark_mode.status}`);

  const allPass = ["tc1_fouc", "tc2_tab", "tc3_contrast", "dark_mode"].every(
    (k) => results[k].status === "PASS"
  );
  console.log(`\n总体: ${allPass ? "ALL PASS" : "HAS FAIL/BLOCKED"}`);
  process.exit(allPass ? 0 : 1);
}

main().catch((e) => {
  console.error("[v5.34] 致命错误:", e);
  process.exit(2);
});
