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

func TestColorProbeAcceptsLosslessContainerTrims(t *testing.T) {
	data := t.TempDir()
	for _, encoder := range []string{"libx264", "libx265"} {
		input := filepath.Join(data, encoder+".mp4")
		args := []string{"-f", "lavfi", "-i", "testsrc2=s=160x90:r=30:d=8",
			"-c:v", encoder, "-threads:v", "1", "-g", "240", "-bf", "0",
			"-pix_fmt", "yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709"}
		if encoder == "libx265" {
			args = append(args, "-x265-params", "pools=1:frame-threads=1:log-level=error")
		}
		s3FFmpeg(t, append(args, input)...)
		for _, container := range []string{"mp4", "mov"} {
			t.Run(encoder+"/"+container, func(t *testing.T) {
				trimmed := filepath.Join(data, encoder+"-trimmed."+container)
				s3FFmpeg(t, "-ss", "4", "-i", input, "-t", "2", "-c", "copy", trimmed)
				// Decode one visible frame independently to check the fixture.
				if out, err := exec.CommandContext(t.Context(), "ffmpeg", "-v", "error", "-i", trimmed, "-frames:v", "1", "-f", "framemd5", "-").Output(); err != nil || !strings.Contains(string(out), "0,          0,") {
					t.Fatalf("trimmed fixture must decode: %v %s", err, out)
				}
				if meta, err := media.ProbeImportMetadata(t.Context(), "ffprobe", trimmed); err != nil || meta.Width != 160 {
					t.Errorf("import and relink must accept a valid lossless trim: %+v (%v)", meta, err)
				}
				if meta, err := media.ProbeRenderMetadata(t.Context(), "ffprobe", trimmed); err != nil || meta.Width != 160 {
					t.Errorf("export must probe a valid lossless trim: %+v (%v)", meta, err)
				}
			})
		}
	}
}

func TestExportUsesHDRColorAfterTrimmingSDRIntro(t *testing.T) {
	for _, format := range []string{"yuv420p10le", "yuv420p"} {
		t.Run(format, func(t *testing.T) { testExportColorAndAudioAcrossChange(t, format) })
	}
}

