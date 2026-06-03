package media

import (
	"context"
	"encoding/json"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// 真实 ffmpeg 集成：合成两段源(一段含 sine 音频、一段无音频)，跑 ExportArgsV2(libx264 替 QSV)，
// ffprobe 校验输出含 1 视频 + 1 音频流、分辨率=OutW×OutH、时长≈各段和。
func TestExportArgsV2RealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("无 ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("无 ffprobe")
	}
	// 硬性时限：即使滤镜异常也会在 60s 内杀掉 ffmpeg 子进程，避免拖垮机器
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	dir := t.TempDir()

	// 源 A：320x240，含 sine 音频，3s
	srcA := filepath.Join(dir, "a.mp4")
	if err := Run(ctx, "ffmpeg", []string{"-y",
		"-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=3",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=3",
		"-pix_fmt", "yuv420p", "-shortest", srcA}); err != nil {
		t.Fatalf("make srcA: %v", err)
	}
	// 源 B：240x320(竖)，无音频，3s
	srcB := filepath.Join(dir, "b.mp4")
	if err := Run(ctx, "ffmpeg", []string{"-y",
		"-f", "lavfi", "-i", "testsrc=size=240x320:rate=30:duration=3",
		"-pix_fmt", "yuv420p", srcB}); err != nil {
		t.Fatalf("make srcB: %v", err)
	}

	clips := []ExportClipV2{
		{SrcPath: srcA, SrcW: 320, SrcH: 240, InSec: 0, OutSec: 2, Scale: 1, FitMode: "contain", HasAudio: true},
		{SrcPath: srcB, SrcW: 240, SrcH: 320, InSec: 0, OutSec: 1, Scale: 1, Rotation: 90, FlipH: true, FitMode: "cover", HasAudio: false},
	}
	out := filepath.Join(dir, "out.mp4")
	opts := ExportOpts{OutW: 640, OutH: 360, Fps: 30, Bitrate: "2000k", VCodec: "libx264", Out: out}
	args := ExportArgsV2(clips, opts)
	if err := Run(ctx, "ffmpeg", args); err != nil {
		t.Fatalf("export: %v", err)
	}

	// ffprobe 校验
	probe, err := exec.CommandContext(ctx, "ffprobe", "-v", "error",
		"-show_streams", "-show_format", "-of", "json", out).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	var p struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err := json.Unmarshal(probe, &p); err != nil {
		t.Fatalf("parse ffprobe: %v", err)
	}
	var nv, na int
	for _, s := range p.Streams {
		switch s.CodecType {
		case "video":
			nv++
			if s.Width != 640 || s.Height != 360 {
				t.Fatalf("分辨率应为 640x360, got %dx%d", s.Width, s.Height)
			}
		case "audio":
			na++
		}
	}
	if nv != 1 || na != 1 {
		t.Fatalf("应含 1 视频 + 1 音频流(无音轨段静音占位), got v=%d a=%d", nv, na)
	}
	// 时长 ≈ 2 + 1 = 3s
	dur, _ := json.Number(p.Format.Duration).Float64()
	if math.Abs(dur-3.0) > 0.5 {
		t.Fatalf("时长应≈3s, got %v", dur)
	}
}
