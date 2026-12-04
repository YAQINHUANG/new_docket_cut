package api

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestReverseExportPreservesBT709Color(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	for _, colorRange := range []string{"tv", "pc"} {
		for _, adjusted := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/adjusted=%t", colorRange, adjusted), func(t *testing.T) {
				data := canonicalTransferTempDir(t)
				path := filepath.Join(data, "bt709.mp4")
				s3FFmpeg(t, "-f", "lavfi", "-i", "smptehdbars=size=640x360:rate=30:duration=1",
					"-vf", "scale=in_range=tv:out_range="+colorRange, "-c:v", "libx264", "-threads:v", "1",
					"-color_range", colorRange, "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", path)
				s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
				project, err := st.CreateProject("倒放色卡")
				if err != nil {
					t.Fatal(err)
				}
				src, err := st.CreateSource(project.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				audio := false
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 640, Height: 360, Fps: 30, DurationSec: 1, HasAudio: &audio}); err != nil {
					t.Fatal(err)
				}
				for _, reversed := range []bool{false, true} {
					clip, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30)
					if err != nil {
						t.Fatal(err)
					}
					if _, err := st.Exec("UPDATE clips SET reverse=? WHERE id=?", reversed, clip.ID); err != nil {
						t.Fatal(err)
					}
					if adjusted {
						if _, err := st.Exec("UPDATE clips SET brightness=0.05, contrast=1.1, saturation=0.85, temperature=0.2, tint=-0.1 WHERE id=?", clip.ID); err != nil {
							t.Fatal(err)
						}
					}
				}
				id := startPreparationExport(t, historyTestClient(t, srv), fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID))
				if !s.WaitBackgroundTimeout(30 * time.Second) {
					t.Fatal("export did not finish")
				}
				row, err := st.GetExport(id)
				if err != nil || row == nil || row.Status != "done" {
					t.Fatalf("export = %+v (%v)", row, err)
				}
				out := filepath.Join(data, "export", filepath.Base(row.File))
				meta, err := media.ProbeMetadata(t.Context(), "ffprobe", out)
				if err != nil || meta.Codec != "h264" || meta.FrameCount != 60 {
					t.Fatalf("wrong output codec or frame count: %+v (%v)", meta, err)
				}
				forward, reverse := s3RGB(t, out, "0.5"), s3RGB(t, out, "1.5")
				var maxDifference int
				for _, center := range [][2]int{{16, 24}, {26, 24}, {35, 24}, {44, 24}, {54, 24}, {63, 24}, {73, 24}, {84, 24}, {20, 67}, {80, 80}} {
					for channel := range 3 {
						var diff int
						for y := center[1] - 4; y <= center[1]+4; y++ {
							for x := center[0] - 4; x <= center[0]+4; x++ {
								offset := (y*100+x)*3 + channel
								diff += int(forward[offset]) - int(reverse[offset])
							}
						}
						maxDifference = max(maxDifference, (max(diff, -diff)+80)/81)
					}
				}
				if maxDifference > 2 {
					t.Errorf("reverse changed mean color by up to %d levels, want at most 2", maxDifference)
				} else {
					t.Logf("maximum mean channel difference: %d / 255", maxDifference)
				}
			})
		}
	}
}
