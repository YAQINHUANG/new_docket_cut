package media

import (
	"strings"
	"testing"
)

func TestExportArgsV2Structure(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "/s/0.mp4", SrcW: 1920, SrcH: 1080, InSec: 0, OutSec: 2,
			Scale: 1, Rotation: 0, FitMode: "contain", HasAudio: true},
		{SrcPath: "/s/1.mp4", SrcW: 1080, SrcH: 1920, InSec: 1, OutSec: 3,
			Scale: 1.2, Rotation: 90, FitMode: "cover", FlipH: true, HasAudio: false},
	}
	opts := ExportOpts{OutW: 1080, OutH: 1920, Fps: 30, Bitrate: "8000k", VCodec: "h264_qsv", Out: "/o.mp4"}
	j := strings.Join(ExportArgsV2(clips, opts), " ")
	if strings.Count(j, "-i ") != 2 {
		t.Fatalf("want 2 source inputs: %s", j)
	}
	if !strings.Contains(j, "trim=start=0:end=2") || !strings.Contains(j, "trim=start=1:end=3") {
		t.Fatalf("trim from source seconds: %s", j)
	}
	if !strings.Contains(j, "overlay=") {
		t.Fatalf("overlay-on-canvas missing: %s", j)
	}
	if !strings.Contains(j, "hflip") {
		t.Fatalf("flip missing: %s", j)
	}
	if !strings.Contains(j, "transpose") {
		t.Fatalf("90° transpose missing: %s", j)
	}
	if !strings.Contains(j, "concat=n=2:v=1:a=1") {
		t.Fatalf("av concat missing: %s", j)
	}
	if !strings.Contains(j, "anullsrc") {
		t.Fatalf("silent fallback missing: %s", j)
	}
	if !strings.Contains(j, "h264_qsv") || !strings.Contains(j, "8000k") || !strings.Contains(j, "/o.mp4") {
		t.Fatalf("encode opts missing: %s", j)
	}
}

// 内存防护：4K 源 + 超大 scale 必须被钳制，中间帧不得超过 maxIntermediateDim，避免撑爆内存。
func TestExportArgsV2ClampsHugeScale(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "/s/0.mp4", SrcW: 3840, SrcH: 2160, InSec: 0, OutSec: 2,
			Scale: 10, FitMode: "contain", HasAudio: true}, // 3840*0.5*10=19200 → 必须钳到 7680
	}
	opts := ExportOpts{OutW: 1920, OutH: 1080, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "/o.mp4"}
	j := strings.Join(ExportArgsV2(clips, opts), " ")
	if strings.Contains(j, "19200") || strings.Contains(j, "10800") {
		t.Fatalf("超大中间帧未被钳制: %s", j)
	}
	if !strings.Contains(j, "scale=7680:4320") {
		t.Fatalf("应钳到 7680x4320: %s", j)
	}
	if !strings.Contains(j, "max_muxing_queue_size") {
		t.Fatalf("缺少 max_muxing_queue_size 内存防护: %s", j)
	}
}

// 源尺寸未知(0x0 旧导入)不得产生 scale=0:0。
func TestExportArgsV2ZeroSourceDims(t *testing.T) {
	clips := []ExportClipV2{
		{SrcPath: "/s/0.mp4", SrcW: 0, SrcH: 0, InSec: 0, OutSec: 2, Scale: 1, FitMode: "contain", HasAudio: false},
	}
	opts := ExportOpts{OutW: 1080, OutH: 1920, Fps: 30, Bitrate: "8000k", VCodec: "libx264", Out: "/o.mp4"}
	j := strings.Join(ExportArgsV2(clips, opts), " ")
	if strings.Contains(j, "scale=0:0") || strings.Contains(j, "scale=0:") {
		t.Fatalf("源尺寸未知不应产生 scale=0: %s", j)
	}
}
