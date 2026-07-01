#!/bin/bash
# 性能基线脚本 — P-08 1080p/H.264/1 分钟素材导出耗时基线。
# 登录后选取第一个项目，创建 1080p 导出任务，轮询直到完成或失败，记录总耗时。
# 测试结束后清理本次创建的导出记录（DELETE /exports/:eid），避免污染数据库和磁盘。
# 运行方式见 docs/perf/baseline-v1.0.md
# 运行：bash docs/perf/bench-export.sh（Linux/WSL 宿主机，需 curl）
set -euo pipefail

# ---- 配置 ----
BASE_URL="${BASE_URL:-http://localhost:8080}"
USERNAME="${USERNAME:-admin}"
PASSWORD="${PASSWORD:-admin}"
# 通过阈值：导出完成且耗时 < 300 秒
MAX_DURATION=300
# 轮询间隔（秒）
POLL_INTERVAL=3

# ---- 依赖检查 ----
command -v curl >/dev/null 2>&1 || { echo "P-08 export: duration=0s status=error [FAIL]" >&2; echo "  reason: curl 未安装，请执行 apt-get install -y curl" >&2; exit 1; }

# ---- 清理 ----
COOKIE_JAR=""
EXPORT_EID=""
cleanup() {
  # 清理本次创建的导出记录，避免污染数据库（exports 表）和磁盘（data/export/*.mp4）
  if [[ -n "$EXPORT_EID" && -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]]; then
    curl -s -X DELETE "$BASE_URL/api/exports/$EXPORT_EID" -b "$COOKIE_JAR" >/dev/null 2>&1 || true
  fi
  if [[ -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]]; then
    rm -f "$COOKIE_JAR"
  fi
}
trap cleanup EXIT

# ---- 辅助函数 ----
die() {
  echo "P-08 export: duration=0s status=error [FAIL]" >&2
  echo "  reason: $*" >&2
  exit 1
}

# ---- 登录 ----
COOKIE_JAR=$(mktemp) || die "mktemp failed"
LOGIN_RESP=$(curl -s -w "\n%{http_code}" -c "$COOKIE_JAR" -X POST "$BASE_URL/api/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$USERNAME\",\"password\":\"$PASSWORD\"}" 2>/dev/null) || die "login request failed"
LOGIN_CODE=$(echo "$LOGIN_RESP" | tail -1)
if [[ "$LOGIN_CODE" != "200" ]]; then
  die "login failed (HTTP $LOGIN_CODE)"
fi
# 校验 cookie 已写入
if ! grep -q "vsession" "$COOKIE_JAR" 2>/dev/null; then
  die "login failed: no session cookie"
fi

# ---- 获取第一个项目 ----
PROJECTS_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects" 2>/dev/null) || die "list projects failed"
# 提取第一个 "id":N（依赖 JSON 字段顺序，当前 Project 结构体 id 在首位，安全）
PID=$(echo "$PROJECTS_RESP" | grep -oE '"id":[0-9]+' | head -1 | cut -d: -f2)
if [[ -z "$PID" ]]; then
  die "no projects found"
fi
echo "  project_id=$PID"

# ---- 创建导出任务 ----
# API 接受 resolution/fps/bitrate/vcodec；crf 不是 API 字段，省略让服务端使用默认 bitrate。
EXPORT_RESP=$(curl -s -w "\n%{http_code}" -b "$COOKIE_JAR" -X POST "$BASE_URL/api/projects/$PID/export" \
  -H "Content-Type: application/json" \
  -d '{"resolution":"1080p","fps":30}' 2>/dev/null) || die "export request failed"
EXPORT_CODE=$(echo "$EXPORT_RESP" | tail -1)
if [[ "$EXPORT_CODE" != "202" ]]; then
  die "export creation failed (HTTP $EXPORT_CODE): $(echo "$EXPORT_RESP" | head -n -1)"
fi
EXPORT_BODY=$(echo "$EXPORT_RESP" | head -n -1)
EID=$(echo "$EXPORT_BODY" | grep -oE '"export_id":[0-9]+' | head -1 | cut -d: -f2)
if [[ -z "$EID" ]]; then
  die "export response missing export_id: $EXPORT_BODY"
fi
EXPORT_EID="$EID"
echo "  export_id=$EID"

# ---- 轮询导出状态 ----
# 使用 GET /api/projects/:id/export 获取实时内存状态（返回 status: running|done|failed|idle）
START_TIME=$(date +%s)
STATUS="running"
while true; do
  ELAPSED=$(( $(date +%s) - START_TIME ))
  if [[ "$ELAPSED" -ge "$MAX_DURATION" ]]; then
    echo "P-08 export: duration=${ELAPSED}s status=timeout [FAIL]"
    exit 1
  fi

  sleep "$POLL_INTERVAL"
  STATUS_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects/$PID/export" 2>/dev/null) || {
    echo "  warn: poll request failed, retrying..." >&2
    continue
  }
  # 提取 status 字段值
  STATUS=$(echo "$STATUS_RESP" | grep -oE '"status":"[^"]*"' | head -1 | cut -d'"' -f4)

  # API 使用 "done" 表示完成（非 "completed"）；两者都接受
  if [[ "$STATUS" == "done" || "$STATUS" == "completed" ]]; then
    STATUS="completed"
    break
  fi
  if [[ "$STATUS" == "failed" ]]; then
    break
  fi
  # running/idle 继续轮询
done

DURATION=$(( $(date +%s) - START_TIME ))

# ---- 判定与输出 ----
if [[ "$STATUS" == "completed" && "$DURATION" -lt "$MAX_DURATION" ]]; then
  echo "P-08 export: duration=${DURATION}s status=completed [PASS]"
  exit 0
else
  echo "P-08 export: duration=${DURATION}s status=$STATUS [FAIL]"
  exit 1
fi
