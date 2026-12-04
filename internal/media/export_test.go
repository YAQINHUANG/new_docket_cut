package media

import (
	"slices"
	"strings"
	"testing"
)

func TestExportAddsHVC1TagOnlyForHEVC(t *testing.T) {
	clips := []ExportClipV2{{SrcPath: "source.mp4", SrcW: 160, SrcH: 90, OutSec: 1, Scale: 1, Speed: 1}}
	for _, codec := range []string{"hevc_qsv", "libx265", "h264_qsv", "libx264"} {
		args := ExportArgsV2(clips, ExportOpts{OutW: 160, OutH: 90, Fps: 30, VCodec: codec, Bitrate: "1M", Out: "out.mp4"})
		index := slices.Index(args, "-tag:v")
		if codec == "hevc_qsv" || codec == "libx265" {
			if index < 0 || args[index+1] != "hvc1" {
				t.Errorf("%s must use the hvc1 MP4 tag", codec)
			}
		} else if index >= 0 {
			t.Errorf("unexpected video tag for %s", codec)
		}
	}
}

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

	// scale 必须在 reverse 之前：reverse 滤镜缓冲整段到内存，先 scale 到输出分辨率避免 4K 倒放 OOM (P2 顺序约束)
	scaleIdx := strings.Index(fc, ",scale=")
	reverseIdx := strings.Index(fc, ",reverse,")
	if scaleIdx < 0 || scaleIdx >= reverseIdx {
		t.Fatalf("scale must come before reverse: scaleIdx=%d reverseIdx=%d", scaleIdx, reverseIdx)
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

	// scale 必须在 reverse 之前：reverse 滤镜缓冲整段到内存，先 scale 避免大分辨率倒放 OOM (P2 顺序约束)
	scaleIdx := strings.Index(fc, ",scale=")
	if scaleIdx < 0 || scaleIdx >= reverseIdx {
		t.Fatalf("scale must come before reverse: scaleIdx=%d reverseIdx=%d", scaleIdx, reverseIdx)
	}
}

// TestExportArgsV2ReverseBlurBg 验证模糊背景倒放链顺序：scale → reverse → boxblur (P2 顺序约束)。
// reverse 缓冲整段到内存，先 scale 到输出分辨率避免 4K 倒放 OOM；boxblur 在 reverse 之后以与前景倒放保持一致。
func TestExportArgsV2ReverseBlurBg(t *testing.T) {
	clips := []ExportClipV2{
		{
			SrcPath: "a.mp4", SrcW: 3840, SrcH: 2160,
			InSec: 0, OutSec: 5,
			HasAudio: true, Speed: 1.0, Volume: 1.0,
			Reverse: true, FitMode: "blur",
		},
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "out.mp4"}
	fc := extractFilterComplex(ExportArgsV2(clips, opts))
	if fc == "" {
		t.Fatal("filter_complex not found in args")
	}

	// 模糊背景链顺序：scale → reverse → boxblur（export.go:135-142）
	scaleIdx := strings.Index(fc, ",scale=")
	reverseIdx := strings.Index(fc, ",reverse,")
	boxblurIdx := strings.Index(fc, ",boxblur=")
	if scaleIdx < 0 || reverseIdx < 0 || boxblurIdx < 0 {
		t.Fatalf("expected scale/reverse/boxblur filters, got scaleIdx=%d reverseIdx=%d boxblurIdx=%d: %s", scaleIdx, reverseIdx, boxblurIdx, fc)
	}
	if scaleIdx >= reverseIdx {
		t.Fatalf("scale must come before reverse in blur bg: scaleIdx=%d reverseIdx=%d", scaleIdx, reverseIdx)
	}
	if reverseIdx >= boxblurIdx {
		t.Fatalf("reverse must come before boxblur in blur bg: reverseIdx=%d boxblurIdx=%d", reverseIdx, boxblurIdx)
	}
}
