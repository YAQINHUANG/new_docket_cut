#!/usr/bin/env bash
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
old_build=$(realpath "${1:?directory containing baseline server and dist}")
new_build=$(realpath "${2:?directory containing candidate server and dist}")
out=$(realpath -m "${3:?new output directory}")
port=${S4_PORT:-4194}
origin="http://127.0.0.1:$port"
mkdir "$out"
mkdir "$out/fixtures"

if [[ -n "${S4_MEDIA_DIR:-}" ]]; then
  cp "$S4_MEDIA_DIR/S4-long.mp4" "$S4_MEDIA_DIR/S4-short.mp4" "$out/fixtures/"
else
  ffmpeg -nostdin -v error -f lavfi -i 'testsrc2=s=1920x1080:r=25:d=60' \
    -f lavfi -i 'sine=frequency=660:sample_rate=48000:duration=60' \
    -vf "drawbox=c=yellow:t=fill:enable='lt(t,20)',drawbox=c=cyan:t=fill:enable='between(t,20,39.999)',drawbox=c=magenta:t=fill:enable='gte(t,40)',drawbox=x=8:y=8:w=96:h=96:c=gray:t=fill" \
    -c:v libx264 -preset ultrafast -threads 2 -pix_fmt yuv420p -c:a aac -movflags +faststart "$out/fixtures/S4-long.mp4"
  ffmpeg -nostdin -v error -f lavfi -i 'testsrc2=s=1280x720:r=25:d=6' \
    -f lavfi -i 'sine=frequency=440:sample_rate=48000:duration=6' \
    -vf "drawbox=c=red:t=fill:enable='lt(t,2)',drawbox=c=lime:t=fill:enable='between(t,2,3.999)',drawbox=c=blue:t=fill:enable='gte(t,4)',drawbox=x=8:y=8:w=96:h=96:c=gray:t=fill" \
    -c:v libx264 -preset ultrafast -threads 2 -pix_fmt yuv420p -c:a aac -movflags +faststart "$out/fixtures/S4-short.mp4"
fi

for kind in baseline candidate; do
  case "$kind" in
    baseline) build="$old_build";;
    candidate) build="$new_build";;
  esac
  (
    cd "$build"
    sha256sum server dist/index.html dist/sw.js dist/assets/*
  ) > "$out/$kind-sha256.txt"
done
sha256sum "$out"/fixtures/*.mp4 > "$out/fixtures-sha256.txt"
ffmpeg -version > "$out/ffmpeg.txt"

export S4_ORIGIN="$origin" S4_FIXTURES="$out/fixtures"
if [[ "${S4_SUITE:-performance}" == "upgrade" ]]; then
  if [[ "${S4_HEADED:-0}" == 1 ]]; then
    : "${DISPLAY:?set a dedicated local X11 display}"
    profile="$out/chromium-profile"
    mkdir "$profile"
    "${CHROMIUM_BIN:-/usr/bin/chromium}" --remote-debugging-port=0 --user-data-dir="$profile"       --no-sandbox --disable-dev-shm-usage --no-first-run --no-default-browser-check about:blank       > "$out/chromium.log" 2>&1 &
    browser_pid=$!
    trap 'kill "$browser_pid" 2>/dev/null || true; wait "$browser_pid" 2>/dev/null || true' EXIT
    for _ in {1..50}; do
      kill -0 "$browser_pid"
      if [[ -s "$profile/DevToolsActivePort" ]]; then break; fi
      sleep .1
    done
    read -r browser_port < "$profile/DevToolsActivePort"
    export S4_CDP_ORIGIN="http://127.0.0.1:$browser_port"
  fi
  S4_OUT="$out" S4_BASELINE="$old_build" S4_CANDIDATE="$new_build" \
    node "$root/web/scripts/browser-s4-upgrade.mjs"
  exit
fi

build="$new_build"
mkdir "$out/web" "$out/data" "$out/media"
ln -s "$build/dist" "$out/web/dist"
cd "$out"
cat > config.yaml <<CONFIG
server:
  addr: "127.0.0.1:$port"
  data_dir: "$out/data"
  media_roots: ["$out/media"]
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
CONFIG="$out/config.yaml" "$build/server" > server.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' EXIT
for _ in {1..50}; do
  kill -0 "$pid"
  if curl -fsS "$origin/health" >/dev/null 2>&1; then break; fi
  sleep .2
done
curl -fsS "$origin/health" >/dev/null
S4_OUT="$out" node "$root/web/scripts/browser-s4-performance.mjs"
