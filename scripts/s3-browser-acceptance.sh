#!/usr/bin/env bash
set -euo pipefail

server=$(realpath "${1:?provide the built server binary}")
out=$(realpath "${2:?provide a new test output directory}")
port=${S3_BROWSER_PORT:-4184}
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
test -f web/dist/index.html
mkdir -p "$out"
mkdir "$out/data" "$out/media"

ffmpeg -nostdin -v error -f lavfi -i "color=c=red:s=320x180:r=30:d=2,drawbox=color=yellow:t=fill:enable='eq(n,1)'" \
  -f lavfi -i sine=frequency=440:sample_rate=48000:duration=2 -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest "$out/media/S3-red.mp4"
ffmpeg -nostdin -v error -f lavfi -i color=c=blue:s=320x180:r=25:d=2 \
  -c:v libx264 -pix_fmt yuv420p "$out/media/S3-blue.mp4"

ffmpeg -nostdin -v error -f lavfi -i "color=c=red:s=320x180:r=25:d=2,drawbox=color=blue:t=fill:enable='gte(t,1)'" \
  -f lavfi -i sine=frequency=510:sample_rate=44100:duration=2 -c:v libx264 -pix_fmt yuv420p -c:a aac -shortest "$out/media/S3-motion.mp4"

# Give the browser time to leave the tab or refresh during a real export.
cat > "$out/ffmpeg-paced" <<'WRAPPER'
#!/usr/bin/env bash
for argument in "$@"; do
  if [[ "$argument" == "-progress" ]]; then
    sleep 4
    break
  fi
done
exec ffmpeg "$@"
WRAPPER
chmod +x "$out/ffmpeg-paced"
cat > "$out/config.yaml" <<CONFIG
server:
  addr: "127.0.0.1:$port"
  data_dir: "$out/data"
  media_roots: ["$out/media"]
auth:
  username: "s3"
  password_hash: '\$2a\$10\$8a/WQ2TKHkUEvAmvIpff4O/zM6uVqgNyKKMGfMeFY87I.zIkBFmjS'
ffmpeg:
  bin: "$out/ffmpeg-paced"
  ffprobe: "ffprobe"
  vcodec: "libx264"
project:
  default_fps: 30
CONFIG
CONFIG="$out/config.yaml" "$server" > "$out/server.log" 2>&1 &
service_pid=$!
trap 'kill "$service_pid" 2>/dev/null || true; wait "$service_pid" 2>/dev/null || true' EXIT
origin="http://127.0.0.1:$port"
for _ in {1..60}; do
  kill -0 "$service_pid"
  if curl -fsS "$origin/health" >/dev/null 2>&1; then break; fi
  sleep 0.2
done
curl -fsS "$origin/health" >/dev/null
S3_BROWSER_ORIGIN="$origin" S3_BROWSER_OUT="$out" node web/scripts/browser-s3-edit-export.mjs

python3 - "$out/composed.mp4" <<'PYTHON'
import hashlib
import json
import math
import struct
import subprocess
import sys

path = sys.argv[1]
probe = json.loads(subprocess.check_output([
    'ffprobe', '-v', 'error', '-show_streams', '-show_format', '-of', 'json', path,
]))
video, audio = probe['streams']
assert (video['codec_name'], video['width'], video['height'], video['avg_frame_rate']) == ('h264', 480, 854, '25/1'), video
assert int(video['nb_frames']) == 99, video
assert (audio['codec_name'], audio['sample_rate'], audio['channels']) == ('aac', '48000', 2), audio
assert abs(float(video['duration']) - float(audio['duration'])) <= 1 / 25
assert abs(float(probe['format']['duration']) - (2 + 59 / 30)) <= 1 / 25


def decode(start, *options):
    return subprocess.check_output(['ffmpeg', '-v', 'error', '-ss', str(start), '-i', path, *options, '-'])


def pixel(start):
    return tuple(decode(start, '-frames:v', '1', '-vf', 'crop=2:2,scale=1:1',
                        '-threads', '1', '-pix_fmt', 'rgb24', '-f', 'rawvideo'))


def pcm(start):
    length = 0.1
    raw = decode(start, '-t', str(length), '-map', '0:a:0', '-c:a', 'pcm_s16le', '-ac', '1', '-f', 's16le')
    values = struct.unpack(f'<{len(raw) // 2}h', raw)
    rms = math.sqrt(sum(x * x for x in values) / len(values))
    hz = sum(x < 0 <= y for x, y in zip(values, values[1:])) / length
    return round(rms, 2), round(hz, 2)


