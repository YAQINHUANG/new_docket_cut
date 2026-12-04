package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
	"videoeditor/internal/auth"
	"videoeditor/internal/media"
	"videoeditor/internal/session"
	"videoeditor/internal/store"
)

// TestAPIKeyframeExportRealFFmpeg 验证 API 真实导出会生成并加载 sendcmd 文件，
// 同时覆盖包含空格、逗号、分号、方括号和单引号的 Windows 路径边界。
func TestAPIKeyframeExportRealFFmpeg(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实 ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("无 ffmpeg")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("无 ffprobe")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	root := t.TempDir()
	mediaRoot := filepath.Join(root, "media path,;[1]'s")
	dataDir := filepath.Join(root, "data path,;[1]'s")
	if err := os.MkdirAll(mediaRoot, 0o755); err != nil {
		t.Fatalf("create media root: %v", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("create data dir: %v", err)
	}
	sourcePath := filepath.Join(mediaRoot, "source clip.mp4")
	if err := media.Run(ctx, "ffmpeg", []string{
		"-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=1",
		"-c:v", "libx264", "-pix_fmt", "yuv420p", sourcePath,
	}); err != nil {
		t.Fatalf("make source: %v", err)
	}

	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()
	hash, err := bcrypt.GenerateFromPassword([]byte("pw"), bcrypt.DefaultCost)
	if err != nil {
		t.Fatalf("hash password: %v", err)
	}
	apiServer, handler := NewWithServer(Deps{
		Store:         st,
		Auth:          auth.New("admin", string(hash)),
		FFmpegBin:     "ffmpeg",
		FFprobe:       "ffprobe",
		DataDir:       dataDir,
		MediaRoots:    []string{mediaRoot},
		FPS:           30,
		SessionLocker: session.New(),
	})
	defer func() {
		apiServer.BeginShutdown()
		if !apiServer.WaitBackgroundTimeout(60 * time.Second) {
			t.Error("后台导出未在测试清理期限内结束")
		}
	}()
	httpServer := httptest.NewServer(handler)
	defer httpServer.Close()

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("create cookie jar: %v", err)
	}
	client := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	apiURL := func(path string) string { return httpServer.URL + "/api" + path }
	post := func(path, body string) *http.Response {
		r, err := client.Post(apiURL(path), "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return r
	}

	loginResp := post("/login", `{"username":"admin","password":"pw"}`)
	loginResp.Body.Close()
	projectResp := post("/projects", `{"name":"keyframe-export"}`)
	var project struct {
		ID int64 `json:"id"`
	}
	if err := json.NewDecoder(projectResp.Body).Decode(&project); err != nil {
		projectResp.Body.Close()
		t.Fatalf("decode project: %v", err)
	}
	projectResp.Body.Close()
	if project.ID == 0 {
		t.Fatal("create project returned empty id")
	}
	source, err := st.CreateSource(project.ID, sourcePath)
	if err != nil {
		t.Fatalf("CreateSource: %v", err)
	}
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{
		Codec: "h264", Width: 320, Height: 240, Fps: 30, DurationSec: 1, Status: "ready",
	}); err != nil {
		t.Fatalf("UpdateSourceMeta: %v", err)
	}
	clip, err := st.AppendClipWithFPS(project.ID, source.ID, 0, 30, 30)
	if err != nil {
		t.Fatalf("AppendClipWithFPS: %v", err)
	}
	if _, err := st.AddKeyframe(clip.ID, "brightness", 0, 0, "linear"); err != nil {
		t.Fatalf("AddKeyframe start: %v", err)
	}
	if _, err := st.AddKeyframe(clip.ID, "brightness", 0.5, 0.5, "linear"); err != nil {
		t.Fatalf("AddKeyframe end: %v", err)
	}

	exportResp := post("/projects/"+strconv.FormatInt(project.ID, 10)+"/export", `{"resolution":"720p","fps":30,"bitrate":"1000k","vcodec":"libx264"}`)
	if exportResp.StatusCode != http.StatusAccepted {
		t.Fatalf("keyframe export want 202 got %d", exportResp.StatusCode)
	}
	exportResp.Body.Close()
	if !apiServer.WaitBackgroundTimeout(60 * time.Second) {
		t.Fatal("关键帧真实导出未在 60 秒内完成")
	}

	exports, err := st.ListExports(project.ID)
	if err != nil {
		t.Fatalf("ListExports: %v", err)
	}
	if len(exports) != 1 {
		t.Fatalf("want 1 export, got %d", len(exports))
	}
	if exports[0].Status != "done" {
		t.Fatalf("keyframe export status=%q, error_code=%q, last_error=%q", exports[0].Status, exports[0].ErrorCode, exports[0].LastError)
	}
	outputPath := filepath.Join(dataDir, strings.TrimPrefix(exports[0].File, "/files/"))
	meta, err := media.Probe(ctx, "ffprobe", outputPath)
	if err != nil {
		t.Fatalf("probe API export: %v", err)
	}
	if meta.Width != 1280 || meta.Height != 720 || meta.FrameCount <= 0 {
		t.Fatalf("unexpected API export metadata: %+v", meta)
	}
}
