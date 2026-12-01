package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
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

func TestExportRetriesColorProbeOrFailsBeforeEncoding(t *testing.T) {
	data := canonicalTransferTempDir(t)
	original, reference := filepath.Join(data, "phone.mp4"), filepath.Join(data, "sdr.mp4")
	makePhoneColorChart(t, original, "bt2020", "bt2020-10", "bt2020nc", "")
	renderPhoneSDRReference(t, original, reference, false)
	for _, persistent := range []bool{false, true} {
		t.Run(fmt.Sprintf("persistent_failure_%t", persistent), func(t *testing.T) {
			ffprobe := "ffprobe"
			if persistent {
				ffprobe = filepath.Join(data, "unavailable-ffprobe")
			}
			var attempts atomic.Int32
			s, srv, st := rc1MediaServer(t, Deps{
				DataDir: canonicalTransferTempDir(t), MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: ffprobe,
				ProbeFn: func(ctx context.Context, _, path string) (media.Meta, error) {
					if path == original && (attempts.Add(1) == 1 || persistent) {
						return media.Meta{}, errors.New("temporary read error: " + path)
					}
					return media.ProbeMetadata(ctx, "ffprobe", path)
				},
			})
			p, err := st.CreateProject("导出色彩探测")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetAspectRatio(p.ID, "16:9"); err != nil {
				t.Fatal(err)
			}
			for _, path := range []string{original, reference} {
				src, err := st.CreateSource(p.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				hash, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				audio := false
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 320, Height: 180, Fps: 30,
					DurationSec: 0.4, HasAudio: &audio, ContentHash: hash}); err != nil {
					t.Fatal(err)
				}
				if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 12, 30); err != nil {
					t.Fatal(err)
				}
			}
			client := historyTestClient(t, srv)
			url := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
			code, body := historyRequest(t, client, http.MethodPost, url, `{"resolution":"480p"}`)
			if code != http.StatusAccepted || !s.WaitBackgroundTimeout(25*time.Second) {
				t.Fatalf("start export: %d %s", code, body)
			}
			row, err := st.GetLastExport(p.ID)
			if err != nil || row == nil || attempts.Load() == 0 {
				t.Fatalf("missing export or probe attempt: %+v (%v)", row, err)
			}
			if persistent {
				if row.Status != "failed" || row.File != "" || row.ErrorCode != ExportErrProbe ||
					!strings.Contains(row.LastError, "无法确认") || strings.Contains(row.LastError, original) {
					t.Fatalf("unreadable color parameters must fail before publication: %+v", row)
				}
				return
			}
			if row.Status != "done" {
				t.Fatalf("transient probe error did not recover: %+v", row)
			}
			out := filepath.Join(s.d.DataDir, "export", filepath.Base(row.File))
			diff := meanPhoneChartDifference(s3RGB(t, out, "0.2"), s3RGB(t, out, "0.6"))
			t.Logf("max mean RGB difference after the first probe fails=%d", diff)
			if diff > 4 {
				t.Errorf("maximum mean RGB difference=%d, want at most 4", diff)
			}
		})
	}
}

