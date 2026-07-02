#!/bin/bash
# 生成带噪声的真实测试素材（解决 baseline-v1.0.md 已知限制 2：testsrc 素材失真）
# 生成 3 个素材：1080p/30fps、1080p/60fps、720p/30fps，各 60 秒，带噪声+运动矢量
set -euo pipefail

MEDIA_DIR="${MEDIA_DIR:-./media}"
mkdir -p "$MEDIA_DIR"

echo "== 生成真实测试素材 =="
echo "输出目录: $MEDIA_DIR"

# 1080p/30fps 60s 带噪声（模拟手机拍摄）
echo "1. test-1080p-realistic.mp4 (1080p/30fps/60s/noise=20)"
ffmpeg -y -f lavfi -i "testsrc=duration=60:size=1920x1080:rate=30" \
  -vf "noise=alls=20:allf=t,format=yuv420p" \
  -c:v libx264 -crf 23 -preset medium \
  "$MEDIA_DIR/test-1080p-realistic.mp4"

# 1080p/60fps 60s 带噪声（高帧率场景）
echo "2. test-1080p-60fps.mp4 (1080p/60fps/60s/noise=15)"
ffmpeg -y -f lavfi -i "testsrc=duration=60:size=1920x1080:rate=60" \
  -vf "noise=alls=15:allf=t,format=yuv420p" \
  -c:v libx264 -crf 23 -preset medium \
  "$MEDIA_DIR/test-1080p-60fps.mp4"

# 720p/30fps 60s 带噪声（代理规格）
echo "3. test-720p-realistic.mp4 (720p/30fps/60s/noise=10)"
ffmpeg -y -f lavfi -i "testsrc=duration=60:size=1280x720:rate=30" \
  -vf "noise=alls=10:allf=t,format=yuv420p" \
  -c:v libx264 -crf 23 -preset medium \
  "$MEDIA_DIR/test-720p-realistic.mp4"

echo ""
echo "== 生成完成 =="
ls -lh "$MEDIA_DIR"/test-*-realistic.mp4 "$MEDIA_DIR"/test-1080p-60fps.mp4 2>/dev/null
