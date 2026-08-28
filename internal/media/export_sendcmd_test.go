package media

import (
	"context"
	"encoding/json"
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

// TestGenerateSendcmdFilesDoesNotTouchCmdDirWithoutColorKeyframes 验证没有色彩关键帧时，
// GenerateSendcmdFiles 不应创建或访问命令目录。
func TestGenerateSendcmdFilesDoesNotTouchCmdDirWithoutColorKeyframes(t *testing.T) {
	root := t.TempDir()
	cmdDir := filepath.Join(root, "sendcmd")
	if err := os.WriteFile(cmdDir, []byte("sentinel"), 0o644); err != nil {
		t.Fatalf("setup cmd dir sentinel: %v", err)
	}

	clips := []ExportClipV2{{
		InSec:  0,
		OutSec: 1,
		Keyframes: []ExportKeyframe{
			{Property: "tx", TimeSec: 0, Value: 10},
		},
	}}
	if err := GenerateSendcmdFiles(clips, cmdDir, 30); err != nil {
		t.Fatalf("non-color keyframes must not require cmd dir: %v", err)
	}
	got, err := os.ReadFile(cmdDir)
	if err != nil {
		t.Fatalf("cmd dir sentinel should remain a file: %v", err)
	}
	if string(got) != "sentinel" {
		t.Fatalf("cmd dir sentinel changed: %q", got)
	}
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
