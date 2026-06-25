package media

import (
	"strings"
	"testing"
)

// 从 args 中提取 filter_complex 字符串
func extractFilterComplex(args []string) string {
	for i, a := range args {
		if a == "-filter_complex" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

func TestExportArgsV2AppliesSpeedAndVolume(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 10, FitMode: "contain", HasAudio: true, Speed: 2.0, Volume: 0.5, Muted: false},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}
	// 调速 2x：视频 setpts=PTS/2
	if !strings.Contains(fc, "setpts=PTS/2") {
		t.Errorf("filter_complex should contain setpts=PTS/2 for 2x speed, got: %s", fc)
	}
	// 调速 2x：音频 atempo=2
	if !strings.Contains(fc, "atempo=2") {
		t.Errorf("filter_complex should contain atempo=2 for 2x speed, got: %s", fc)
	}
	// 音量 0.5：volume=0.5
	if !strings.Contains(fc, "volume=0.5") {
		t.Errorf("filter_complex should contain volume=0.5, got: %s", fc)
	}
	// 调速后时长应为 5 秒（10/2），背景 color d=5
	if !strings.Contains(fc, "d=5") {
		t.Errorf("background duration should be 5s (10/2), got: %s", fc)
	}
}

func TestExportArgsV2MutedClip(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 5, FitMode: "contain", HasAudio: true, Speed: 1.0, Volume: 1.0, Muted: true},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	// 静音片段应使用 anullsrc 而非源音频
	if !strings.Contains(fc, "anullsrc") {
		t.Errorf("muted clip should use anullsrc, got: %s", fc)
	}
	// 不应包含源音频引用 [0:a]atrim（anullsrc 的 atrim=duration 是不同的）
	if strings.Contains(fc, "[0:a]atrim") {
		t.Errorf("muted clip should not use source audio [0:a]atrim, got: %s", fc)
	}
}

func TestExportArgsV2Speed4xChainedAtempo(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 8, FitMode: "contain", HasAudio: true, Speed: 4.0, Volume: 1.0, Muted: false},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	// 4x 需要 atempo=2.0 链式两次
	count := strings.Count(fc, "atempo=2")
	if count < 2 {
		t.Errorf("4x speed should chain atempo=2.0 at least twice, got %d occurrences in: %s", count, fc)
	}
}

func TestExportArgsV2NoSpeedNoChange(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 10, FitMode: "contain", HasAudio: true, Speed: 1.0, Volume: 1.0, Muted: false},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "4000k", VCodec: "libx264", Out: "out.mp4"}
	args := ExportArgsV2(clips, opts)
	fc := extractFilterComplex(args)
	// 1x 不应包含 setpts=PTS/（调速 setpts）
	if strings.Contains(fc, "setpts=PTS/") {
		t.Errorf("1x speed should not add setpts=PTS/, got: %s", fc)
	}
	// 1x 不应包含 atempo
	if strings.Contains(fc, "atempo") {
		t.Errorf("1x speed should not add atempo, got: %s", fc)
	}
}