times = [0.2, 1.96, 2.0, 2.04, 3.5]
pixels = [pixel(t) for t in times]
assert all(r < 30 and b > 220 for r, _, b in pixels[:2]), pixels
assert pixels[2][0] > 220 and pixels[2][1] > 220 and pixels[2][2] < 30, pixels
assert all(r > 220 and g < 30 and b < 30 for r, g, b in pixels[3:]), pixels
silence, tone = pcm(1.8), pcm(2.0)
assert silence[0] <= 4 and tone[0] > 900 and 420 <= tone[1] <= 460, (silence, tone)
with open(path, 'rb') as output:
    digest = hashlib.sha256(output.read()).hexdigest()
print(json.dumps({'video': '480x854 25fps 99 frames H264', 'audio': 'AAC 48000 stereo',
                  'duration': probe['format']['duration'], 'pixel_times': times, 'pixels': pixels,
                  'silent_1_8': silence, 'tone_2_0': tone, 'sha256': digest}))
PYTHON

python3 - "$out/review-freeze.mp4" <<'PYTHON'
import hashlib
import json
import subprocess
import sys

path = sys.argv[1]
probe = json.loads(subprocess.check_output([
    'ffprobe', '-v', 'error', '-show_streams', '-show_format', '-of', 'json', path,
]))
video, audio = probe['streams']
assert (video['codec_name'], video['avg_frame_rate'], int(video['nb_frames'])) == ('h264', '25/1', 50), video
assert float(video['duration']) == 2, video
assert audio['codec_name'] == 'aac', audio
raw = subprocess.check_output(['ffmpeg', '-v', 'error', '-i', path, '-map', '0:v:0',
                              '-vf', 'crop=2:2,scale=1:1', '-threads', '1', '-pix_fmt', 'rgb24', '-f', 'rawvideo', '-'])
pixels = list(zip(raw[::3], raw[1::3], raw[2::3]))
assert len(pixels) == 50, len(pixels)
is_blue = lambda p: p[0] < 30 and p[2] > 220
is_red = lambda p: p[0] > 220 and p[2] < 30
assert all(map(is_blue, pixels[:25])), pixels
assert all(map(is_red, pixels[25:37])), pixels
assert all(map(is_blue, pixels[38:])), pixels
with open(path, 'rb') as clip:
    digest = hashlib.sha256(clip.read()).hexdigest()
print(json.dumps({'review_video': 'H264 25fps 50 frames', 'duration': video['duration'],
                  'hold_blue_frames': 25, 'normal_2x_frames': 25, 'first_normal_frame': pixels[25], 'sha256': digest}))
PYTHON

python3 - "$out/review-grid-before.mp4" "$out/review-grid-after.mp4" <<'PYTHON'
import hashlib
import json
import subprocess
import sys

for path in sys.argv[1:]:
    info = json.loads(subprocess.check_output([
        'ffprobe', '-v', 'error', '-show_streams', '-of', 'json', path
    ]))
    video, audio = info['streams']
    assert (video['avg_frame_rate'], int(video['nb_frames']), float(video['duration'])) == ('30/1', 60, 2), video
    assert abs(float(audio['duration']) - 2) <= .025, audio
    raw = subprocess.check_output(['ffmpeg', '-v', 'error', '-i', path, '-map', '0:v:0',
                                  '-vf', 'crop=2:2,scale=1:1', '-threads', '1', '-pix_fmt', 'rgb24', '-f', 'rawvideo', '-'])
    pixels = list(zip(raw[::3], raw[1::3], raw[2::3]))
    blue = lambda p: p[0] < 30 and p[2] > 220
    red = lambda p: p[0] > 220 and p[2] < 30
    assert len(pixels) == 60 and all(map(blue, pixels[:30])), pixels
    assert red(pixels[30]) and all(map(red, pixels[31:44])) and all(map(blue, pixels[46:])), pixels
    with open(path, 'rb') as clip:
        digest = hashlib.sha256(clip.read()).hexdigest()
    print(json.dumps({'grid_artifact': path.rsplit('/', 1)[-1], 'fps': 30, 'frames': 60,
                      'cut': 1.0, 'before_cut': pixels[29], 'at_cut': pixels[30],
                      'video_seconds': video['duration'], 'audio_seconds': audio['duration'], 'sha256': digest}))
PYTHON
