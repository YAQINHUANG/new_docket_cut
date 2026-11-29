package media

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestExportArgsV2RealFFmpegUsesProjectFrameGrid(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real FFmpeg")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	root := t.TempDir()
	run := func(bin string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v\n%s", bin, err, &stderr)
		}
		return out
	}
	blue, red := filepath.Join(root, "blue25.mp4"), filepath.Join(root, "red50.mp4")
	run("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=160x90:r=25:d=1", "-c:v", "libx264", blue)
	run("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=red:s=160x90:r=50:d=2",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100:duration=2", "-c:v", "libx264", "-c:a", "aac", red)
	hold := ExportClipV2{SrcPath: blue, SrcW: 160, SrcH: 90, InSec: .24, OutSec: .28, Speed: 2, Contrast: 1, Saturation: 1}
	moving := ExportClipV2{SrcPath: red, SrcW: 160, SrcH: 90, OutSec: 2, Speed: 2, HasAudio: true, Volume: 1, Contrast: 1, Saturation: 1}
	t.Run("short-clip-on-and-between-grid-boundaries", func(t *testing.T) {
		short := hold
		short.OutSec = short.InSec + .04
		short.Speed = 4
		shortRed := moving
		shortRed.OutSec, shortRed.Speed = .02, 4
		for _, tc := range []struct {
			name   string
			clips  []ExportClipV2
			frames int
			color  int
		}{
			{"sole-short-clip", []ExportClipV2{short}, 1, 2},
			{"sub-frame-project-keeps-first-image", []ExportClipV2{short, shortRed}, 1, 2},
			{"zero-width-clip-before-moving", []ExportClipV2{short, moving}, 24, 0},
		} {
			t.Run(tc.name, func(t *testing.T) {
				output := filepath.Join(root, tc.name+".mp4")
				run("ffmpeg", ExportArgsV2(tc.clips, ExportOpts{OutW: 160, OutH: 90, Fps: 24, Bitrate: "500k", VCodec: "libx264", Out: output})...)
				raw := run("ffmpeg", "-v", "error", "-i", output, "-map", "0:v:0", "-vf", "crop=2:2,scale=1:1", "-threads", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
				if len(raw) != tc.frames*3 || raw[tc.color] < 220 {
					t.Fatalf("short clip grid rendered %d frames, expected %d and channel %d", len(raw)/3, tc.frames, tc.color)
				}
			})
		}
	})

	for _, tc := range []struct {
		name  string
		fps   int
		holds []float64
	}{
		{"30fps-unsplit", 30, []float64{1}},
		{"30fps-three-holds", 30, []float64{.24, .24, .52}},
		{"24fps-unsplit", 24, []float64{1}},
		{"24fps-two-holds", 24, []float64{.60, .40}},
		{"25fps-two-holds", 25, []float64{.60, .40}},
		{"29fps-audio-sample-grid", 29, []float64{.24, .24, .52}},
		{"25fps-normal-only", 25, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var clips []ExportClipV2
			for _, duration := range tc.holds {
				part := hold
				part.FreezeDurationSec = duration
				clips = append(clips, part)
			}
			clips = append(clips, moving)
			cut := 0
			if len(tc.holds) != 0 {
				cut = tc.fps
			}
			out := filepath.Join(root, tc.name+".mp4")
			run("ffmpeg", ExportArgsV2(clips, ExportOpts{OutW: 160, OutH: 90, Fps: tc.fps, Bitrate: "500k", VCodec: "libx264", Out: out})...)
			raw := run("ffmpeg", "-v", "error", "-i", out, "-map", "0:v:0", "-vf", "crop=2:2,scale=1:1",
				"-threads", "1", "-pix_fmt", "rgb24", "-f", "rawvideo", "-")
			wantFrames := cut + tc.fps
			if len(raw) != wantFrames*3 {
				t.Errorf("decoded %d frames, want %d", len(raw)/3, wantFrames)
			}
			for i := 0; i < len(raw)/3; i++ {
				r, b := raw[3*i], raw[3*i+2]
				if (i < cut && (b < 220 || r > 30)) || (i >= cut && (r < 220 || b > 30)) {
					t.Fatalf("wrong decoded image at frame %d (%0.6fs), want cut at frame %d, RGB %v", i, float64(i)/float64(tc.fps), cut, raw[3*i:3*i+3])
				}
			}
			meta := run("ffprobe", "-v", "error", "-show_streams", "-of", "json", out)
			var tracks struct {
				Streams []struct {
					Kind     string `json:"codec_type"`
					Duration string `json:"duration"`
				}
			}
			if err := json.Unmarshal(meta, &tracks); err != nil || len(tracks.Streams) != 2 {
				t.Fatalf("stream metadata: %s (%v)", meta, err)
			}
			for _, track := range tracks.Streams {
				var secs float64
				if _, err := fmt.Sscan(track.Duration, &secs); err != nil || math.Abs(secs-float64(wantFrames)/float64(tc.fps)) > .025 {
					t.Errorf("%s duration %s differs from %d-frame timeline", track.Kind, track.Duration, wantFrames)
				}
			}
			audio := run("ffmpeg", "-v", "error", "-i", out, "-map", "0:a:0", "-ac", "1", "-ar", "48000", "-f", "s16le", "-")
			rms := func(start int) float64 {
				var square float64
				for i := start; i < start+2400; i++ {
					x := float64(int16(binary.LittleEndian.Uint16(audio[2*i:])))
					square += x * x
				}
				return math.Sqrt(square / 2400)
			}
			if cut > 0 && rms(43200) > 6 {
				t.Errorf("hold should still be silent before one second")
			}
			if rms(48000*cut/tc.fps+4800) < 500 {
				t.Errorf("moving clip lost audio after the cut")
			}
		})
	}
}
