// v5.36 测试：闭合 v5.35 P2 defer 3 项 + container query 改进 + 文档说明
// TC-后续-1: canvas/CSS 颜色一致性（ACTION_COLORS 与 --color-viz-* 值一致）
// CQ-1: container query（.phone container-type + @container，保留 media query fallback）
// S-5-后续-1 nonce 注入测试在 Go 端（internal/api/csp_nonce_v536_test.go）
// 注：app.css 与 ActionSummaryPanel.tsx 双源校验脚本独立运行（npm run verify:viz-colors）

import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const __dirname = dirname(fileURLToPath(import.meta.url));
const appCss = readFileSync(join(__dirname, "app.css"), "utf-8");
const tsxSource = readFileSync(join(__dirname, "ActionSummaryPanel.tsx"), "utf-8");

// 提取 app.css 中所有 --color-viz-* 变量（键名 kebab-case → 值 hex）
function parseCssVizVars(css: string): Map<string, string> {
  const re = /--color-viz-([\w-]+)\s*:\s*(#[0-9a-fA-F]+)\s*;/g;
  const map = new Map<string, string>();
  let m: RegExpExecArray | null;
  while ((m = re.exec(css)) !== null) {
    map.set(m[1], m[2].toLowerCase());
  }
  return map;
}

// 提取 ActionSummaryPanel.tsx 中 ACTION_COLORS 常量
// 仅匹配行尾注释含 --color-viz- 的行（双源约束项）
// 返回 Map<tsKey, { value, cssName }>
function parseActionColors(src: string): Map<string, { value: string; cssName: string }> {
  const re = /(\w+)\s*:\s*"(#[0-9a-fA-F]+)"\s*,?\s*\/\/[^\n]*--color-viz-([\w-]+)/g;
  const map = new Map<string, { value: string; cssName: string }>();
  let m: RegExpExecArray | null;
  while ((m = re.exec(src)) !== null) {
    map.set(m[1], { value: m[2].toLowerCase(), cssName: m[3] });
  }
  return map;
}

describe("v5.36 TC-后续-1: canvas/CSS 颜色一致性", () => {
  const cssVars = parseCssVizVars(appCss);
  const actionColors = parseActionColors(tsxSource);

  it("TC-1-1: ACTION_COLORS.split 与 app.css --color-viz-split 值一致", () => {
    // 红绿灯示例：第一项 split 必须严格一致
    const tsSplit = actionColors.get("split");
    expect(tsSplit).toBeDefined();
    const cssSplit = cssVars.get("split");
    expect(cssSplit).toBeDefined();
    expect(tsSplit!.value).toBe(cssSplit!);
  });

  it("TC-1-2: 所有 ACTION_COLORS 键在 --color-viz-* 变量中均有对应定义", () => {
    // 双源约束：TS 中每个键都必须在 CSS 中有对应变量
    expect(actionColors.size).toBeGreaterThanOrEqual(11);
    const missing: string[] = [];
    for (const [tsKey, { cssName }] of actionColors) {
      if (!cssVars.has(cssName)) {
        missing.push(`${tsKey} → --color-viz-${cssName}`);
      }
    }
    expect(missing).toEqual([]);
  });

  it("TC-1-3: 所有 ACTION_COLORS 键的值与 --color-viz-* 对应变量值完全一致", () => {
    // 逐项断言值一致（canvas 颜色镜像 CSS 变量）
    const mismatches: string[] = [];
    for (const [tsKey, { value: tsValue, cssName }] of actionColors) {
      const cssValue = cssVars.get(cssName);
      if (cssValue !== tsValue) {
        mismatches.push(`${tsKey}: TS=${tsValue} ≠ CSS=${cssValue ?? "(missing)"}`);
      }
    }
    expect(mismatches).toEqual([]);
  });

  it("TC-1-4: --color-viz-* 操作类型色变量在 ACTION_COLORS 中均有对应键（排除非操作类型色）", () => {
    // 反向校验：操作类型色变量必须在 TS 中有对应键
    // 非操作类型色（状态色/模式色/fallback/timeline-bg/warning-text）不在 ACTION_COLORS 中是设计意图
    const nonActionVizVars = new Set([
      "fallback",
      "mode-scale",
      "mode-rotate",
      "status-ready",
      "status-missing",
      "status-failed",
      "status-pending",
      "timeline-bg",
      "warning-text",
    ]);
    const actionCssNames = new Set(Array.from(actionColors.values()).map((v) => v.cssName));
    const orphaned: string[] = [];
    for (const cssName of cssVars.keys()) {
      if (nonActionVizVars.has(cssName)) continue;
      if (!actionCssNames.has(cssName)) {
        orphaned.push(`--color-viz-${cssName}`);
      }
    }
    expect(orphaned).toEqual([]);
  });
});

describe("v5.36 CQ-1: container query（桌面端手机画框内部按容器宽度求值）", () => {
  it("CQ-1-1: app.css .phone 设置 container-type: inline-size", () => {
    // 容器查询必须声明容器：.phone 设置 container-type: inline-size
    // 匹配 .phone { ... container-type: inline-size; ... }
    const phoneBlockMatch = appCss.match(/\.phone\s*\{([^}]*)\}/);
    expect(phoneBlockMatch).not.toBeNull();
    expect(phoneBlockMatch![1]).toMatch(/container-type:\s*inline-size/);
  });

  it("CQ-1-2: @container (max-width: 768px) 覆盖 --toolbar-min-h 为 44px", () => {
    // container query 让桌面端 .phone 容器（宽度 ≤ 384px）内部按移动端规则渲染
    const containerMatch = appCss.match(/@container\s*\(\s*max-width:\s*768px\s*\)\s*\{([^}]*)\}/);
    expect(containerMatch).not.toBeNull();
    expect(containerMatch![1]).toMatch(/--toolbar-min-h:\s*44px/);
  });

  it("CQ-1-3: @container 内不使用 :root 作为选择器（container query 仅样式化容器后代）", () => {
    // CSS Containment Module Level 3 限制：container query 仅能样式化 query container 的后代元素。
    // :root（<html>）不是 .phone 的后代，container query 内 :root 选择器无效。
    // 应使用 * 通用选择器作用于 .phone 所有后代（子元素经继承获得变量值）。
    const containerMatch = appCss.match(/@container\s*\(\s*max-width:\s*768px\s*\)\s*\{([^}]*)\}/);
    expect(containerMatch).not.toBeNull();
    // 检测 :root 不作为选择器出现（:root 后跟 { 或 , 表示选择器用法）
    // 注释中提到 :root 不算选择器用法
    expect(containerMatch![1]).not.toMatch(/:root\s*[\{,]/);
    // 应使用 * 通用选择器
    expect(containerMatch![1]).toMatch(/\*\s*\{/);
  });

  it("CQ-1-4: 保留 @media (max-width: 768px) 作为旧 WebView fallback", () => {
    // 兼容性回退：不支持 CSS Containment Module Level 3 的旧环境仍能基于 viewport 切换
    const mediaMatch = appCss.match(/@media\s*\(\s*max-width:\s*768px\s*\)\s*\{([^}]*)\}/);
    expect(mediaMatch).not.toBeNull();
    expect(mediaMatch![1]).toMatch(/--toolbar-min-h:\s*44px/);
  });

  it("CQ-1-5: :root 默认 --toolbar-min-h 仍为 30px（桌面端密集布局未改变）", () => {
    // 回归保护：桌面端默认值不被 container query 影响
    const rootMatch = appCss.match(/:root\s*,\s*\[data-theme="dark"\]\s*\{([^}]*)\}/);
    expect(rootMatch).not.toBeNull();
    expect(rootMatch![1]).toMatch(/--toolbar-min-h:\s*30px/);
  });
});

describe("v5.36 P2-4: 断点 768px 选择 rationale 文档说明", () => {
  it("P2-4-1: app.css 注释含断点选择 rationale（与需求 F-15 一致）", () => {
    // 文档说明：768px 断点对应需求 F-15 手机竖屏视口
    // 在 @container 或 @media 规则附近的注释中应说明 rationale
    expect(appCss).toMatch(/F-15/);
    expect(appCss).toMatch(/断点/);
    expect(appCss).toMatch(/container.*query|容器.*查询/s);
  });

  it("P2-4-2: app.css 注释说明 container query 兼容性回退策略", () => {
    // 文档说明：旧 WebView 不支持 container-type 时退化到 media query
    expect(appCss).toMatch(/fallback|回退|退化/);
    expect(appCss).toMatch(/container-type/);
  });
});
