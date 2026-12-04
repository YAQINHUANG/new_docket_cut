#!/usr/bin/env bash
# Only synthetic media in this loopback-only, disposable test server.
set -euo pipefail
repo=$(cd "$(dirname "$0")/.." && pwd)
run=$(realpath -m "${1:?new temporary output directory}")
baseline=$(realpath "${2:?built current candidate directory with server and dist}")
legacy=$(realpath "${3:?built legacy candidate directory with server and dist}")
port=${S4_TRIAL_PORT:-4202}
tools="$repo/web/scripts/s4-frame-trial"
setup_deadline=$((SECONDS + 240))
within_setup() {
  local limit="$1" remaining=$((setup_deadline - SECONDS))
  shift
  (( remaining > 0 )) || return 124
  (( remaining < limit )) && limit="$remaining"
  timeout "$limit" "$@"
}
mkdir "$run"
cd "$run"
mkdir data web
within_setup 75 python3 "$tools/fixtures.py" "$run/media"
mkdir "$run/native"
cp -a "$baseline/dist/." "$run/native/"
head -c 65536 /dev/zero > "$run/native/__s4_calibration.bin"
ln -s "$run/native" "$run/web/dist"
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
export S4_TRIAL_ORIGIN="http://127.0.0.1:$port" S4_TRIAL_OUT="$run"
pid=
stop() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
    pid=
  fi
}
trap stop EXIT
start() {
  CONFIG="$run/config.yaml" "$1/server" > "$run/$2-server.log" 2>&1 &
  pid=$!
  for _ in {1..50}; do
    kill -0 "$pid"
    if curl -fsS "$S4_TRIAL_ORIGIN/health" >/dev/null 2>&1; then return; fi
    sleep .2
  done
  return 1
}
start "$legacy" legacy
within_setup 75 node "$tools/browser.mjs" legacy
stop
start "$baseline" native
within_setup 135 node "$tools/browser.mjs" prepare

if [[ "${S4_TRIAL_MODE:-baseline}" == baseline ]]; then
  timeout 155 node "$tools/browser.mjs" baseline
else
  # The source tree and the production dist are outside this write target.
  shadow="$run/shadow"
  mkdir "$shadow"
  cp -a "$repo"/web/{src,public,package.json,index.html,tsconfig*.json,vite.config.*} "$shadow/"
  ln -s "$repo/web/node_modules" "$shadow/node_modules"
  python3 "$tools/shadow.py" "$repo" "$shadow"
  within_setup 65 npm --prefix "$shadow" run build
  cp "$run/native/__s4_calibration.bin" "$shadow/dist/"
  stop
  ln -sfn "$shadow/dist" "$run/web/dist"
  start "$baseline" indexed
  within_setup 100 node "$tools/browser.mjs" pack
  timeout 155 node "$tools/browser.mjs" "${S4_TRIAL_MODE}"
  if [[ "${S4_TRIAL_MODE}" == frozen ]]; then
    timeout 50 node "$tools/browser.mjs" guards
    timeout 35 node "$tools/browser.mjs" playback
  fi
fi
sha256sum "$baseline/server" "$legacy/server" "$run"/media/*.mp4 "$run"/web/dist/index.html "$run"/web/dist/assets/index-*.js > "$run/build-sha256.txt"
