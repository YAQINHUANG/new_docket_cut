#!/usr/bin/env bash
# Default product build, synthetic media, disposable loopback only.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
run=$(realpath -m "${1:?new temporary output directory}")
build=$(realpath "${2:?directory containing the default server and dist}")
port=${S4_CACHE_PORT:-4211}
harness="$repo/web/scripts/s4-cache-acceptance"
browser_script=browser.mjs
if [[ "${S4_CACHE_MODE:-}" == m03-drag-latch ]]; then
  browser_script=drag-latch.mjs
  if [[ -z "${S4_CACHE_SEEDED_FROM:-}" ]]; then
    printf '%s\n' 'FIXTURE_FAILED: m03-drag-latch 需要 S4_CACHE_SEEDED_FROM' >&2
    exit 2
  fi
fi
mkdir "$run"
cd "$run"
mkdir data web
if [[ -n "${S4_CACHE_SEEDED_FROM:-}" ]]; then
  case "${S4_CACHE_MODE:-}" in
    m03-export-cpu|m03-range-policy|m03-native-continuation|m03-drag-latch) ;;
    *) exit 2 ;;
  esac
  python3 "$harness/seed-synthetic-projects.py" "$S4_CACHE_SEEDED_FROM" "$run" || {
    status=$?
    if [[ "$browser_script" == drag-latch.mjs ]]; then
      printf '%s\n' 'FIXTURE_FAILED: 无法复制已就绪的合成工程' >&2
      exit 2
    fi
    exit "$status"
  }
fi
if [[ -n "${S4_CACHE_MEDIA_DIR:-}" ]]; then
  mkdir media
  for i in {1..5}; do cp -- "$S4_CACHE_MEDIA_DIR/s4-$i.mp4" media/; done
else
  timeout 145 python3 "$harness/fixtures.py" "$run/media"
fi
cp -a "$build/dist" "$run/web/dist"
head -c 65536 /dev/zero > "$run/web/dist/__s4_calibration.bin"
cat > config.yaml <<CONFIG
server:
  addr: "127.0.0.1:$port"
  data_dir: "$run/data"
  media_roots: ["$run/media"]
auth:
  username: "s3"
  password_hash: '\$2a\$10\$8a/WQ2TKHkUEvAmvIpff4O/zM6uVqgNyKKMGfMeFY87I.zIkBFmjS'
ffmpeg:
  bin: "ffmpeg"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 25
CONFIG
{
  git -C "$repo" rev-parse HEAD HEAD^{tree}
  sha256sum "$harness"/* "$repo/scripts/s4-cache-acceptance.sh" "$build/server" "$build/dist/index.html" "$build/dist/sw.js" "$build"/dist/assets/index-*.js media/*.mp4
  chromium --version
  ffmpeg -version | head -1
  node --version
} > identity.txt
CONFIG="$run/config.yaml" "$build/server" > server.log 2>&1 &
server=$!
trap 'kill "$server" 2>/dev/null || true; wait "$server" 2>/dev/null || true' EXIT
export S4_CACHE_ORIGIN="http://127.0.0.1:$port" S4_CACHE_OUT="$run"
export S4_CACHE_SERVER_PID="$server"
for _ in {1..50}; do
  kill -0 "$server"
  if curl -fsS "$S4_CACHE_ORIGIN/health" >/dev/null 2>&1; then break; fi
  sleep .2
done
timeout 360 node "$harness/$browser_script"
