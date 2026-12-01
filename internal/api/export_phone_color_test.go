package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestExportPhoneColorMatchesSDRReference(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	for _, fixture := range []struct {
		name, primaries, transfer, matrix string
		hdr                               bool
	}{
		{"PQ", "bt2020", "smpte2084", "bt2020nc", true},
		{"HLG", "bt2020", "arib-std-b67", "bt2020nc", true},
		{"BT2020-SDR", "bt2020", "bt2020-10", "bt2020nc", false},
		{"P3-SDR", "smpte432", "iec61966-2-1", "bt709", false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			original := filepath.Join(data, "phone.mp4")
			s3FFmpeg(t, "-f", "lavfi", "-i", "smptehdbars=size=320x180:rate=30:duration=0.4",
				"-vf", "zscale=primariesin=bt709:transferin=bt709:matrixin=bt709:primaries="+fixture.primaries+
					":transfer="+fixture.transfer+":matrix="+fixture.matrix+":npl=100,format=yuv420p10le",
				"-c:v", "libx265", "-x265-params", "pools=1:frame-threads=1:log-level=error", "-threads:v", "1",
				"-colorspace", fixture.matrix, "-color_primaries", fixture.primaries, "-color_trc", fixture.transfer, original)
			reference := filepath.Join(data, "ref-bt709.mp4")
			filter := "zscale=primaries=bt709:transfer=bt709:matrix=bt709:range=limited,format=yuv420p"
			if fixture.hdr {
				filter = "zscale=transfer=linear:npl=100,tonemap=tonemap=hable:desat=0," + filter
			}
			s3FFmpeg(t, "-i", original, "-vf", filter, "-c:v", "libx264", "-crf", "12", "-threads:v", "1", reference)

			s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
			project, err := st.CreateProject("手机色卡")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetAspectRatio(project.ID, "16:9"); err != nil {
				t.Fatal(err)
			}
			audio := false
			for i, path := range []string{original, original, reference} {
				src, err := st.CreateSource(project.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				hash, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				meta := store.SourceMeta{Status: "ready", Width: 320, Height: 180, Fps: 30, DurationSec: 0.4, HasAudio: &audio, ContentHash: hash}
				if i < 2 {
					meta.IsHDR, meta.Proxy720 = fixture.hdr, reference
				}
				if err := st.UpdateSourceMeta(src.ID, meta); err != nil {
					t.Fatal(err)
				}
				clip, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 12, 30)
				if err != nil {
					t.Fatal(err)
				}
				if i == 1 {
					if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
						t.Fatal(err)
					}
				}
			}
			client := historyTestClient(t, srv)
			url := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID)
			for _, fallback := range []bool{false, true} {
				if fallback {
					if err := os.Rename(original, original+".offline"); err != nil {
						t.Fatal(err)
					}
				}
				code, body := historyRequest(t, client, http.MethodPost, url, fmt.Sprintf(`{"resolution":"480p","allow_proxy_fallback":%t}`, fallback))
				var started expState
				if code != http.StatusAccepted || json.Unmarshal(body, &started) != nil {
					t.Fatalf("start export: %d %s", code, body)
				}
				if !s.WaitBackgroundTimeout(25 * time.Second) {
					t.Fatal("export did not finish")
				}
				row, err := st.GetExport(started.ExportID)
				if err != nil || row == nil || row.Status != "done" {
					t.Fatalf("export = %+v (%v)", row, err)
				}
				out := filepath.Join(data, "export", filepath.Base(row.File))
				meta, err := media.ProbeMetadata(t.Context(), "ffprobe", out)
				if err != nil || meta.Codec != "h264" || meta.FrameCount != 36 {
					t.Fatalf("wrong output codec or frame count: %+v (%v)", meta, err)
				}
				sdr := s3RGB(t, out, "1")
				for _, sample := range []string{"0.2", "0.6"} {
					diff := meanPhoneChartDifference(s3RGB(t, out, sample), sdr)
					t.Logf("fallback=%t sample=%s maximum mean RGB difference=%d", fallback, sample, diff)
					if diff > 4 {
						t.Errorf("fallback=%t sample=%s mean RGB difference = %d, want at most 4", fallback, sample, diff)
					}
				}
			}
		})
	}
}

func meanPhoneChartDifference(got, want []byte) int {
	var largest int
	for _, x := range []int{16, 26, 35, 44, 54, 63, 73, 84} {
		for channel := range 3 {
			var diff int
			for row := 20; row <= 28; row++ {
				for col := x - 4; col <= x+4; col++ {
					offset := (row*100+col)*3 + channel
					diff += int(got[offset]) - int(want[offset])
				}
			}
			largest = max(largest, (max(diff, -diff)+80)/81)
		}
	}
	return largest
}
