package media

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReverseExportPreservesEveryFrameAcrossChunks(t *testing.T) {
	if testing.Short() {
		t.Skip("需要真实 FFmpeg 输出逐帧校验值")
	}
	dir := t.TempDir()
	source := filepath.Join(dir, "frames.mp4")
	if err := Run(t.Context(), "ffmpeg", []string{
		"-y", "-f", "lavfi", "-i", "testsrc2=size=128x96:rate=24:duration=5",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", "-qp", "0", source,
	}); err != nil {
		t.Fatal(err)
	}
	clips := []ExportClipV2{{SrcPath: source, SrcW: 128, SrcH: 96, InSec: 0, OutSec: 5, Reverse: true}}
	if err := PrepareReverseExport(t.Context(), "ffmpeg", "ffprobe", clips, ExportOpts{OutW: 128, OutH: 96, Fps: 24}, dir, nil); err != nil {
		t.Fatal(err)
	}
	digests := func(path string) []string {
		t.Helper()
		out, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-i", path, "-map", "0:v:0",
			"-f", "framemd5", "-").Output()
		if err != nil {
			t.Fatal(err)
		}
		var hashes []string
		for line := range strings.SplitSeq(string(out), "\n") {
			if index := strings.LastIndex(line, ","); index >= 0 && !strings.HasPrefix(line, "#") {
				hashes = append(hashes, strings.TrimSpace(line[index+1:]))
			}
		}
		return hashes
	}
	forward, reverse := digests(source), digests(clips[0].SrcPath)
	if len(forward) != 120 || len(reverse) != 120 {
		t.Fatalf("帧数：原片 %d，倒放 %d，期望各 120", len(forward), len(reverse))
	}
	for i, got := range reverse {
		if want := forward[len(forward)-1-i]; got != want {
			t.Fatalf("倒放第 %d 帧与原片倒数第 %d 帧的内容不同", i+1, i+1)
		}
	}
}
