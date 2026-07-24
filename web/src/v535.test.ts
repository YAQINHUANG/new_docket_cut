// v5.35 测试：闭合 v5.33 四项「可接受现状」P2
// S-5 CSP nonce / C-8/D-8 数据可视化色变量化 / C-9 密集工具栏响应式
// 注：app.css 与 index.html 结构断言用 fs 直接读取（Vitest stub CSS 模块）
import { describe, it, expect } from "vitest";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

const __dirname = dirname(fileURLToPath(import.meta.url));
const appCss = readFileSync(join(__dirname, "app.css"), "utf-8");
const indexHtml = readFileSync(join(__dirname, "..", "index.html"), "utf-8");

describe("v5.35 S-5: CSP nonce 预防性支持", () => {
  it("S-5-TC-1: index.html 内联 script 标签均有 nonce 属性", () => {
    // 提取所有 <script>...</script> 标签（含自闭合与带体两种形式）
    const scriptTags = indexHtml.match(/<script\b[^>]*>/g) || [];
    expect(scriptTags.length).toBeGreaterThanOrEqual(2);
    // 每个内联 script（无 src 属性）必须有 nonce 属性
    const inlineScripts = scriptTags.filter((t) => !/\bsrc=/.test(t));
    expect(inlineScripts.length).toBeGreaterThanOrEqual(2);
    for (const tag of inlineScripts) {
      expect(tag).toMatch(/\bnonce\s*=/);
    }
  });
});

describe("v5.35 C-8/D-8: 数据可视化色变量化（跨主题一致）", () => {
  it("C-8-TC-1: app.css :root 定义数据可视化色 CSS 变量", () => {
    // 数据可视化色变量必须在 :root 定义（不在 dark/light 覆盖——设计意图：跨主题一致）
    const rootMatch = appCss.match(/:root\s*,\s*\[data-theme="dark"\]\s*\{([^}]*)\}/);
    expect(rootMatch).not.toBeNull();
    const rootBlock = rootMatch![1];
    // 至少定义操作类型色与状态色两组数据可视化变量
    expect(rootBlock).toMatch(/--color-viz-(split|delete|merge)/);
    expect(rootBlock).toMatch(/--color-viz-(status-ready|status-missing)/);
  });

  it("C-8-TC-2: 数据可视化色在 [data-theme=light] 下不被覆盖（跨主题一致）", () => {
    // 设计意图：数据可视化色在深色/浅色模式下使用相同值，确保数据可读性一致
    // 因此 [data-theme="light"] 块不应包含 --color-viz-* 变量
    const lightMatch = appCss.match(/\[data-theme="light"\]\s*\{([^}]*)\}/);
    expect(lightMatch).not.toBeNull();
    const lightBlock = lightMatch![1];
    expect(lightBlock).not.toMatch(/--color-viz-/);
  });

  it("C-8-TC-3: app.css 定义密集工具栏最小尺寸 CSS 变量", () => {
    // C-9 响应式：桌面端 30px / 移动端 44px
    expect(appCss).toMatch(/--toolbar-min-h:\s*30px/);
  });
});

describe("v5.35 C-9: 密集工具栏响应式", () => {
  it("C-9-TC-1: 移动端 media query (max-width: 768px) 设置工具栏最小尺寸 ≥44px", () => {
    // 断言存在移动端 media query，覆盖 --toolbar-min-h 为 44px
    const mobileMediaMatch = appCss.match(/@media\s*\(\s*max-width:\s*768px\s*\)\s*\{([^}]*)\}/);
    expect(mobileMediaMatch).not.toBeNull();
    const mobileBlock = mobileMediaMatch![1];
    expect(mobileBlock).toMatch(/--toolbar-min-h:\s*44px/);
  });

  it("C-9-TC-2: :root 默认 --toolbar-min-h 为 30px（桌面端密集布局）", () => {
    // 桌面端默认 30px（密集工具栏），移动端 media query 覆盖为 44px
    const rootMatch = appCss.match(/:root\s*,\s*\[data-theme="dark"\]\s*\{([^}]*)\}/);
    expect(rootMatch).not.toBeNull();
    expect(rootMatch![1]).toMatch(/--toolbar-min-h:\s*30px/);
  });
});
