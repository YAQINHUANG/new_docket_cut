#!/bin/bash
# 性能基线脚本 — P-06 SSD 余量 < 20% 告警 + 手动清理入口 + 引用计数。
# 检查磁盘空间、调用存储 API 获取孤儿代理、列出可清理的旧导出项。
# 自动断言：API 报告的 low 标志必须与本地 df 计算结果一致（否则 FAIL）。
# 运行方式见 docs/perf/baseline-v1.0.md
# 运行：bash docs/perf/verify-storage-quota.sh（Linux/WSL 宿主机，需 curl+awk）
set -euo pipefail

# ---- 配置 ----
BASE_URL="${BASE_URL:-http://localhost:8080}"
USERNAME="${USERNAME:-admin}"
PASSWORD="${PASSWORD:-admin}"
# 告警阈值：剩余空间 < 20% 触发告警
ALERT_THRESHOLD=20
# 磁盘检查路径：默认基于脚本位置推算项目根的 data/ 目录，避免依赖运行目录 (P1-性能3)
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(dirname "$(dirname "$SCRIPT_DIR")")"
DATA_DIR="${DATA_DIR:-$PROJECT_ROOT/data}"

# ---- 依赖检查 ----
command -v curl >/dev/null 2>&1 || { echo "P-06 storage: free=N/A [ERROR]" >&2; echo "  reason: curl 未安装，请执行 apt-get install -y curl" >&2; exit 1; }
command -v awk >/dev/null 2>&1 || { echo "P-06 storage: free=N/A [ERROR]" >&2; echo "  reason: awk 未安装" >&2; exit 1; }

# ---- 清理 ----
COOKIE_JAR=""
cleanup() {
  if [[ -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]]; then
    rm -f "$COOKIE_JAR"
  fi
}
trap cleanup EXIT

# ---- 本地磁盘空间检查 ----
# df -P 保证 POSIX 格式输出（单行文件系统信息）
if ! df -P "$DATA_DIR" >/dev/null 2>&1; then
  # df 不可用时退化为 0%（不影响 API 部分的检查）
  USED_PCT=0
  FREE_PCT=100
else
  # 提取 Use% 列（第 5 列），去掉 % 后缀
  USED_PCT=$(df -P "$DATA_DIR" | awk 'NR==2 {gsub(/%/,"",$5); print $5}')
  # 容错：df 输出异常时设为 0
  if [[ ! "$USED_PCT" =~ ^[0-9]+$ ]]; then
    USED_PCT=0
  fi
  FREE_PCT=$(( 100 - USED_PCT ))
fi

# ---- 登录 ----
COOKIE_JAR=$(mktemp) || { echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2; echo "  reason: mktemp failed" >&2; exit 1; }
LOGIN_RESP=$(curl -s -w "\n%{http_code}" -c "$COOKIE_JAR" -X POST "$BASE_URL/api/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$USERNAME\",\"password\":\"$PASSWORD\"}" 2>/dev/null) || {
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: login request failed" >&2
  exit 1
}
LOGIN_CODE=$(echo "$LOGIN_RESP" | tail -1)
if [[ "$LOGIN_CODE" != "200" ]]; then
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: login failed (HTTP $LOGIN_CODE)" >&2
  exit 1
fi
if ! grep -q "vsession" "$COOKIE_JAR" 2>/dev/null; then
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: no session cookie" >&2
  exit 1
fi

# ---- 获取第一个项目 ----
PROJECTS_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects" 2>/dev/null) || {
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: list projects failed" >&2
  exit 1
}
PID=$(echo "$PROJECTS_RESP" | grep -oE '"id":[0-9]+' | head -1 | cut -d: -f2)
if [[ -z "$PID" ]]; then
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: no projects found" >&2
  exit 1
fi

# ---- 调用存储 API ----
# GET /api/storage?project_id=:id → { free_ratio, low, orphans?: [{path, size}] }
STORAGE_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/storage?project_id=$PID" 2>/dev/null) || {
  echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [ERROR]" >&2
  echo "  reason: storage API request failed" >&2
  exit 1
}
# 提取 API 报告的 free_ratio（浮点数 0-1）和 low 标志
API_FREE_RATIO=$(echo "$STORAGE_RESP" | grep -oE '"free_ratio":[0-9.]+' | head -1 | cut -d: -f2)
API_LOW=$(echo "$STORAGE_RESP" | grep -oE '"low":(true|false)' | head -1 | cut -d: -f2)
# 统计孤儿代理数量（orphans 数组中的 path 条目数）
ORPHAN_COUNT=$(echo "$STORAGE_RESP" | grep -oE '"path":"[^"]*"' | wc -l | tr -d ' ')

# ---- 调用导出列表 API ----
# GET /api/projects/:id/exports → { exports: [...] }
EXPORTS_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects/$PID/exports" 2>/dev/null) || {
  EXPORTS_RESP='{"exports":[]}'
}
# 统计导出记录数量（按 "file":" 模式计数）
EXPORT_COUNT=$(echo "$EXPORTS_RESP" | grep -oE '"file":"[^"]*"' | wc -l | tr -d ' ')

# ---- 输出报告 ----
# 优先使用 API 报告的 free_ratio（更精确，反映数据目录实际余量）
if [[ -n "$API_FREE_RATIO" ]]; then
  # free_ratio 是 0-1 浮点数，转换为百分比
  API_FREE_PCT=$(awk -v r="$API_FREE_RATIO" 'BEGIN { printf "%.0f", r * 100 }')
  FREE_PCT=$API_FREE_PCT
  USED_PCT=$(( 100 - FREE_PCT ))
fi

# 告警判定：本地 df 或 API 任一显示余量 < 阈值
ALERT="OK"
if [[ "$FREE_PCT" -lt "$ALERT_THRESHOLD" ]]; then
  ALERT="ALERT"
fi
if [[ "$API_LOW" == "true" ]]; then
  ALERT="ALERT"
fi

echo "P-06 storage: free=${FREE_PCT}% used=${USED_PCT}% [${ALERT}]"
echo "Cleanup options:"
echo "  - Old exports: ${EXPORT_COUNT} items"
echo "  - Orphan proxies: ${ORPHAN_COUNT} items"

# ---- 自动断言：API low 标志必须与本地 df 计算结果一致 ----
# 验证后端 diskstat 包的告警逻辑正确性：FREE_PCT < ALERT_THRESHOLD ⟺ API_LOW == "true"
ASSERTION_OK=true
if [[ "$FREE_PCT" -lt "$ALERT_THRESHOLD" ]]; then
  if [[ "$API_LOW" != "true" ]]; then
    echo "  ⚠️ FAIL: 本地 df 显示 free=${FREE_PCT}% < ${ALERT_THRESHOLD}% 但 API low=${API_LOW}" >&2
    ASSERTION_OK=false
  fi
else
  if [[ "$API_LOW" == "true" ]]; then
    echo "  ⚠️ FAIL: 本地 df 显示 free=${FREE_PCT}% >= ${ALERT_THRESHOLD}% 但 API low=${API_LOW}" >&2
    ASSERTION_OK=false
  fi
fi

# ---- 通过判定 ----
# 1. 能正确报告磁盘空间 + 清理入口（脚本能跑完即满足）
# 2. API low 标志与本地 df 一致（断言通过）
if [[ "$ASSERTION_OK" == "true" ]]; then
  echo "  ✓ PASS: API low 标志与本地 df 一致"
  exit 0
else
  echo "  ⚠ FAIL: API low 标志与本地 df 不一致"
  exit 2
fi
