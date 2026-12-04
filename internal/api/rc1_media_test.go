package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

func rc1MediaServer(t *testing.T, deps Deps) (*server, *httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "rc1.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hash, err := bcrypt.GenerateFromPassword([]byte("history-test"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	deps.Store = st
	deps.Auth = auth.New("admin", string(hash))
	deps.SessionLocker = session.New()
	deps.FPS = 30
	s, handler := NewWithServer(deps)
	t.Cleanup(func() {
		s.BeginShutdown()
		if !s.WaitImportsTimeout(10*time.Second) || !s.WaitBackgroundTimeout(10*time.Second) {
			t.Error("后台任务未退出")
		}
	})
	httpServer := httptest.NewServer(handler)
	t.Cleanup(httpServer.Close)
	return s, httpServer, st
}

func TestExportRejectsUnknownAudioAfterProbeFailure(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "source.mp4")
	if err := os.WriteFile(path, []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, srv, st := rc1MediaServer(t, Deps{
		DataDir: root, MediaRoots: []string{root}, FFmpegBin: "unused-ffmpeg",
		ProbeFn: func(context.Context, string, string) (media.Meta, error) {
			return media.Meta{}, errors.New("fixture probe failure: " + path)
		},
	})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("原片音频未知")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(project.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{Width: 640, Height: 360, Fps: 30, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	status, body := historyRequest(t, client, http.MethodPost, fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID), "{}")
	if status != http.StatusInternalServerError || !strings.Contains(string(body), "无法确认原视频是否有声音") || strings.Contains(string(body), path) {
		t.Fatalf("expected a clear, sanitized error, got %d %s", status, body)
	}
	exports, err := st.ListExports(project.ID)
	if err != nil || len(exports) != 0 {
		t.Fatalf("unexpected export records %+v (%v)", exports, err)
	}
}

func TestLegacyExportChecksQuickHashBeforeUsingOriginal(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is required for the export regression", bin)
		}
	}
	data := canonicalTransferTempDir(t)
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("旧项目原片被替换")
	if err != nil {
		t.Fatal(err)
	}
	original := filepath.Join(data, "original.mp4")
	replacement := filepath.Join(data, "replacement.mp4")
	makeVideo := func(path, color string) {
		t.Helper()
		s3FFmpeg(t, "-f", "lavfi", "-i", "color=c="+color+":s=160x90:r=30:d=1.5",
			"-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", path)
	}
	makeVideo(original, "red")
	makeVideo(replacement, "blue")
	hash, err := media.QuickHash(original)
	if err != nil {
		t.Fatal(err)
	}
	red, err := os.ReadFile(original)
	if err != nil {
		t.Fatal(err)
	}
	proxy := filepath.Join(data, "proxy", "legacy.mp4")
	s1Write(t, proxy, string(red))
	src, err := st.CreateSource(project.ID, original)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{
		QuickHash: hash, Width: 160, Height: 90, Fps: 30, DurationSec: 1.5, Proxy720: proxy, Status: "ready",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(project.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	endpoint := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, project.ID)
	check := func(wantMissing, wantFallback int) {
		t.Helper()
		status, body := historyRequest(t, client, http.MethodGet, endpoint+"/check", "")
		var result struct {
			Missing       int  `json:"missing"`
			FallbackProxy int  `json:"fallback_proxy"`
			OK            bool `json:"ok"`
		}
		if status != http.StatusOK || json.Unmarshal(body, &result) != nil ||
			result.Missing != wantMissing || result.FallbackProxy != wantFallback || result.OK != (wantMissing == 0) {
			t.Errorf("unexpected preflight for the legacy original: %d %s", status, body)
		}
	}
	check(0, 0)
	if err := os.Rename(replacement, original); err != nil {
		t.Fatal(err)
	}
	check(0, 1)
	run := func(parameters string) *store.Export {
		t.Helper()
		status, body := historyRequest(t, client, http.MethodPost, endpoint, parameters)
		var receipt expState
		if status != http.StatusAccepted || json.Unmarshal(body, &receipt) != nil || receipt.ExportID <= 0 {
			t.Fatalf("export did not queue: %d %s", status, body)
		}
		if !s.WaitBackgroundTimeout(15 * time.Second) {
			t.Fatal("export did not reach a terminal state")
		}
		row, err := st.GetExport(receipt.ExportID)
		if err != nil || row == nil {
			t.Fatalf("missing export outcome: %+v (%v)", row, err)
		}
		return row
	}
	unconfirmed := run(`{"resolution":"480p"}`)
	if unconfirmed.Status == "done" {
		// Capture which video the retired path actually rendered.
		s3AssertColor(t, s3RGB(t, filepath.Join(data, "export", filepath.Base(unconfirmed.File)), "0.25"), 50, 50, "blue")
	}
	if unconfirmed.Status != "failed" || unconfirmed.ErrorCode != "proxy_consent_required" || unconfirmed.File != "" {
		t.Errorf("replacement was not blocked before using a proxy: %+v", unconfirmed)
	}
	confirmed := run(`{"resolution":"480p","allow_proxy_fallback":true}`)
	if confirmed.Status != "done" || confirmed.File == "" {
		t.Fatalf("confirmed legacy proxy export failed: %+v", confirmed)
	}
	s3AssertColor(t, s3RGB(t, filepath.Join(data, "export", filepath.Base(confirmed.File)), "0.25"), 50, 50, "red")
	if err := os.Remove(proxy); err != nil {
		t.Fatal(err)
	}
	check(1, 0)
	noProxy := run(`{"resolution":"480p","allow_proxy_fallback":true}`)
	if noProxy.Status != "failed" || noProxy.ErrorCode != "source_changed" || noProxy.File != "" {
		t.Errorf("expected the replaced original to require relinking: %+v", noProxy)
	}
}

