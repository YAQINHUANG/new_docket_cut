import { useCallback, useEffect, useState } from "react";

// v5.33 深色模式主题管理 hook
// localStorage "theme" 键：值 "light"/"dark" 表示显式偏好；缺省（null）= 跟随系统
// document.documentElement.dataset.theme 始终为生效主题（"light"/"dark"），供 CSS [data-theme] 选择器使用

export type Theme = "light" | "dark";
// 用户偏好：system = 跟随 prefers-color-scheme
export type ThemePref = "light" | "dark" | "system";

const THEME_KEY = "theme";
const DARK_QUERY = "(prefers-color-scheme: dark)";

/** 读取 localStorage 中的显式偏好（null 表示跟随系统） */
function readStoredPref(): Theme | null {
  try {
    const v = localStorage.getItem(THEME_KEY);
    return v === "light" || v === "dark" ? v : null;
  } catch {
    // localStorage 被禁用时静默降级为跟随系统
    return null;
  }
}

/** 将显式偏好映射为 ThemePref（null → "system"） */
function storedToPref(stored: Theme | null): ThemePref {
  return stored ?? "system";
}

/** 根据偏好与系统媒体查询计算生效主题 */
function resolveTheme(pref: ThemePref): Theme {
  if (pref === "system") {
    try {
      return window.matchMedia(DARK_QUERY).matches ? "dark" : "light";
    } catch {
      return "light"; // matchMedia 不可用时默认浅色
    }
  }
  return pref;
}

/** 将生效主题写入 document.documentElement.dataset.theme */
function applyTheme(theme: Theme): void {
  document.documentElement.dataset.theme = theme;
}

export interface UseThemeResult {
  /** 用户偏好（system | light | dark） */
  pref: ThemePref;
  /** 实际生效主题（light | dark） */
  theme: Theme;
  /** 设置偏好：写 localStorage + 同步 dataset；"system" 清除 localStorage */
  setPref: (p: ThemePref) => void;
}

export function useTheme(): UseThemeResult {
  // 初始偏好：从 localStorage 读取，缺省为 "system"
  const [pref, setPrefState] = useState<ThemePref>(() => storedToPref(readStoredPref()));
  // 初始生效主题：依据偏好与系统媒体计算
  const [theme, setTheme] = useState<Theme>(() => resolveTheme(storedToPref(readStoredPref())));

  // 首次挂载：同步 dataset.theme，确保 CSS [data-theme] 立即生效
  useEffect(() => {
    applyTheme(theme);
  }, [theme]);

  // 仅在 system 模式下监听系统主题变化（手动设置后不跟随）
  useEffect(() => {
    if (pref !== "system") return;
    let mq: MediaQueryList;
    try {
      mq = window.matchMedia(DARK_QUERY);
    } catch {
      return; // matchMedia 不可用，无法跟随
    }
    const handler = (e: MediaQueryListEvent) => {
      const next: Theme = e.matches ? "dark" : "light";
      setTheme(next);
      applyTheme(next);
    };
    // 优先使用现代 API，旧 Safari 降级 addListener
    if (typeof mq.addEventListener === "function") {
      mq.addEventListener("change", handler);
      return () => mq.removeEventListener("change", handler);
    }
    // @ts-expect-error 旧 API 兼容
    mq.addListener(handler);
    return () => {
      // @ts-expect-error 旧 API 兼容
      mq.removeListener(handler);
    };
  }, [pref]);

  const setPref = useCallback((p: ThemePref) => {
    setPrefState(p);
    // 持久化：system 清除键，light/dark 写入键
    try {
      if (p === "system") localStorage.removeItem(THEME_KEY);
      else localStorage.setItem(THEME_KEY, p);
    } catch {
      // localStorage 被禁用时静默降级（内存态仍生效）
    }
    // 立即计算并应用生效主题
    const next = resolveTheme(p);
    setTheme(next);
    applyTheme(next);
  }, []);

  return { pref, theme, setPref };
}
