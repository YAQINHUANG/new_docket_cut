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
cleanup() {
  if [ -f "$BACKUP_FILE" ]; then
    cp "$BACKUP_FILE" "$HELPERS_FILE"
    rm -f "$BACKUP_FILE"
  fi
}
trap cleanup EXIT INT TERM HUP

# 步骤 1：备份原始文件
cp "$HELPERS_FILE" "$BACKUP_FILE"
echo "[1/4] Backed up $HELPERS_FILE"

# 步骤 2：删除 //go:build test 行（第一行），制造 test helpers 泄漏
# 使用 tail -n +2 跳过第一行（//go:build test）
tail -n +2 "$BACKUP_FILE" > "$HELPERS_FILE"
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
