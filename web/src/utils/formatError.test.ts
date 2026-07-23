import { describe, it, expect, vi, afterEach } from "vitest";
import { formatError } from "./formatError";

// formatError 工具函数单元测试
// 验证：统一错误提示格式 + DEV 守卫 + 边界场景
describe("formatError", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
  });

  it("基本格式：errorType + recoveryTip 用全角冒号拼接", () => {
    expect(formatError("分割失败", "稍后重试")).toBe("分割失败：稍后重试");
  });

  it("DEV 模式下 rawError 为 Error 对象时记录 console.error", () => {
    vi.stubEnv("DEV", true);
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    const err = new Error("test");
    formatError("X 失败", "建议", err);
    expect(spy).toHaveBeenCalledWith("[DEV formatError] X 失败:", err);
  });

  it("生产模式下 rawError 不为空时不记录 console.error", () => {
    vi.stubEnv("DEV", false);
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    formatError("X 失败", "建议", new Error("test"));
    expect(spy).not.toHaveBeenCalled();
  });

  it("rawError 为 undefined 时不记录 console.error", () => {
    vi.stubEnv("DEV", true);
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    formatError("X 失败", "建议");
    expect(spy).not.toHaveBeenCalled();
  });

  it("rawError 为 null 时不记录 console.error（边界场景）", () => {
    vi.stubEnv("DEV", true);
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    formatError("X 失败", "建议", null);
    expect(spy).not.toHaveBeenCalled();
  });

  it("空 errorType 时仍返回正确格式", () => {
    expect(formatError("", "建议")).toBe("：建议");
  });

  it("空 recoveryTip 时仍返回正确格式", () => {
    expect(formatError("X 失败", "")).toBe("X 失败：");
  });
});
