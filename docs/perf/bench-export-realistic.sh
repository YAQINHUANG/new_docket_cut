#!/bin/bash
# 性能基线脚本 — P-08 真实素材导出耗时基线（带噪声，解决 testsrc 失真问题）。
# 与 bench-export.sh 区别：使用 test-1080p-realistic.mp4，需先导入到项目。
# 运行：bash docs/perf/bench-export-realistic.sh
set -euo pipefail

BASE_URL="${BASE_URL:-http://localhost:8080}"
USERNAME="${USERNAME:-admin}"
PASSWORD="${PASSWORD:-admin}"
MAX_DURATION=300
POLL_INTERVAL=3

command -v curl >/dev/null 2>&1 || { echo "P-08 realistic: [FAIL] curl 未安装" >&2; exit 1; }

COOKIE_JAR=""
PROJECT_ID=""
EXPORT_EID=""

cleanup() {
  if [[ -n "$EXPORT_EID" && -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]]; then
    curl -s -X DELETE "$BASE_URL/api/exports/$EXPORT_EID" -b "$COOKIE_JAR" >/dev/null 2>&1 || true
  fi
  if [[ -n "$PROJECT_ID" && -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]]; then
    curl -s -X DELETE "$BASE_URL/api/projects/$PROJECT_ID" -b "$COOKIE_JAR" >/dev/null 2>&1 || true
  fi
  [[ -n "$COOKIE_JAR" && -f "$COOKIE_JAR" ]] && rm -f "$COOKIE_JAR"
}
trap cleanup EXIT

die() { echo "P-08 realistic: [FAIL] $*" >&2; exit 1; }

# 登录
COOKIE_JAR=$(mktemp) || die "mktemp failed"
LOGIN_CODE=$(curl -s -w "%{http_code}" -o /dev/null -c "$COOKIE_JAR" -X POST "$BASE_URL/api/login" \
  -H "Content-Type: application/json" \
  -d "{\"username\":\"$USERNAME\",\"password\":\"$PASSWORD\"}") || die "login failed"
[[ "$LOGIN_CODE" == "200" ]] || die "login HTTP $LOGIN_CODE"

# 新建项目
PROJ_RESP=$(curl -s -b "$COOKIE_JAR" -X POST "$BASE_URL/api/projects" \
  -H "Content-Type: application/json" -d '{"name":"bench-realistic"}')
PROJECT_ID=$(echo "$PROJ_RESP" | grep -oE '"id":[0-9]+' | head -1 | cut -d: -f2)
[[ -n "$PROJECT_ID" ]] || die "create project failed: $PROJ_RESP"
echo "  project_id=$PROJECT_ID"

# 导入真实素材（path 需用容器内路径 /app/media/xxx，后端 pathAllowed 校验）
IMPORT_CODE=$(curl -s -w "%{http_code}" -o /dev/null -b "$COOKIE_JAR" \
  -X POST "$BASE_URL/api/projects/$PROJECT_ID/sources/import" \
  -H "Content-Type: application/json" \
  -d '{"path":"/app/media/test-1080p-realistic.mp4"}') || die "import failed"
[[ "$IMPORT_CODE" == "200" || "$IMPORT_CODE" == "201" || "$IMPORT_CODE" == "202" ]] || die "import HTTP $IMPORT_CODE"

# 等待代理就绪
echo "  等待代理生成..."
for i in $(seq 1 30); do
  SRC_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects/$PROJECT_ID/sources")
  STATUS=$(echo "$SRC_RESP" | grep -oE '"status":"[^"]*"' | head -1 | cut -d'"' -f4)
  [[ "$STATUS" == "ready" ]] && break
  sleep 2
done
[[ "$STATUS" == "ready" ]] || die "source not ready after 60s"

# 获取 source_id
SOURCE_ID=$(echo "$SRC_RESP" | grep -oE '"id":[0-9]+' | head -1 | cut -d: -f2)
echo "  source_id=$SOURCE_ID"

# 添加片段（全部 60s = 1800 帧 @30fps）
CLIP_RESP=$(curl -s -b "$COOKIE_JAR" -X POST "$BASE_URL/api/projects/$PROJECT_ID/clips" \
  -H "Content-Type: application/json" \
  -d "{\"source_id\":$SOURCE_ID,\"in_frame\":0,\"out_frame\":1800}")
CLIP_ID=$(echo "$CLIP_RESP" | grep -oE '"id":[0-9]+' | head -1 | cut -d: -f2)
[[ -n "$CLIP_ID" ]] || die "append clip failed: $CLIP_RESP"
echo "  clip_id=$CLIP_ID"

# 打开会话
curl -s -o /dev/null -b "$COOKIE_JAR" -X POST "$BASE_URL/api/projects/$PROJECT_ID/open" \
  -H "Content-Type: application/json" -d '{}'

# 导出 1080p
START_TIME=$(date +%s)
EXPORT_RESP=$(curl -s -w "\n%{http_code}" -b "$COOKIE_JAR" -X POST "$BASE_URL/api/projects/$PROJECT_ID/export" \
  -H "Content-Type: application/json" -d '{"resolution":"1080p","fps":30}')
EXPORT_CODE=$(echo "$EXPORT_RESP" | tail -1)
[[ "$EXPORT_CODE" == "202" ]] || die "export HTTP $EXPORT_CODE"
EXPORT_BODY=$(echo "$EXPORT_RESP" | head -n -1)
EID=$(echo "$EXPORT_BODY" | grep -oE '"export_id":[0-9]+' | head -1 | cut -d: -f2)
EXPORT_EID="$EID"
echo "  export_id=$EID"

# 轮询
STATUS="running"
while true; do
  ELAPSED=$(( $(date +%s) - START_TIME ))
  [[ "$ELAPSED" -ge "$MAX_DURATION" ]] && { echo "P-08 realistic: duration=${ELAPSED}s status=timeout [FAIL]"; exit 1; }
  sleep "$POLL_INTERVAL"
  STATUS_RESP=$(curl -s -b "$COOKIE_JAR" "$BASE_URL/api/projects/$PROJECT_ID/export")
  STATUS=$(echo "$STATUS_RESP" | grep -oE '"status":"[^"]*"' | head -1 | cut -d'"' -f4)
  [[ "$STATUS" == "done" || "$STATUS" == "completed" ]] && { STATUS="completed"; break; }
  [[ "$STATUS" == "failed" ]] && break
done

DURATION=$(( $(date +%s) - START_TIME ))

if [[ "$STATUS" == "completed" && "$DURATION" -lt "$MAX_DURATION" ]]; then
  echo "P-08 realistic: duration=${DURATION}s status=completed [PASS]"
  echo "  素材: test-1080p-realistic.mp4 (带噪声 noise=20)"
  echo "  导出: 1080p/30fps"
  exit 0
else
  echo "P-08 realistic: duration=${DURATION}s status=$STATUS [FAIL]"
  exit 1
fi
