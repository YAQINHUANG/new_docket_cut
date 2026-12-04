package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
)

func TestRC1ReverseExport1080p(t *testing.T) {
	if testing.Short() {
		t.Skip("需要真实导出 60 秒 1080p 倒放")
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := filepath.Join(root, "motion.mp4")
	if err := media.Run(t.Context(), ffmpeg, []string{
		"-y", "-f", "lavfi", "-i", "color=c=red:s=1920x1080:r=30:d=60,drawbox=color=blue:t=fill:enable='gte(t,30)'",
		"-f", "lavfi", "-i", "aevalsrc=exprs='if(lt(t,30),0.02,0.4)*sin(2*PI*440*t)':sample_rate=48000:duration=60",
		"-c:v", "libx264", "-threads:v", "2", "-preset", "ultrafast", "-c:a", "aac", "-movflags", "+faststart", path,
	}); err != nil {
		t.Fatal(err)
	}

	// 每次实际 FFmpeg 调用取 Linux 的子进程峰值。越界即结束该次，
	// 防止回归测试重现整段倒放时耗尽运行器内存。
	const limitKiB = 1024 * 1024
	rssLog := filepath.Join(root, "rss.txt")
	bin := filepath.Join(root, "measured-ffmpeg")
	script := fmt.Sprintf(`#!/usr/bin/env python3
import subprocess, sys, resource
from pathlib import Path
proc = subprocess.Popen([%q, *sys.argv[1:]])
while True:
    try:
        proc.wait(timeout=0.04)
        break
    except subprocess.TimeoutExpired:
        try:
            for line in Path(f"/proc/{proc.pid}/status").read_text().splitlines():
                if line.startswith("VmRSS:") and int(line.split()[1]) > %d:
                    proc.kill()
                    break
        except FileNotFoundError:
            pass
peak = resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss
with open(%q, "a") as log:
    log.write(f"{peak}\n")
sys.exit(proc.returncode)
`, ffmpeg, limitKiB, rssLog)
	if err := os.WriteFile(bin, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}

	s, srv, st := rc1MediaServer(t, Deps{DataDir: root, MediaRoots: []string{root}, FFmpegBin: bin, FFprobe: "ffprobe"})
	client := historyTestClient(t, srv)
	project, err := st.CreateProject("60 秒 1080p 倒放")
	if err != nil {
		t.Fatal(err)
	}
	source, err := st.CreateSource(project.ID, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateSourceMeta(source.ID, store.SourceMeta{
		Width: 1920, Height: 1080, Fps: 30, Codec: "h264", DurationSec: 60, Status: "ready",
	}); err != nil {
		t.Fatal(err)
	}
	clip, err := st.AppendClipWithFPS(project.ID, source.ID, 0, 1800, 30)
	if err != nil {
		t.Fatal(err)
	}
	base := fmt.Sprintf("%s/api/projects/%d", srv.URL, project.ID)
	s3Edit(t, client, base, http.MethodPatch, fmt.Sprintf("/clips/%d/reverse", clip.ID), `{"reverse":true}`, http.StatusOK)
	start := time.Now()
	status, body := historyRequest(t, client, http.MethodPost, base+"/export", `{"resolution":"1080p"}`)
	var receipt struct {
		ID int64 `json:"export_id"`
	}
	if status != http.StatusAccepted || json.Unmarshal(body, &receipt) != nil || receipt.ID == 0 {
		t.Fatalf("启动 1080p 倒放导出 %d %s", status, body)
	}
	if !s.WaitBackgroundTimeout(240 * time.Second) {
		t.Fatal("倒放导出超时")
	}
	nums, err := os.ReadFile(rssLog)
	if err != nil {
		t.Fatal(err)
	}
	peak := 0
	for _, field := range strings.Fields(string(nums)) {
		kib, err := strconv.Atoi(field)
		if err != nil {
			t.Fatal(err)
		}
		peak = max(kib, peak)
	}
	t.Logf("60 秒 1080p 倒放导出耗时 %v，单 FFmpeg 进程峰值 RSS %.1f MiB", time.Since(start), float64(peak)/1024)
	if peak <= 0 || peak > limitKiB {
		t.Fatalf("倒放峰值 RSS %d KiB，应在 1 GiB 内", peak)
	}
	item, err := st.GetExport(receipt.ID)
	if err != nil || item.Status != "done" {
		t.Fatalf("倒放导出结束状态 %+v (%v)", item, err)
	}
	out := filepath.Join(root, strings.TrimPrefix(item.File, "/files/"))
	meta, err := media.Probe(t.Context(), "ffprobe", out)
	if err != nil || meta.Width != 1920 || meta.Height != 1080 || meta.FrameCount != 1800 || !meta.HasAudio ||
		meta.DurationSec < 59.96 || meta.DurationSec > 60.05 {
		t.Fatalf("倒放成片规格错误 %+v (%v)", meta, err)
	}
	s3AssertColor(t, s3RGB(t, out, "29.90"), 50, 50, "blue")
	s3AssertColor(t, s3RGB(t, out, "30.10"), 50, 50, "red")
	loud := s3RMS(t, out, "29.75", "0.2")
	quiet := s3RMS(t, out, "30.05", "0.2")
	if loud < 2000 || loud < quiet*4 {
		t.Fatalf("倒放音频未与画面一起反转，切点两侧 RMS %.0f / %.0f", loud, quiet)
	}
}
