package media

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestExportArgsV2UsesSendcmdFileOption 防止把命令文件路径误传给 sendcmd 的内联命令选项。
func TestExportArgsV2UsesSendcmdFileOption(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 320, SrcH: 240,
			InSec: 0, OutSec: 1, FitMode: "contain", CmdFile: "data/sendcmd/1/clip_0.cmd",
		},
	}
	opts := ExportOpts{OutW: 640, OutH: 360, Fps: 30, Bitrate: "500k", VCodec: "libx264", Out: "out.mp4"}
	filterComplex := extractFilterComplex(ExportArgsV2(clips, opts))
	if !strings.Contains(filterComplex, ",sendcmd=f=") {
		t.Fatalf("关键帧命令文件必须使用 sendcmd=f=，got: %s", filterComplex)
	}
	if strings.Contains(filterComplex, ",sendcmd=c=") {
		t.Fatalf("命令文件路径不得使用 sendcmd=c= 内联命令选项，got: %s", filterComplex)
	}
}

func TestEscapeFilterFilename(t *testing.T) {
	tests := []struct {
		name string
		path string
		want string
	}{
		{
			name: "relative",
			path: "data/sendcmd/1/clip_0.cmd",
			want: `'data/sendcmd/1/clip_0.cmd'`,
		},
		{
			name: "filtergraph-special-characters",
			path: `data/sendcmd path,;[1]'s/clip 0.cmd`,
			want: "'data/sendcmd path,;[1]'" + strings.Repeat(`\`, 3) + "''s/clip 0.cmd'",
		},
		{
			name: "windows-drive-and-backslashes",
			path: `C:\Program Files\new docket\sendcmd,0;[1]'s.cmd`,
			want: "'C\\:/Program Files/new docket/sendcmd,0;[1]'" + strings.Repeat(`\`, 3) + "''s.cmd'",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := escapeFilterFilename(tt.path); got != tt.want {
				t.Fatalf("escapeFilterFilename(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

// TestGenerateSendcmdFilesDoesNotTouchCmdDirWithoutSupportedKeyframes 验证没有受支持的关键帧时，
// GenerateSendcmdFiles 不应创建或访问命令目录。
func TestGenerateSendcmdFilesDoesNotTouchCmdDirWithoutSupportedKeyframes(t *testing.T) {
	root := t.TempDir()
	cmdDir := filepath.Join(root, "sendcmd")
	if err := os.WriteFile(cmdDir, []byte("sentinel"), 0o644); err != nil {
		t.Fatalf("setup cmd dir sentinel: %v", err)
	}

	clips := []ExportClipV2{{
		InSec:  0,
		OutSec: 1,
		Keyframes: []ExportKeyframe{
			{Property: "unsupported", TimeSec: 0, Value: 10},
		},
	}}
	if err := GenerateSendcmdFiles(clips, cmdDir, 30); err != nil {
		t.Fatalf("unsupported keyframes must not require cmd dir: %v", err)
	}
	got, err := os.ReadFile(cmdDir)
	if err != nil {
		t.Fatalf("cmd dir sentinel should remain a file: %v", err)
	}
	if string(got) != "sentinel" {
		t.Fatalf("cmd dir sentinel changed: %q", got)
	}
}

// TestDynamicEqTargetsAreUniquePerClip 验证动态 eq 实例和命令文件 target 一一对应，
// 防止多个片段继续共用通用 eq target。
func TestDynamicEqTargetsAreUniquePerClip(t *testing.T) {
	cmdDir := t.TempDir()
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 64, SrcH: 64, InSec: 0, OutSec: 1,
			Contrast: 1.0, Saturation: 1.0,
			FitMode: "contain", Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: -0.75},
				{Property: "brightness", TimeSec: 1, Value: 0.75},
			},
		},
		{
			SrcPath: "b.mp4", SrcW: 64, SrcH: 64, InSec: 0, OutSec: 1,
			Contrast: 1.0, Saturation: 1.0,
			FitMode: "contain", Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: 0.75},
				{Property: "brightness", TimeSec: 1, Value: -0.75},
			},
		},
	}
	if err := GenerateSendcmdFiles(clips, cmdDir, 30); err != nil {
		t.Fatalf("GenerateSendcmdFiles: %v", err)
	}

	filterComplex := extractFilterComplex(ExportArgsV2(clips, ExportOpts{
		OutW: 64, OutH: 64, Fps: 30, Bitrate: "500k", VCodec: "libx264", Out: "out.mp4",
	}))
	if !strings.Contains(filterComplex, ",sendcmd=f=") {
		t.Fatalf("动态片段必须使用 sendcmd=f: %s", filterComplex)
	}
	if strings.Contains(filterComplex, ",eq=brightness=") {
		t.Fatalf("动态滤镜不得继续使用通用 eq target: %s", filterComplex)
	}
	for i := range clips {
		target := fmt.Sprintf("eq@eq_clip_%d", i)
		if !strings.Contains(filterComplex, target+"=brightness=") {
			t.Fatalf("filtergraph 缺少片段 %d 的唯一 eq 实例 %q: %s", i, target, filterComplex)
		}
		cmdPath := filepath.Join(cmdDir, fmt.Sprintf("clip_%d.cmd", i))
		content, err := os.ReadFile(cmdPath)
		if err != nil {
			t.Fatalf("read clip %d command file: %v", i, err)
		}
		text := string(content)
		if !strings.Contains(text, " "+target+" ") {
			t.Fatalf("片段 %d 命令文件缺少唯一 target %q: %s", i, target, text)
		}
		if strings.Contains(text, " eq ") {
			t.Fatalf("片段 %d 命令文件不得使用通用 eq target: %s", i, text)
		}
		for j := range clips {
			if i != j && strings.Contains(text, fmt.Sprintf("eq@eq_clip_%d", j)) {
				t.Fatalf("片段 %d 命令文件错误寻址片段 %d: %s", i, j, text)
			}
		}
	}
}

// TestExportArgsV2RealFFmpegIsolatesBrightnessPerClip 使用两个确定性灰度源，
// 以成片全局时间采样四个点，验证相反亮度曲线不会在多片段之间串扰。
func TestExportArgsV2RealFFmpegIsolatesBrightnessPerClip(t *testing.T) {
	if testing.Short() {
		t.Skip("short mode: 跳过真实视觉 ffmpeg")
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Fatalf("BLOCKED/NOT_RUN: 无 ffmpeg: %v", err)
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Fatalf("BLOCKED/NOT_RUN: 无 ffprobe: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	dir := t.TempDir()

	makeSource := func(name string) string {
		src := filepath.Join(dir, name)
		if err := Run(ctx, "ffmpeg", []string{
			"-y", "-hide_banner", "-loglevel", "error",
			"-f", "lavfi", "-i", "color=c=gray:s=64x64:r=30:d=1",
			"-an", "-c:v", "libx264", "-pix_fmt", "yuv420p", src,
		}); err != nil {
			t.Fatalf("make %s: %v", name, err)
		}
		return src
	}
	srcA := makeSource("a.mp4")
	srcB := makeSource("b.mp4")

	clips := []ExportClipV2{
		{
			SrcPath: srcA, SrcW: 64, SrcH: 64, InSec: 0, OutSec: 1,
			Contrast: 1.0, Saturation: 1.0,
			FitMode: "contain", Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: -0.75},
				{Property: "brightness", TimeSec: 1, Value: 0.75},
			},
		},
		{
			SrcPath: srcB, SrcW: 64, SrcH: 64, InSec: 0, OutSec: 1,
			Contrast: 1.0, Saturation: 1.0,
			FitMode: "contain", Keyframes: []ExportKeyframe{
				{Property: "brightness", TimeSec: 0, Value: 0.75},
				{Property: "brightness", TimeSec: 1, Value: -0.75},
			},
		},
	}
	cmdDir := filepath.Join(dir, "sendcmd")
	if err := GenerateSendcmdFiles(clips, cmdDir, 30); err != nil {
		t.Fatalf("GenerateSendcmdFiles: %v", err)
	}
	out := filepath.Join(dir, "out.mp4")
	if err := Run(ctx, "ffmpeg", ExportArgsV2(clips, ExportOpts{
		OutW: 64, OutH: 64, Fps: 30, Bitrate: "500k", VCodec: "libx264", Out: out,
	})); err != nil {
		t.Fatalf("export two clips with independent brightness curves: %v", err)
	}
	probe, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0",
		"-show_entries", "stream=width,height", "-of", "csv=p=0", out).Output()
	if err != nil {
		t.Fatalf("ffprobe output: %v", err)
	}
	if strings.TrimSpace(string(probe)) != "64,64" {
		t.Fatalf("unexpected visual test output dimensions: %q", strings.TrimSpace(string(probe)))
	}

	dark0 := sampleCenterGray(t, ctx, out, 0.1)
	bright0 := sampleCenterGray(t, ctx, out, 0.9)
	bright1 := sampleCenterGray(t, ctx, out, 1.1)
	dark1 := sampleCenterGray(t, ctx, out, 1.9)
	const directionThreshold = 30.0
	const classTolerance = 20.0
	if bright0-dark0 <= directionThreshold || bright1-dark1 <= directionThreshold ||
		math.Abs(dark0-dark1) > classTolerance || math.Abs(bright0-bright1) > classTolerance {
		t.Fatalf("brightness visual matrix mismatch: t=0.1 dark=%.1f, t=0.9 bright=%.1f, t=1.1 bright=%.1f, t=1.9 dark=%.1f, direction_threshold=%.1f, class_tolerance=%.1f",
			dark0, bright0, bright1, dark1, directionThreshold, classTolerance)
	}
}

func sampleCenterGray(t *testing.T, ctx context.Context, path string, atSec float64) float64 {
	t.Helper()
	cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-hide_banner", "-loglevel", "error",
		"-i", path, "-ss", trimNum(atSec), "-frames:v", "1", "-an", "-f", "rawvideo", "-pix_fmt", "gray", "-")
	var stderr strings.Builder
	cmd.Stderr = &stderr
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("sample gray at %.3fs: %v: %s", atSec, err, stderr.String())
	}
	const width, height = 64, 64
	if len(data) < width*height {
		t.Fatalf("sample gray at %.3fs returned %d bytes, want at least %d", atSec, len(data), width*height)
	}
	var sum float64
	var count int
	for y := height / 4; y < height*3/4; y++ {
		for x := width / 4; x < width*3/4; x++ {
			sum += float64(data[y*width+x])
			count++
		}
	}
	return sum / float64(count)
}

// TestExportArgsV2RealFFmpegWithSendcmdFile 验证命令文件路径经过 filtergraph 转义后，
// 真实 FFmpeg 能加载关键帧文件并完成导出。路径故意包含 Windows/Linux 共同允许的特殊字符。
func TestExportArgsV2RealFFmpegWithSendcmdFile(t *testing.T) {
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
	dir := t.TempDir()
	src := filepath.Join(dir, "source.mp4")
	if err := Run(ctx, "ffmpeg", []string{
		"-y", "-f", "lavfi", "-i", "testsrc=size=320x240:rate=30:duration=1",
		"-pix_fmt", "yuv420p", src,
	}); err != nil {
		t.Fatalf("make source: %v", err)
	}

	cmdDir := filepath.Join(dir, "sendcmd path,;[1]'s")
	clips := []ExportClipV2{{
		SrcPath: src, SrcW: 320, SrcH: 240, InSec: 0, OutSec: 1,
		FitMode: "contain", Keyframes: []ExportKeyframe{
			{Property: "brightness", TimeSec: 0, Value: 0},
			{Property: "brightness", TimeSec: 1, Value: 0.5},
		},
	}}
	if err := GenerateSendcmdFiles(clips, cmdDir, 30); err != nil {
		t.Fatalf("GenerateSendcmdFiles: %v", err)
	}
	cmdFile := filepath.Join(cmdDir, "clip_0.cmd")
	if _, err := os.Stat(cmdFile); err != nil {
		t.Fatalf("generated command file: %v", err)
	}

	out := filepath.Join(dir, "out.mp4")
	args := ExportArgsV2(clips, ExportOpts{
		OutW: 640, OutH: 360, Fps: 30, Bitrate: "500k", VCodec: "libx264", Out: out,
	})
	filterComplex := extractFilterComplex(args)
	if !strings.Contains(filterComplex, ",sendcmd=f=") {
		t.Fatalf("filter_complex missing sendcmd=f: %s", filterComplex)
	}
	if err := Run(ctx, "ffmpeg", args); err != nil {
		t.Fatalf("export with sendcmd file: %v", err)
	}

	probe, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-show_streams", "-show_format", "-of", "json", out).Output()
	if err != nil {
		t.Fatalf("ffprobe: %v", err)
	}
	var result struct {
		Streams []struct {
			CodecType string `json:"codec_type"`
			Width     int    `json:"width"`
			Height    int    `json:"height"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(probe, &result); err != nil {
		t.Fatalf("parse ffprobe: %v", err)
	}
	if len(result.Streams) == 0 || result.Streams[0].CodecType != "video" || result.Streams[0].Width != 640 || result.Streams[0].Height != 360 {
		t.Fatalf("unexpected output streams: %+v", result.Streams)
	}
}
