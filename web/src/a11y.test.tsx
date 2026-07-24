import { describe, it, expect, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, cleanup } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";

// v5.33 无障碍测试：A11Y-TC-1 ~ A11Y-TC-4
// 注：app.css 结构断言用 fs 直接读取（Vitest stub CSS 模块）
const __dirname = dirname(fileURLToPath(import.meta.url));
const appCss = readFileSync(join(__dirname, "app.css"), "utf-8");

/** 审计容器内所有按钮的可访问名（aria-label / aria-labelledby / 文本内容） */
function unnamedButtons(container: HTMLElement): HTMLElement[] {
  return Array.from(container.querySelectorAll("button")).filter((b) => {
    if (b.hasAttribute("aria-label") && b.getAttribute("aria-label")!.trim()) return false;
    if (b.hasAttribute("aria-labelledby")) return false;
    return (b.textContent || "").trim() === "";
  });
}

describe("无障碍增强", () => {
  beforeEach(() => {
    localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });
  afterEach(() => cleanup());

  it("A11Y-TC-2: app.css 全局按钮触摸命中区基线 ≥44pt", () => {
    // 全局规则确保未显式覆盖尺寸的按钮达标
    expect(appCss).toMatch(/button\s*\{[^}]*min-height:\s*44px[^}]*min-width:\s*44px/);
  });

  it("A11Y-TC-4: app.css 定义 :focus-visible 焦点可见样式", () => {
    expect(appCss).toContain(":focus-visible");
  });

  it("A11Y-TC-1 + DM-8: SettingsPanel 主题切换三态按钮均有可访问名且 ≥44pt", async () => {
    const { SettingsPanel } = await import("./SettingsPanel");
    const { container } = render(<SettingsPanel />);
    // 三态切换按钮：深色 / 浅色 / 跟随系统
    const labels = ["深色", "浅色", "跟随系统"];
    for (const label of labels) {
      const btn = screen.getByRole("button", { name: new RegExp(label) });
      expect(btn).toBeTruthy();
      // 触摸命中区 ≥44pt（内联样式或全局规则）
      const minH = btn.style.minHeight;
      const minW = btn.style.minWidth;
      // 若显式设置则断言 ≥44；未设置则由全局 button 规则保证
      if (minH) expect(parseInt(minH, 10)).toBeGreaterThanOrEqual(44);
      if (minW) expect(parseInt(minW, 10)).toBeGreaterThanOrEqual(44);
    }
    // 无「空可访问名」按钮
    expect(unnamedButtons(container)).toHaveLength(0);
  });

  it("DM-8: 点击「浅色」按钮立即切换主题并持久化", async () => {
    const { SettingsPanel } = await import("./SettingsPanel");
    render(<SettingsPanel />);
    fireEvent.click(screen.getByRole("button", { name: /浅色/ }));
    expect(document.documentElement.dataset.theme).toBe("light");
    expect(localStorage.getItem("theme")).toBe("light");
  });

  it("DM-8: 点击「跟随系统」清除显式偏好", async () => {
    const { SettingsPanel } = await import("./SettingsPanel");
    // 预置显式偏好
    localStorage.setItem("theme", "light");
    document.documentElement.dataset.theme = "light";
    render(<SettingsPanel />);
    fireEvent.click(screen.getByRole("button", { name: /跟随系统/ }));
    expect(localStorage.getItem("theme")).toBeNull();
  });

  it("A11Y-TC-3: 主题切换按钮未被设为 tabindex=-1（Tab 可达）", async () => {
    const { SettingsPanel } = await import("./SettingsPanel");
    const { container } = render(<SettingsPanel />);
    const tabblocked = Array.from(container.querySelectorAll('[tabindex="-1"]'));
    // 主题切换相关按钮不应被排除出 Tab 序列
    expect(tabblocked.filter((el) => el.tagName === "BUTTON")).toHaveLength(0);
  });
});
