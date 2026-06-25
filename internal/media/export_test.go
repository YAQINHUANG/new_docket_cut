package media

import (
	"strings"
	"testing"
)

// extractFilterComplex 从 ffmpeg 参数列表中提取 filter_complex 字符串。
func extractFilterComplex(args []string) string {
	for i, a := range args {
		if a == "-filter_complex" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// TestExportArgsV2Reverse 验证倒放片段在 filter_complex 中生成 reverse/areverse 滤镜 (L-15)。
func TestExportArgsV2Reverse(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5,
			HasAudio: true, Speed: 1.0, Volume: 1.0,
			Reverse: true,
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "out.mp4"}
	fc := extractFilterComplex(ExportArgsV2(clips, opts))
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}

	// 视频链应包含 reverse 滤镜
	if !strings.Contains(fc, ",reverse,") {
		t.Errorf("expected reverse filter in video chain, got: %s", fc)
	}

	// 音频链应包含 areverse 滤镜
	if !strings.Contains(fc, ",areverse,") {
		t.Errorf("expected areverse filter in audio chain, got: %s", fc)
	}
}

// TestExportArgsV2ReverseNoAudio 验证无音频片段倒放时只有 reverse 没有 areverse。
func TestExportArgsV2ReverseNoAudio(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5,
			HasAudio: false, Speed: 1.0, Volume: 1.0,
			Reverse: true,
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "out.mp4"}
	fc := extractFilterComplex(ExportArgsV2(clips, opts))
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}

	// 视频链应包含 reverse 滤镜
	if !strings.Contains(fc, ",reverse,") {
		t.Errorf("expected reverse filter in video chain, got: %s", fc)
	}

	// 无音频时不应包含 areverse
	if strings.Contains(fc, "areverse") {
		t.Errorf("expected no areverse filter for clip without audio, got: %s", fc)
	}
}

// TestExportArgsV2NoReverse 验证非倒放片段不包含 reverse/areverse 滤镜。
func TestExportArgsV2NoReverse(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5,
			HasAudio: true, Speed: 1.0, Volume: 1.0,
			Reverse: false,
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "out.mp4"}
	fc := extractFilterComplex(ExportArgsV2(clips, opts))
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}

	if strings.Contains(fc, "reverse") {
		t.Errorf("expected no reverse/areverse filter, got: %s", fc)
	}
}

// TestExportArgsV2ReverseWithSpeed 验证倒放+调速时 reverse 在 setpts 之后、areverse 在 atempo 之后。
func TestExportArgsV2ReverseWithSpeed(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 1920, SrcH: 1080,
			InSec: 0, OutSec: 5,
			HasAudio: true, Speed: 2.0, Volume: 1.0,
			Reverse: true,
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "out.mp4"}
	fc := extractFilterComplex(ExportArgsV2(clips, opts))
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}

	// 视频链：setpts(调速) 应在 reverse 之前
	setptsIdx := strings.Index(fc, "setpts=PTS/2")
	reverseIdx := strings.Index(fc, ",reverse,")
	if setptsIdx < 0 {
		t.Fatal("expected setpts speed filter")
	}
	if reverseIdx < 0 {
		t.Fatal("expected reverse filter")
	}
	if setptsIdx > reverseIdx {
		t.Errorf("expected setpts before reverse, got setpts at %d, reverse at %d", setptsIdx, reverseIdx)
	}

	// 音频链：atempo 应在 areverse 之前
	atempoIdx := strings.Index(fc, ",atempo=2")
	areverseIdx := strings.Index(fc, ",areverse,")
	if atempoIdx < 0 {
		t.Fatal("expected atempo filter")
	}
	if areverseIdx < 0 {
		t.Fatal("expected areverse filter")
	}
	if atempoIdx > areverseIdx {
		t.Errorf("expected atempo before areverse, got atempo at %d, areverse at %d", atempoIdx, areverseIdx)
	}
}