func testExportColorAndAudioAcrossChange(t *testing.T, sdrFormat string) {
	t.Helper()
	data := canonicalTransferTempDir(t)
	sdr, hdr := filepath.Join(data, "intro.hevc"), filepath.Join(data, "part.hevc")
	for _, tc := range []struct{ path, primaries, transfer, matrix, format string }{
		{sdr, "bt709", "bt709", "bt709", sdrFormat}, {hdr, "bt2020", "smpte2084", "bt2020nc", "yuv420p10le"},
	} {
		s3FFmpeg(t, "-f", "lavfi", "-i", "smptehdbars=s=320x180:r=30:d=1", "-vf",
			"zscale=primariesin=bt709:transferin=bt709:matrixin=bt709:primaries="+tc.primaries+
				":transfer="+tc.transfer+":matrix="+tc.matrix+":npl=100,format="+tc.format,
			"-c:v", "libx265", "-bf", "0", "-g", "30", "-threads:v", "1", "-x265-params", "pools=1:frame-threads=1:log-level=error:repeat-headers=1",
			"-color_primaries", tc.primaries, "-color_trc", tc.transfer, "-colorspace", tc.matrix, tc.path)
	}
	byteStreams := []byte{}
	for _, path := range []string{sdr, hdr} {
		part, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		byteStreams = append(byteStreams, part...)
	}
	bitstream := filepath.Join(data, "both.hevc")
	if err := os.WriteFile(bitstream, byteStreams, 0o600); err != nil {
		t.Fatal(err)
	}
	mixed := filepath.Join(data, "both.mp4")
	s3FFmpeg(t, "-fflags", "+genpts", "-r", "30", "-i", bitstream,
		"-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "copy", "-c:a", "aac", mixed)
	reference := filepath.Join(data, "reference.mp4")
	renderPhoneSDRReference(t, hdr, reference, true)
	frames := s3FFmpeg(t, "-i", mixed, "-map", "0:v", "-f", "framemd5", "-")
	if strings.Count(string(frames), "0,") < 60 {
		t.Fatal("fixture must contain both independently encoded sections")
	}

	for _, mode := range []string{"HDR only", "two clips", "one clip across change", "reverse across change"} {
		t.Run(mode, func(t *testing.T) {
			s, srv, st := rc1MediaServer(t, Deps{DataDir: t.TempDir(), MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
			project, err := st.CreateProject("同一素材的 SDR 和 HDR 段")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetAspectRatio(project.ID, "16:9"); err != nil {
				t.Fatal(err)
			}
			src, err := st.CreateSource(project.ID, mixed)
			if err != nil {
				t.Fatal(err)
			}
			digest, err := media.ContentHash(mixed)
			if err != nil {
				t.Fatal(err)
			}
			hasAudio := true
			if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 320, Height: 180, Fps: 30,
				DurationSec: 2, FrameCount: 60, ContentHash: digest, HasAudio: &hasAudio}); err != nil {
				t.Fatal(err)
			}
			at, tail, start, wantFrames := "0.5", "0.88", 30, int64(30)
			if mode != "HDR only" {
				at, tail, start, wantFrames = "1.5", "1.88", 0, 60
			}
			if mode == "two clips" {
				if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
					t.Fatal(err)
				}
				start = 30
			}
			clip, err := st.AppendClipWithFPS(project.ID, src.ID, start, 60, 30)
			if err != nil {
				t.Fatal(err)
			}
			if mode == "reverse across change" {
				at = "0.5"
				if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
					t.Fatal(err)
				}
			}
			client := historyTestClient(t, srv)
			endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID)
			status, body := historyRequest(t, client, http.MethodPost, endpoint, `{"resolution":"480p"}`)
			if status != http.StatusAccepted || !s.WaitBackgroundTimeout(25*time.Second) {
				t.Fatalf("export returned %d %s", status, body)
			}
			row, err := st.GetLastExport(project.ID)
			if err != nil || row == nil || row.Status != "done" {
				t.Fatalf("output did not complete: %+v (%v)", row, err)
			}
			out := filepath.Join(s.d.DataDir, "export", filepath.Base(row.File))
			if meta, err := media.Probe(t.Context(), "ffprobe", out); err != nil || meta.FrameCount != wantFrames {
				t.Fatalf("expected %d exported frames: %d (%v)", wantFrames, meta.FrameCount, err)
			}
			delta := meanPhoneChartDifference(s3RGB(t, out, at), s3RGB(t, reference, "0.5"))
			t.Logf("HDR clip difference from the independent SDR reference: %d RGB levels", delta)
			if delta > 4 {
				t.Errorf("HDR clip differs from an independent SDR reference by %d RGB levels", delta)
			}
			for _, sample := range []string{"0.1", tail} {
				if rms := s3RMS(t, out, sample, "0.08"); rms < 1000 {
					t.Errorf("recorded audio at %s s must survive export, RMS %.0f", sample, rms)
				}
			}
		})
	}
}

