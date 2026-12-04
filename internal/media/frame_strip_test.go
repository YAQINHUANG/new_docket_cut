package media

import (
	"bytes"
	"context"
	"image/jpeg"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestFrameStripAdjacentProxyFrames(t *testing.T) {
	if testing.Short() {
		t.Skip("requires FFmpeg")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("FFmpeg unavailable")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	input := filepath.Join(t.TempDir(), "colors.mp4")
	testFrames := "color=red:s=160x90:r=25:d=5,drawbox=color=lime:t=fill:enable='between(t,3.6,3.999)',drawbox=color=blue:t=fill:enable='gte(t,4)'"
	if err = Run(ctx, ffmpeg, []string{"-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", testFrames,
		"-c:v", "libx264", "-threads", "2", "-pix_fmt", "yuv420p", input}); err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		start float64
		x, y  int
		color string
	}{
		{0, 912, 513, "green"},
		{3.999999, 48, 27, "blue"},
	} {
		jpg, err := RenderFrameStrip(ctx, ffmpeg, input, sample.start)
		if err != nil {
			t.Fatal(err)
		}
		img, err := jpeg.Decode(bytes.NewReader(jpg))
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 960 || img.Bounds().Dy() != 540 {
			t.Fatalf("unexpected sheet dimensions %v", img.Bounds())
		}
		r, g, b, _ := img.At(sample.x, sample.y).RGBA()
		if r > 30<<8 || (sample.color == "green" && (g < 200<<8 || b > 30<<8)) ||
			(sample.color == "blue" && (b < 200<<8 || g > 30<<8)) {
			t.Errorf("frame strip at %v: want %s, decoded [%d %d %d]", sample.start, sample.color, r>>8, g>>8, b>>8)
		}
	}
}
