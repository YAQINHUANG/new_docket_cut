import { describe, it, expect, beforeEach, afterEach, vi } from "vitest";
import { renderHook, act } from "@testing-library/react";
// app.css 以原始文本读取，用于断言 CSS 变量体系结构（DM-TC-4）
// 注：Vitest 默认 stub CSS 模块，?raw 导入不可靠，改用 fs 直接读取文件
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { dirname, join } from "node:path";
const __dirname = dirname(fileURLToPath(import.meta.url));
const appCss = readFileSync(join(__dirname, "app.css"), "utf-8");

// v5.33 深色模式测试：DM-TC-1 ~ DM-TC-5
// 契约：useTheme 返回 { pref, theme, setPref }
//   pref: "light" | "dark" | "system"（system = 跟随系统）
//   theme: "light" | "dark"（实际生效主题）
//   setPref(p): 写 localStorage + 设 document.documentElement.dataset.theme
// localStorage "theme" 键：值 "light"/"dark" 对应显式偏好；缺省（null）= system

// matchMedia 最小化 mock（jsdom 未实现），允许用例控制 matches 与触发 change
function installMatchMedia(initialDark: boolean) {
  const listeners: ((e: { matches: boolean }) => void)[] = [];
  const mq = {
    matches: initialDark,
    media: "(prefers-color-scheme: dark)",
    onchange: null as ((e: { matches: boolean }) => void) | null,
    addListener: () => {}, // 旧 API 兼容
    removeListener: () => {},
    addEventListener: (_t: string, cb: (e: { matches: boolean }) => void) => listeners.push(cb),
    removeEventListener: (_t: string, cb: (e: { matches: boolean }) => void) => {
      const i = listeners.indexOf(cb);
      if (i >= 0) listeners.splice(i, 1);
    },
    dispatchChange: (matches: boolean) => {
      mq.matches = matches;
      listeners.forEach((cb) => cb({ matches }));
    },
  };
  // @ts-expect-error 注入到 window 供被测代码使用
  window.matchMedia = (query: string) => (query.includes("dark") ? mq : { ...mq, matches: false });
  return mq;
}

describe("深色模式 useTheme", () => {
  let originalMatchMedia: typeof window.matchMedia;

  beforeEach(() => {
    originalMatchMedia = window.matchMedia;
    localStorage.clear();
    document.documentElement.removeAttribute("data-theme");
  });

  afterEach(() => {
    window.matchMedia = originalMatchMedia;
    vi.resetModules();
  });

  it("DM-TC-1: prefers-color-scheme: dark 且 localStorage 无值时默认启用深色模式", async () => {
    installMatchMedia(true); // 系统深色
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    expect(result.current.pref).toBe("system"); // 无显式偏好
    expect(result.current.theme).toBe("dark"); // 生效深色
    expect(document.documentElement.dataset.theme).toBe("dark");
  });

  it("DM-TC-2: 用户手动切换后持久化到 localStorage", async () => {
    installMatchMedia(true); // 系统深色
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    act(() => result.current.setPref("light"));
    expect(result.current.theme).toBe("light");
    expect(localStorage.getItem("theme")).toBe("light");
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("DM-TC-3: 刷新页面后从 localStorage 恢复用户偏好", async () => {
    localStorage.setItem("theme", "light");
    installMatchMedia(true); // 系统深色，但用户已显式选浅色
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    expect(result.current.pref).toBe("light");
    expect(result.current.theme).toBe("light");
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("DM-TC-4: CSS 变量在 [data-theme=dark] 与 [data-theme=light] 下分别定义不同值", () => {
    // 断言 app.css 同时定义两套主题，且核心变量 --color-bg 取值不同
    expect(appCss).toContain('[data-theme="dark"]');
    expect(appCss).toContain('[data-theme="light"]');
    // 提取两套主题下的 --color-bg 值并比较
    const darkMatch = appCss.match(/\[data-theme="dark"\][^{]*\{([^}]*)\}/);
    const lightMatch = appCss.match(/\[data-theme="light"\][^{]*\{([^}]*)\}/);
    expect(darkMatch).not.toBeNull();
    expect(lightMatch).not.toBeNull();
    const darkBg = darkMatch![1].match(/--color-bg:\s*([^;]+);/);
    const lightBg = lightMatch![1].match(/--color-bg:\s*([^;]+);/);
    expect(darkBg).not.toBeNull();
    expect(lightBg).not.toBeNull();
    expect(darkBg![1].trim()).not.toBe(lightBg![1].trim());
  });

  it("DM-TC-5a: system 模式下系统主题变化时跟随系统", async () => {
    const mq = installMatchMedia(false); // 系统浅色
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    expect(result.current.theme).toBe("light");
    // 系统切换到深色
    act(() => mq.dispatchChange(true));
    expect(result.current.theme).toBe("dark");
    expect(document.documentElement.dataset.theme).toBe("dark");
    // localStorage 仍为空（未显式设置）
    expect(localStorage.getItem("theme")).toBeNull();
  });

  it("DM-TC-5b: 显式偏好设置后不再跟随系统变化", async () => {
    const mq = installMatchMedia(false); // 系统浅色
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    act(() => result.current.setPref("light")); // 显式选浅色
    // 系统切换到深色，应不跟随
    act(() => mq.dispatchChange(true));
    expect(result.current.theme).toBe("light");
    expect(document.documentElement.dataset.theme).toBe("light");
  });

  it("DM-TC-5c: setPref('system') 清除 localStorage 并恢复跟随系统", async () => {
    installMatchMedia(true); // 系统深色（mq 不需引用，仅安装 mock）
    const { useTheme } = await import("./theme");
    const { result } = renderHook(() => useTheme());
    act(() => result.current.setPref("light")); // 先显式选浅色
    expect(localStorage.getItem("theme")).toBe("light");
    act(() => result.current.setPref("system")); // 恢复跟随系统
    expect(localStorage.getItem("theme")).toBeNull();
    expect(result.current.theme).toBe("dark"); // 系统为深色
  });
});
