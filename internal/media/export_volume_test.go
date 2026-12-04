package media

import (
	"context"
	"encoding/binary"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 实际解码成 PCM，区分命令正确与输出音频真正静音。
func TestExportVolumeZeroRealAudio(t *testing.T) {
	if testing.Short() {
		t.Skip("短模式不运行实际FFmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()
	src := filepath.Join(dir, "sine.mp4")
	if err := Run(ctx, "ffmpeg", []string{"-y", "-f", "lavfi", "-i", "color=size=160x90:rate=30:duration=1", "-f", "lavfi", "-i", "sine=frequency=440:duration=1", "-c:v", "libx264", "-c:a", "aac", "-shortest", src}); err != nil {
		t.Fatal(err)
	}
	for _, volume := range []float64{0, 1} {
		name := "silent"
		if volume == 1 {
			name = "audible"
		}
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(dir, name+".mp4")
			args := ExportArgsV2([]ExportClipV2{{SrcPath: src, SrcW: 160, SrcH: 90, OutSec: 1, Scale: 1, Speed: 1, Volume: volume, HasAudio: true, Contrast: 1, Saturation: 1}}, ExportOpts{OutW: 160, OutH: 90, Fps: 30, Bitrate: "500k", VCodec: "libx264", Out: out})
			if err := Run(ctx, "ffmpeg", args); err != nil {
				t.Fatal(err)
			}
			pcm, err := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-i", out, "-map", "0:a:0", "-f", "s16le", "-ac", "1", "pipe:1").Output()
			if err != nil {
				t.Fatal(err)
			}
			if len(pcm) < 8000 {
				t.Fatalf("音频样本不足: %d", len(pcm))
			}
			var sum float64
			for i := 0; i+1 < len(pcm); i += 2 {
				sample := float64(int16(binary.LittleEndian.Uint16(pcm[i : i+2])))
				sum += sample * sample
			}
			rms := math.Sqrt(sum / float64(len(pcm)/2))
			t.Logf("volume=%v samples=%d RMS=%f", volume, len(pcm)/2, rms)
			if volume == 0 && rms > 1 {
				t.Fatalf("零音量导出仍有声音: RMS=%f", rms)
			}
			if volume == 1 && rms < 100 {
				t.Fatalf("默认音量导出意外静音: RMS=%f", rms)
			}
		})
	}
}