func TestImportWithOneMissingPhoneColorTag(t *testing.T) {
	for _, fixture := range []struct {
		name, primaries, transfer, matrix, missing string
		hdr                                        bool
	}{
		{"PQ matrix", "bt2020", "smpte2084", "bt2020nc", "colorspace", true},
		{"HLG primaries", "bt2020", "arib-std-b67", "bt2020nc", "color_primaries", true},
		{"BT2020 SDR transfer", "bt2020", "bt2020-10", "bt2020nc", "color_trc", false},
		{"BT2020 SDR primaries", "bt2020", "bt2020-10", "bt2020nc", "color_primaries", false},
		{"P3 SDR transfer", "smpte432", "iec61966-2-1", "bt709", "color_trc", false},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			original, reference := filepath.Join(data, "partial.mp4"), filepath.Join(data, "reference.mp4")
			complete := filepath.Join(data, "all-tags.mp4")
			makePhoneColorChart(t, original, fixture.primaries, fixture.transfer, fixture.matrix, fixture.missing)
			makePhoneColorChart(t, complete, fixture.primaries, fixture.transfer, fixture.matrix, "")
			renderPhoneSDRReference(t, complete, reference, fixture.hdr)
			s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
			project, err := st.CreateProject("手机色彩标签缺失")
			if err != nil {
				t.Fatal(err)
			}
			client := historyTestClient(t, srv)
			base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
			s3Edit(t, client, base, http.MethodPost, "/sources/import", fmt.Sprintf(`{"path":%q}`, original), http.StatusAccepted)
			if !s.WaitImportsTimeout(20 * time.Second) {
				t.Fatal("import did not finish")
			}
			sources, err := st.ListSources(project.ID)
			if err != nil || len(sources) != 1 || sources[0].Status != "ready" || sources[0].FrameCount != 12 || sources[0].IsHDR != fixture.hdr {
				t.Fatalf("partial tags prevented import or changed metadata: %+v (%v)", sources, err)
			}
			want := s3RGB(t, reference, "0.2")
			for _, proxy := range []string{sources[0].ProxyPath, sources[0].Proxy480} {
				meta, err := media.ProbeMetadata(t.Context(), "ffprobe", proxy)
				if err != nil || meta.FrameCount != 12 || math.Abs(meta.DurationSec-0.4) > 0.04 || !meta.HasAudio {
					t.Fatalf("proxy lost frames or audio: %+v (%v)", meta, err)
				}
				diff := meanPhoneChartDifference(s3RGB(t, proxy, "0.2"), want)
				t.Logf("%dx%d proxy maximum mean RGB difference=%d", meta.Width, meta.Height, diff)
				if diff > 4 {
					t.Errorf("proxy maximum mean RGB difference=%d, want at most 4", diff)
				}
			}
		})
	}
}

func makePhoneColorChart(t *testing.T, path, primaries, transfer, matrix, missing string) {
	t.Helper()
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("requires %s", bin)
		}
	}
	filter := "zscale=primariesin=bt709:transferin=bt709:matrixin=bt709:primaries=" + primaries +
		":transfer=" + transfer + ":matrix=" + matrix + ":npl=100,format=yuv420p10le"
	if missing != "" {
		filter += ",setparams=" + missing + "=unknown"
	}
	args := []string{"-f", "lavfi", "-i", "smptehdbars=size=320x180:rate=30:duration=0.4",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=0.4",
		"-vf", filter,
		"-c:v", "libx265", "-x265-params", "pools=1:frame-threads=1:log-level=error", "-threads:v", "1",
		"-c:a", "aac"}
	for _, tag := range []struct{ flag, value string }{{"colorspace", matrix}, {"color_primaries", primaries}, {"color_trc", transfer}} {
		if tag.flag == missing {
			tag.value = "unknown"
		}
		args = append(args, "-"+tag.flag, tag.value)
	}
	s3FFmpeg(t, append(args, path)...)
	if missing != "" {
		field := map[string]string{"colorspace": "color_space", "color_trc": "color_transfer", "color_primaries": "color_primaries"}[missing]
		out, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0", "-show_entries",
			"stream="+field, "-of", "default=nw=1:nk=1", path).Output()
		if err != nil || strings.TrimSpace(string(out)) != "unknown" {
			t.Fatalf("fixture needs a missing %s, got %q (%v)", field, out, err)
		}
	}
}

func renderPhoneSDRReference(t *testing.T, path, out string, hdr bool) {
	t.Helper()
	filter := "primaries=bt709:transfer=bt709:matrix=bt709:range=limited,format=yuv420p"
	if hdr {
		filter = "transfer=linear:npl=100,tonemap=tonemap=hable:desat=0,zscale=" + filter
	}
	s3FFmpeg(t, "-i", path, "-vf", "zscale="+filter, "-c:v", "libx264", "-crf", "12", "-threads:v", "1", out)
}
