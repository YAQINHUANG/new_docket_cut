#!/usr/bin/env bash
# v5.24 P2-TC-COV-3: SEC-22-1 生产构建自动化验证
#
# 验证 `internal/store/store_test_helpers.go` 的 `//go:build test` tag 真实生效，
# 即不带 `-tags test` 的生产构建二进制中不含 `DBExecForTest` / `DBQueryRowForTest` 符号。
#
# 关联登记：docs/review-v5.23-adversarial-test-coverage.md P2-TC-COV-3
# 关联代码：internal/store/store_test_helpers.go:1 //go:build test
#
# 用法：
#   bash scripts/verify_no_test_helpers_in_prod.sh
#
# 期望退出码：
#   0 = 通过（生产二进制不含 test helpers）
#   1 = 失败（test helpers 泄漏到生产二进制）
#
# 运行环境：Go 1.17+（支持 //go:build 语法），需在仓库根目录运行。

set -euo pipefail

# 切换到仓库根（脚本位于 scripts/ 目录）
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/.." && pwd)"
cd "$REPO_ROOT"

# 临时输出文件
# v5.25 P2-CORR-2/P2-SHELL-1: mktemp -t 在 macOS/Linux 语义不同（macOS 视为模板前缀可能创建文件，
# Linux 视为完整路径模板）。改用 mktemp -d 创建临时目录 + 二进制文件，兼容 bash/dash/zsh。
TMP_DIR="$(mktemp -d)"
TMP_BIN="$TMP_DIR/videoeditor_prod"
# v5.25 P2-SHELL-1: trap 覆盖 EXIT + INT/TERM/HUP 信号，Ctrl+C 时也清理临时目录。
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM HUP

echo "[1/3] Building production binary (no -tags test)..."
if ! go build -o "$TMP_BIN" ./cmd/server; then
  echo "FAIL: go build ./cmd/server failed"
  exit 1
fi

echo "[2/3] Scanning binary for test helper symbols..."
LEAKS="$(go tool nm "$TMP_BIN" 2>/dev/null | grep -E 'DBExecForTest|DBQueryRowForTest' || true)"

echo "[3/3] Verifying..."
if [ -n "$LEAKS" ]; then
  echo "FAIL: test helpers leaked into production binary:"
  echo "$LEAKS"
  echo ""
  echo "Possible causes:"
  echo "  1. //go:build test tag removed from internal/store/store_test_helpers.go"
  echo "  2. Test helpers re-introduced into internal/store/store.go (non-test file)"
  echo "  3. New test helper added without //go:build test tag"
  exit 1
fi

echo "OK: no test helpers (DBExecForTest/DBQueryRowForTest) in production binary"
exit 0