func TestExportUsesVerifiedOriginalDespiteCorruptProxy(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for real media export: %v", bin, err)
		}
	}
	data := canonicalTransferTempDir(t)
	path := filepath.Join(data, "original.mp4")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=160x90:r=30:d=2", "-f", "lavfi", "-i", "sine=f=440:d=2",
		"-c:v", "libx264", "-threads:v", "1", "-pix_fmt", "yuv420p", "-c:a", "aac", path)
	contentHash, err := media.ContentHash(path)
	if err != nil {
		t.Fatal(err)
	}
	proxy := filepath.Join(data, "proxy", "1.mp4")
	quickHash, err := media.QuickHash(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	s1Write(t, proxy, "corrupt proxy")
	s, srv, st := rc1MediaServer(t, Deps{DataDir: data, FFmpegBin: "ffmpeg", FFprobe: "ffprobe"})
	p, err := st.CreateProject("尚未记录音轨")
	if err != nil {
		t.Fatal(err)
	}
	src, err := st.CreateSource(p.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(src.ID, store.SourceMeta{ContentHash: contentHash, QuickHash: quickHash, FileSize: info.Size(),
		FileModTimeNS: info.ModTime().UnixNano(), Width: 160, Height: 90, Fps: 30, DurationSec: 2, Proxy720: proxy, Status: "ready"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.AppendClipWithFPS(p.ID, src.ID, 0, 30, 30); err != nil {
		t.Fatal(err)
	}
	mtime := info.ModTime().Add(time.Minute)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	client := historyTestClient(t, srv)
	exportURL := fmt.Sprintf("%s/api/projects/%d/export", srv.URL, p.ID)
	for _, proxyPresent := range []bool{true, false} {
		if !proxyPresent {
			if err := os.Rename(proxy, proxy+".hidden"); err != nil {
				t.Fatal(err)
			}
		}
		code, body := historyRequest(t, client, http.MethodGet, exportURL+"/check", "")
		var result struct {
			OK       bool `json:"ok"`
			Fallback int  `json:"fallback_proxy"`
		}
		if code != http.StatusOK || json.Unmarshal(body, &result) != nil || !result.OK || result.Fallback != 0 {
			t.Errorf("a timestamp change must accept the same original (proxy present=%t): %d %s", proxyPresent, code, body)
		}
	}
	if err := os.Rename(proxy+".hidden", proxy); err != nil {
		t.Fatal(err)
	}
	code, body := historyRequest(t, client, http.MethodPost, exportURL, `{"resolution":"480p"}`)
	var receipt expState
	if code != http.StatusAccepted || json.Unmarshal(body, &receipt) != nil || receipt.ExportID <= 0 {
		t.Fatalf("export should accept the available original: %d %s", code, body)
	}
	if !s.WaitBackgroundTimeout(15 * time.Second) {
		t.Fatal("export did not finish")
	}
	row, err := st.GetExport(receipt.ExportID)
	if err != nil || row == nil || row.Status != "done" || row.File == "" {
		t.Fatalf("expected successful export from the original: %+v (%v)", row, err)
	}
	out := filepath.Join(data, "export", filepath.Base(row.File))
	meta, err := media.Probe(t.Context(), "ffprobe", out)
	if err != nil || !meta.HasAudio || meta.FrameCount != 30 || s3RMS(t, out, "0", "0.8") < 500 {
		t.Fatalf("expected original video and audible sound: %+v (%v)", meta, err)
	}
	s3AssertColor(t, s3RGB(t, out, "0.5"), 50, 50, "blue")
}

func TestBrowseProbeReturnsMKVHeadersWithoutCountingPackets(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is needed for real MKV metadata: %v", bin, err)
		}
	}
	root := t.TempDir()
	path := filepath.Join(root, "browse.mkv")
	s3FFmpeg(t, "-f", "lavfi", "-i", "color=c=blue:s=160x90:r=30:d=2", "-c:v", "libx264", "-threads:v", "1", path)
	_, srv, _ := rc1MediaServer(t, Deps{DataDir: root, MediaRoots: []string{root}, FFprobe: "ffprobe"})
	code, body := historyRequest(t, historyTestClient(t, srv), http.MethodGet, srv.URL+"/api/probe-file?path="+url.QueryEscape(path), "")
	var meta struct {
		Width, Height int
		FrameCount    int64   `json:"frame_count"`
		DurationSec   float64 `json:"duration_sec"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &meta) != nil || meta.Width != 160 || meta.Height != 90 || meta.DurationSec != 2 || meta.FrameCount != 0 {
		t.Errorf("browser metadata must return headers without counting MKV packets: %d %s", code, body)
	}
	if full, err := media.Probe(t.Context(), "ffprobe", path); err != nil || full.FrameCount != 60 {
		t.Errorf("import must still count the packets when required: %+v (%v)", full, err)
	}
}

func TestRC1LongMedia(t *testing.T) {
	if testing.Short() {
		t.Skip("需要真实运行 FFmpeg 处理长素材")
	}
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Fatalf("%s: %v", bin, err)
		}
	}
	const frames = 200 * 30
	root := t.TempDir()
	path := filepath.Join(root, "long-portrait.mp4")
	generate := []string{"-y", "-f", "lavfi", "-i", "color=c=blue:s=1080x1920:r=30:d=200",
		"-f", "lavfi", "-i", "sine=f=440:d=200", "-c:v", "libx264", "-preset", "ultrafast",
		"-threads:v", "2", "-pix_fmt", "yuv420p", "-c:a", "aac", "-movflags", "+faststart", path}
	if err := media.Run(t.Context(), "ffmpeg", generate); err != nil {
		t.Fatal(err)
	}

	var denyExportProbe atomic.Bool
	s, srv, st := rc1MediaServer(t, Deps{
		DataDir: filepath.Join(root, "data"), MediaRoots: []string{root}, FFmpegBin: "ffmpeg", FFprobe: "ffprobe",
		ProbeFn: func(ctx context.Context, ffprobe, in string) (media.Meta, error) {
			if denyExportProbe.Load() {
				return media.Meta{}, errors.New("fixture: export must use saved audio information")
			}
			return media.Probe(ctx, ffprobe, in)
		},
	})
	client := historyTestClient(t, srv)
	api := srv.URL + "/api"
	status, body := historyRequest(t, client, http.MethodGet, api+"/browse?path="+url.QueryEscape(root), "")
	if status != http.StatusOK || !strings.Contains(string(body), filepath.Base(path)) {
		t.Fatalf("browse: %d %s", status, body)
	}
	query := "?path=" + url.QueryEscape(path)
	start := time.Now()
	status, body = historyRequest(t, client, http.MethodGet, api+"/probe-file"+query, "")
	elapsed := time.Since(start)
	var info struct {
		FrameCount int     `json:"frame_count"`
		HasAudio   bool    `json:"has_audio"`
		Duration   float64 `json:"duration_sec"`
		Width      int
		Height     int
	}
	if err := json.Unmarshal(body, &info); err != nil || status != http.StatusOK || elapsed >= 2*time.Second ||
		info.FrameCount != frames || !info.HasAudio || info.Duration < 200 || info.Width != 1080 || info.Height != 1920 {
		t.Fatalf("long probe took %v: %d %s, %v", elapsed, status, body, err)
	}
	t.Logf("200 秒竖屏素材信息耗时 %v，共 %d 帧", elapsed, info.FrameCount)
	status, body = historyRequest(t, client, http.MethodGet, api+"/file-frame"+query, "")
	if status != http.StatusOK || len(body) < 2 || body[0] != 0xff || body[1] != 0xd8 {
		t.Fatalf("thumbnail status=%d, bytes=%d", status, len(body))
	}

	project, err := st.CreateProject("长素材导入")
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/projects/%d", api, project.ID)
	s3Edit(t, client, base, http.MethodPost, "/sources/import", fmt.Sprintf(`{"path":%q}`, path), http.StatusAccepted)
	if !s.WaitImportsTimeout(240 * time.Second) {
		t.Fatal("long import timed out")
	}
	sources, err := st.ListSources(project.ID)
	if err != nil || len(sources) != 1 || sources[0].Status != "ready" || sources[0].FrameCount != frames || sources[0].HasAudio == nil || !*sources[0].HasAudio {
		t.Fatalf("long import: %+v (%v)", sources, err)
	}

	denyExportProbe.Store(true)
	if _, err := st.AppendClipWithFPS(project.ID, sources[0].ID, 0, 60, 30); err != nil {
		t.Fatal(err)
	}
	s3Edit(t, client, base, http.MethodPost, "/export", `{"resolution":"480p","vcodec":"libx264"}`, http.StatusAccepted)
	if !s.WaitBackgroundTimeout(40 * time.Second) {
		t.Fatal("long-source export timed out")
	}
	exports, err := st.ListExports(project.ID)
	if err != nil || len(exports) != 1 || exports[0].Status != "done" {
		t.Fatalf("long-source export: %+v (%v)", exports, err)
	}
	output := filepath.Join(s.d.DataDir, strings.TrimPrefix(exports[0].File, "/files/"))
	meta, err := media.Probe(t.Context(), "ffprobe", output)
	if err != nil || meta.FrameCount != 60 || !meta.HasAudio || s3RMS(t, output, "0", "1.5") < 500 {
		t.Fatalf("expected 60 frames and audible source audio, got %+v (%v)", meta, err)
	}
}
