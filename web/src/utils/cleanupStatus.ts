import type { CleanupDeleteResult } from "../api";

export function formatCleanupDelete(result: CleanupDeleteResult | undefined, subject: string, unit = "项"): string {
  const parts = [`${subject}已删除`];
  if (result?.cleanup_removed) parts.push(`已清理 ${result.cleanup_removed} ${unit}`);
  if (result?.cleanup_protected || result?.cleanup_status === "protected") parts.push("受保护文件已保留");
  if (result?.cleanup_pending || result?.cleanup_status === "pending") parts.push("仍有文件待恢复");
  return parts.join("，");
}
