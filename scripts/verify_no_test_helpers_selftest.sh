#!/usr/bin/env bash
# v5.25 P2-TC-COV-18: verify_no_test_helpers_in_prod.sh 脚本自测试
#
# 验证 verify_no_test_helpers_in_prod.sh 在删除 //go:build test tag 后正确 exit 1，
# 即脚本能检测到 test helpers 泄漏到生产二进制。
#
# 用法：
#   bash scripts/verify_no_test_helpers_selftest.sh
#
# 期望退出码：
#   0 = 自测试通过（脚本在泄漏时 exit 1，恢复后 exit 0）
#   1 = 自测试失败（脚本未检测到泄漏，或恢复失败）
#
# 安全机制：
#   - 使用 trap 在 EXIT/INT/TERM/HUP 时恢复原始文件
#   - 恢复后重新运行验证脚本确认 exit 0（源码已恢复）
#   - 备份文件在脚本退出时清理

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

HELPERS_FILE="internal/store/store_test_helpers.go"
BACKUP_FILE="$(mktemp)"
VERIFY_SCRIPT="scripts/verify_no_test_helpers_in_prod.sh"

# 清理函数：恢复原始文件 + 清理备份
# v5.26 P2-CORR-NEW-2: 新增 cp 返回值检测——旧实现 cp 失败时静默继续，
# 若 HELPERS_FILE 在泄漏状态下被篡改且备份恢复失败，脚本会以"泄漏文件已恢复"的假象退出，
# 实际 store_test_helpers.go 仍处于泄漏状态。新实现检测 cp 失败并打印诊断信息。
# v5.26 P2-V26-SEC-1 修复（安全维度对抗审核发现）:
#   首版修复有回归——rm -f 在 if 块之外，cp 失败时备份仍被删除，比 v5.25 更差
#   （v5.25 cp 失败时 set -e 触发退出，rm 未执行，备份保留）。
#   修复：将 rm 移入 cp 成功分支，cp 失败时保留备份供手动恢复。
cleanup() {
  if [ -f "$BACKUP_FILE" ]; then
    if cp "$BACKUP_FILE" "$HELPERS_FILE"; then
      rm -f "$BACKUP_FILE"
    else
      echo "cp failed: cannot restore $HELPERS_FILE from backup $BACKUP_FILE" >&2
      echo "Backup preserved at: $BACKUP_FILE for manual recovery" >&2
      # 注意：不在此处递归调用 cleanup 以避免无限递归；仅保留备份供手动恢复，
      # 调用方（trap 或 step 1）负责后续 exit 1。
    fi
  fi
}
trap cleanup EXIT INT TERM HUP

# 步骤 1：备份原始文件
# v5.26 P2-CORR-NEW-2 + P1-V26-TC-1 修复（测试覆盖维度对抗审核发现）:
#   首版修复调用 cleanup，但 cleanup 会用空/部分备份覆盖原始 HELPERS_FILE——
#   step 1 备份失败时原始文件尚未被修改，无需恢复，直接清理空备份文件 + exit 1 即可。
#   修复：改为 `rm -f "$BACKUP_FILE"; exit 1`（不调 cleanup，避免空备份覆写原始文件）。
cp "$HELPERS_FILE" "$BACKUP_FILE" || { echo "cp failed: cannot create backup of $HELPERS_FILE"; rm -f "$BACKUP_FILE"; exit 1; }
echo "[1/4] Backed up $HELPERS_FILE"

# 步骤 2：删除 //go:build test 行，制造 test helpers 泄漏
# v5.26 P2-CORR-v5.25-2 + P2-CORR-NEW-1: 改为 sed 精确删除——旧实现 `tail -n +2`
# 假设第一行就是 //go:build test tag，若文件首行是空行或版权注释，tail 会误删非目标行，
# 导致泄漏检测假阳性/假阴性。新实现用 sed 精确匹配 `^//go:build test$` 整行删除，
# 无论该行在文件什么位置都能正确删除，且不会误删其他行。
sed '/^\/\/go:build test$/d' "$BACKUP_FILE" > "$HELPERS_FILE"
echo "[2/4] Removed //go:build test tag from $HELPERS_FILE (simulating leak)"

# 步骤 3：运行验证脚本，期望 exit 1（检测到泄漏）
echo "[3/4] Running verify_no_test_helpers_in_prod.sh (expect exit 1)..."
set +e
bash "$VERIFY_SCRIPT" > /dev/null 2>&1
EXIT_CODE=$?
set -e

if [ "$EXIT_CODE" -ne 1 ]; then
  echo "FAIL: verify script should exit 1 when test helpers leak, got exit $EXIT_CODE"
  exit 1
fi
echo "  OK: verify script correctly detected leak (exit 1)"

# 步骤 4：恢复原始文件并验证 exit 0
cleanup
echo "[4/4] Restored original file, running verify again (expect exit 0)..."
set +e
bash "$VERIFY_SCRIPT" > /dev/null 2>&1
EXIT_CODE=$?
set -e

if [ "$EXIT_CODE" -ne 0 ]; then
  echo "FAIL: verify script should exit 0 after restoration, got exit $EXIT_CODE"
  echo "  Check $HELPERS_FILE is correctly restored."
  exit 1
fi
echo "  OK: verify script passed after restoration (exit 0)"

echo ""
echo "OK: self-test passed — verify_no_test_helpers_in_prod.sh correctly detects leaks"
exit 0
