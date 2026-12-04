package media

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const ReversePreviewFileName = "source-1.mp4"

// RenderReversePreview encodes a proxy's trimmed frame range in reverse order.
// Encoding short segments bounds the decoded-frame buffer regardless of clip duration.
// The intermediate audio is PCM so AAC priming is applied only once to the final file.
func RenderReversePreview(ctx context.Context, ffmpeg, input, dir string, first, last, fps int, hasAudio bool) error {
	var segments strings.Builder
	const segmentSeconds = 4
	for end, part := last, 3; end > first; part++ {
		start := max(first, end-segmentSeconds*fps)
		name := fmt.Sprintf("source-%d.mkv", part)
		duration := trimNum(float64(end-start) / float64(fps))
		args := []string{
			"-nostdin", "-y", "-loglevel", "error", "-filter_threads", "2", "-threads", "2", "-ss", trimNum(float64(start) / float64(fps)),
			"-t", duration, "-i", input,
			"-map", "0:v:0", "-vf", fmt.Sprintf("fps=%d,scale=854:480:force_original_aspect_ratio=decrease:force_divisible_by=2,setsar=1,reverse", min(fps, 60)),
			"-c:v", "libx264", "-pix_fmt", "yuv420p", "-threads", "2", "-preset", "veryfast", "-crf", "24",
		}
		if hasAudio {
			// Bound PCM padding and timestamps to this segment. A longer tail would
			// overlap and mask the next segment after concat.
			audio := "areverse,aresample=48000,apad=whole_dur=" + duration + ",atrim=duration=" + duration + ",asetpts=N/SR/TB"
			args = append(args, "-map", "0:a:0", "-af", audio, "-c:a", "pcm_s16le", "-ac", "2")
		} else {
			args = append(args, "-an")
		}
		if err := Run(ctx, ffmpeg, append(args, "-t", duration, filepath.Join(dir, name))); err != nil {
			return err
		}
		fmt.Fprintf(&segments, "file %s\nduration %s\n", name, duration)
		end = start
	}
	list := filepath.Join(dir, "source-2.txt")
	if err := os.WriteFile(list, []byte(segments.String()), 0600); err != nil {
		return err
	}
	return Run(ctx, ffmpeg, []string{
		"-nostdin", "-y", "-loglevel", "error", "-f", "concat", "-i", list,
		"-t", trimNum(float64(last-first) / float64(fps)), "-c:v", "copy", "-c:a", "aac",
		"-movflags", "+faststart", filepath.Join(dir, ReversePreviewFileName),
	})
}
