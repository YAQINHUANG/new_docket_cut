package media

import (
	"context"
	"os/exec"
)

const FramesPerStrip = 100

// RenderFrameStrip returns a bounded 960×540 contact sheet of consecutive proxy
// frames. It never persists thumbnails on disk and does not decode audio.
func RenderFrameStrip(ctx context.Context, ffmpeg, input string, start float64) ([]byte, error) {
	const tile = "scale=96:54:force_original_aspect_ratio=decrease,pad=96:54:(ow-iw)/2:(oh-ih)/2,setsar=1,tile=10x10"
	return exec.CommandContext(ctx, ffmpeg, "-nostdin", "-loglevel", "error",
		"-filter_threads", "2", "-threads", "2", "-ss", trimNum(start), "-i", input,
		"-map", "0:v:0", "-an", "-vf", tile, "-frames:v", "1",
		"-c:v", "mjpeg", "-threads", "1", "-q:v", "4", "-f", "image2pipe", "pipe:1").Output()
}