func TestExportVFRKeepsTheVisibleFrameAtCut(t *testing.T) {
	library := t.TempDir()
	for _, codec := range []string{"libx264", "libx265"} {
		path := filepath.Join(library, codec+".mp4")
		args := []string{"-f", "lavfi", "-i", "color=red:s=160x90:r=1:d=3", "-vf",
			"drawbox=c=blue:t=fill:enable='gte(n,1)',setpts='if(eq(N,0),0,if(eq(N,1),4,6))/TB'",
			"-fps_mode", "vfr", "-c:v", codec, "-threads:v", "1", "-g", "12", "-bf", "0"}
		if codec == "libx265" {
			args = append(args, "-x265-params", "pools=1:frame-threads=1:log-level=error")
		}
		s3FFmpeg(t, append(args, path)...)
		for _, tc := range []struct {
			name       string
			start, end int
			reverse    bool
		}{
			{"static interval", 30, 60, false}, {"reverse static interval", 30, 60, true}, {"near the change", 105, 144, false},
		} {
			t.Run(codec+"/"+tc.name, func(t *testing.T) {
				s, srv, st := rc1MediaServer(t, Deps{DataDir: t.TempDir(), MediaRoots: []string{library}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
				p, err := st.CreateProject("变帧率录屏选帧")
				if err != nil {
					t.Fatal(err)
				}
				if err := st.SetAspectRatio(p.ID, "16:9"); err != nil {
					t.Fatal(err)
				}
				src, err := st.CreateSource(p.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				digest, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 160, Height: 90, Fps: 30, DurationSec: 7,
					ContentHash: digest}); err != nil {
					t.Fatal(err)
				}
				clip, err := st.AppendClipWithFPS(p.ID, src.ID, tc.start, tc.end, 30)
				if err != nil {
					t.Fatal(err)
				}
				if tc.reverse {
					if _, err := st.Exec("UPDATE clips SET reverse=1 WHERE id=?", clip.ID); err != nil {
						t.Fatal(err)
					}
				}
				endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
				code, body := historyRequest(t, historyTestClient(t, srv), http.MethodPost, endpoint, `{"resolution":"480p"}`)
				if code != http.StatusAccepted || !s.WaitBackgroundTimeout(25*time.Second) {
					t.Fatalf("export %d %s", code, body)
				}
				row, err := st.GetLastExport(p.ID)
				if err != nil || row == nil || row.Status != "done" {
					t.Fatalf("cut must render the frame visible at its beginning: %+v (%v)", row, err)
				}
				out := filepath.Join(s.d.DataDir, "export", filepath.Base(row.File))
				if meta, err := media.Probe(t.Context(), "ffprobe", out); err != nil || meta.FrameCount != int64(tc.end-tc.start) {
					t.Fatalf("VFR clip must preserve project frame count: %+v (%v)", meta, err)
				}
				s3AssertColor(t, s3RGB(t, out, "0.2"), 50, 50, "red")
				if tc.name == "near the change" {
					s3AssertColor(t, s3RGB(t, out, "0.7"), 50, 50, "blue")
				} else {
					s3AssertColor(t, s3RGB(t, out, "0.7"), 50, 50, "red")
				}
			})
		}
	}
}

func TestExportUsesFrameColorAndWritesCompleteRec709(t *testing.T) {
	for _, tc := range []struct {
		name, primaries, transfer, matrix, codec string
		hideStreamHDR                            bool
	}{
		{"HLG with misleading stream tags", "bt2020", "arib-std-b67", "bt2020nc", "libx264", true},
		{"PQ with misleading stream tags", "bt2020", "smpte2084", "bt2020nc", "libx265", true},
		{"BT601", "smpte170m", "smpte170m", "smpte170m", "libx264", false},
		{"sRGB", "bt709", "iec61966-2-1", "bt709", "libx264", false},
		{"BT470 transfer with BT709 matrix", "bt709", "bt470bg", "bt709", "libx264", false},
		{"SMPTE 240M SDR", "smpte240m", "smpte240m", "smpte240m", "libx264", false},
		{"untagged H264", "", "", "", "libx264", false},
		{"untagged HEVC", "", "", "", "libx265", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := canonicalTransferTempDir(t)
			input := filepath.Join(data, "input.mp4")
			ffprobe := "ffprobe"
			paths := []string{input}
			if tc.primaries == "" {
				s3FFmpeg(t, "-f", "lavfi", "-i", "smptehdbars=size=320x180:rate=30:duration=0.4",
					"-c:v", "libx264", "-threads:v", "1", input)
			} else {
				makePhoneColorChart(t, input, tc.primaries, tc.transfer, tc.matrix, "")
				reference := filepath.Join(data, "reference.mp4")
				renderPhoneSDRReference(t, input, reference, tc.hideStreamHDR)
				paths = append(paths, reference)
			}
			if tc.hideStreamHDR {
				// The media's decoded frames retain their real tags. A wrapper
				// models a stream header reporting contradictory SDR values.
				ffprobe = filepath.Join(data, "ffprobe-conflicting-stream")
				if err := os.WriteFile(ffprobe, []byte(`#!/bin/sh
case " $* " in
    *" -show_streams "*) ffprobe "$@" | sed -E 's/("color_(space|transfer|primaries)":[ ]*)"[^"]+"/\1"bt709"/g' ;;
    *) exec ffprobe "$@" ;;
esac
`), 0o700); err != nil {
					t.Fatal(err)
				}
				d, err := exec.CommandContext(t.Context(), ffprobe, "-v", "error", "-show_streams", "-of", "json", input).Output()
				if err != nil || !strings.Contains(string(d), `"color_transfer": "bt709"`) {
					t.Fatalf("need a misleading SDR stream header: %v %s", err, d)
				}
				d, err = exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0",
					"-read_intervals", "%+#32", "-show_frames", "-show_entries", "frame=color_transfer",
					"-of", "default=nw=1:nk=1", input).Output()
				if err != nil || !strings.Contains(string(d), tc.transfer) {
					t.Fatalf("expected actual HDR frame metadata: %v %s", err, d)
				}
			}
			s, srv, st := rc1MediaServer(t, Deps{DataDir: data, MediaRoots: []string{data}, FFmpegBin: "ffmpeg", FFprobe: ffprobe})
			project, err := st.CreateProject("色彩探测和标签")
			if err != nil {
				t.Fatal(err)
			}
			if err := st.SetAspectRatio(project.ID, "16:9"); err != nil {
				t.Fatal(err)
			}
			for _, path := range paths {
				src, err := st.CreateSource(project.ID, path)
				if err != nil {
					t.Fatal(err)
				}
				hash, err := media.ContentHash(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Status: "ready", Width: 320, Height: 180,
					Fps: 30, DurationSec: 0.4, ContentHash: hash}); err != nil {
					t.Fatal(err)
				}
				if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 12, 30); err != nil {
					t.Fatal(err)
				}
			}
			client := historyTestClient(t, srv)
			endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID)
			status, body := historyRequest(t, client, http.MethodPost, endpoint, fmt.Sprintf(`{"resolution":"480p","vcodec":%q}`, tc.codec))
			if status != http.StatusAccepted || !s.WaitBackgroundTimeout(25*time.Second) {
				t.Fatalf("export returned %d %s", status, body)
			}
			row, err := st.GetLastExport(project.ID)
			if err != nil || row.Status != "done" {
				t.Fatalf("output did not complete: %+v (%v)", row, err)
			}
			out := filepath.Join(data, "export", filepath.Base(row.File))
			raw, err := exec.CommandContext(t.Context(), "ffprobe", "-v", "error", "-select_streams", "v:0",
				"-show_entries", "stream=color_range,color_primaries,color_transfer,color_space,codec_tag_string", "-of", "json", out).Output()
			var metadata struct{ Streams []map[string]string }
			if err != nil || json.Unmarshal(raw, &metadata) != nil || len(metadata.Streams) != 1 {
				t.Fatalf("could not read output color tags: %v %s", err, raw)
			}
			for tag, expect := range map[string]string{"color_range": "tv", "color_primaries": "bt709", "color_transfer": "bt709", "color_space": "bt709"} {
				if got := metadata.Streams[0][tag]; got != expect {
					t.Errorf("%s = %q, want %q", tag, got, expect)
				}
			}
			if tc.codec == "libx265" && metadata.Streams[0]["codec_tag_string"] != "hvc1" {
				t.Errorf("HEVC output must retain hvc1: %s", raw)
			}
			if len(paths) == 2 {
				delta := meanPhoneChartDifference(s3RGB(t, out, "0.2"), s3RGB(t, out, "0.6"))
				t.Logf("maximum mean RGB difference=%d", delta)
				if delta > 4 {
					t.Errorf("maximum mean RGB difference=%d, want at most 4", delta)
				}
			}
		})
	}
}
