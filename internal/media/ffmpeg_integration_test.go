package media

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExportRealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("无 ffmpeg")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "src.mp4")
	if err := Run(context.Background(), "ffmpeg",
		[]string{"-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=3", "-pix_fmt", "yuv420p", in}); err != nil {
		t.Fatalf("make src: %v", err)
	}
	out := filepath.Join(dir, "out.mp4")
	args := ExportArgs([]ExportClip{{ProxyPath: in, InSec: 0, OutSec: 1}}, out)
	for i, a := range args {
		if a == "h264_qsv" {
			args[i] = "libx264"
		}
	}
	if err := Run(context.Background(), "ffmpeg", args); err != nil {
		t.Fatalf("export: %v", err)
	}
	if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
		t.Fatalf("output not produced: %v", err)
	}
}
