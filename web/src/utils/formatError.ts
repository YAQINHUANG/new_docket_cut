/**
 * 统一错误提示格式化函数。
 *
 * 输出格式：[错误类型]：[简短描述 + 恢复建议]
 * 示例：`formatError("分割失败", "片段无法分割，请稍后重试或刷新页面。", e)`
 *       → "分割失败：片段无法分割，请稍后重试或刷新页面。"
 *
 * 在开发模式（import.meta.env.DEV）下，rawError 会被记录到 console.error，
 * 便于开发者调试；生产模式下 rawError 完全不暴露给用户。
 *
 * @param errorType 错误类型标签，如 "分割失败"、"导出失败"、"登录失败"
 * @param recoveryTip 包含原因与恢复建议的简短描述，如 "网络异常。建议：检查网络后重试。"
 * @param rawError 可选的原始错误对象，仅 DEV 模式记录到 console
 * @returns 已格式化的用户可见错误文案
 */
export function formatError(
  errorType: string,
  recoveryTip: string,
  rawError?: unknown,
): string {
  if (import.meta.env.DEV && rawError !== undefined && rawError !== null) {
    // 开发模式：记录完整技术细节到 console，便于调试
    console.error(`[DEV formatError] ${errorType}:`, rawError);
  }
  return `${errorType}：${recoveryTip}`;
}
