package media

import (
	"bytes"
	"context"
	"encoding/csv"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 仅用于本地手动测量导出内存占用（自测峰值，无需外部脚本）：
//   go test ./internal/media/ -run TestExportMemoryProfile -v -timeout 300s
// 合成一段 4K/12s 源，构造 8 段(混合 scale/旋转/比例，含一段超大 scale 走钳制路径)，
// 用 libx264 导出 1080p，并轮询 ffmpeg 子进程的工作集峰值。
func TestExportMemoryProfile(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过内存测量")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("无 ffmpeg")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 280*time.Second)
	defer cancel()
	dir := t.TempDir()

	// 合成 4K/12s 含音频源（此步内存不计入导出测量）
	src := filepath.Join(dir, "src4k.mp4")
	if err := Run(ctx, "ffmpeg", []string{"-y",
		"-f", "lavfi", "-i", "testsrc=size=3840x2160:rate=30:duration=12",
		"-f", "lavfi", "-i", "sine=frequency=440:duration=12",
		"-pix_fmt", "yuv420p", "-c:v", "libx264", "-preset", "ultrafast", "-shortest", src}); err != nil {
		t.Fatalf("synth 4k: %v", err)
	}

	mk := func(in, out, scale, rot float64, fit string, audio bool) ExportClipV2 {
		return ExportClipV2{SrcPath: src, SrcW: 3840, SrcH: 2160, InSec: in, OutSec: out,
			Scale: scale, Rotation: rot, FitMode: fit, HasAudio: audio}
	}
	clips := []ExportClipV2{
		mk(0, 1.5, 1, 0, "contain", true),
		mk(1, 2.5, 2, 0, "cover", true),
		mk(2, 3.5, 4, 90, "contain", true),
		mk(0, 1.5, 10, 0, "contain", true), // 超大 scale → 走钳制
		mk(3, 4.5, 1, 180, "cover", true),
		mk(0, 1.5, 1.5, 270, "contain", true),
		mk(5, 6.5, 1, 0, "contain", true),
		mk(0, 1.0, 3, 0, "cover", true),
	}
	out := filepath.Join(dir, "out.mp4")
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: out}

	cmd := exec.CommandContext(ctx, "ffmpeg", ExportArgsV2(clips, opts)...)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start export: %v", err)
	}
	pid := cmd.Process.Pid
	peakKB := 0
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	start := time.Now()
loop:
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("export: %v", err)
			}
			break loop
		case <-time.After(200 * time.Millisecond):
			if kb := procWorkingSetKB(pid); kb > peakKB {
				peakKB = kb
			}
		}
	}
	t.Logf("8 段 4K→1080p libx264 导出: 耗时 %v, ffmpeg 峰值工作集 ≈ %.1f MB",
		time.Since(start), float64(peakKB)/1024)
}

// procWorkingSetKB 通过 tasklist 读取指定 PID 的工作集(KB)，读不到返回 0。
// 内存字段形如 "123,456 K"(含千位逗号)，必须用 CSV 解析，不能简单按逗号切分。
func procWorkingSetKB(pid int) int {
	out, err := exec.Command("tasklist", "/FI", "PID eq "+strconv.Itoa(pid), "/FO", "CSV", "/NH").Output()
	if err != nil {
		return 0
	}
	rec, err := csv.NewReader(bytes.NewReader(out)).Read()
	if err != nil || len(rec) < 5 {
		return 0
	}
	memStr := strings.TrimSuffix(strings.TrimSpace(rec[len(rec)-1]), " K")
	memStr = strings.ReplaceAll(memStr, ",", "")
	kb, _ := strconv.Atoi(memStr)
	return kb
}
