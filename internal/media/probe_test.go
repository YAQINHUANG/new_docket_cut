package media

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestParseProbe(t *testing.T) {
	j := []byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"avg_frame_rate":"30000/1001","nb_frames":"375","color_transfer":"smpte2084","side_data_list":[{"rotation":-90}]}],"format":{"duration":"12.5"}}`)
	m, err := parseProbe(j)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if m.Codec != "hevc" || m.Width != 3840 || m.Height != 2160 {
		t.Fatalf("dims: %+v", m)
	}
	if m.Fps < 29.9 || m.Fps > 30.0 {
		t.Fatalf("fps: %v", m.Fps)
	}
	if m.Rotation != 270 {
		t.Fatalf("rotation normalize -90 -> 270, got %d", m.Rotation)
	}
	if !m.IsHDR {
		t.Fatal("smpte2084 should be HDR")
	}
	if m.DurationSec != 12.5 {
		t.Fatalf("dur: %v", m.DurationSec)
	}
	if m.FrameCount != 375 {
		t.Fatalf("frame count: want 375, got %d", m.FrameCount)
	}
}

// TestParseProbeMultiSideData 验证多 side_data 场景：跳过 rotation=0 的条目，取首个非零旋转 (P2 测试覆盖)。
// 4K HDR+旋转场景可能存在多个 side_data，仅读首个会丢失旋转信息（probe.go:83-90 遍历所有条目）。
func TestParseProbeMultiSideData(t *testing.T) {
	// 多 side_data：首个 rotation=0 应被跳过，取 -90 → 归一化为 270
	j := []byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":1920,"height":1080,"avg_frame_rate":"30/1","side_data_list":[{"rotation":0},{"rotation":-90}]}],"format":{"duration":"5.0"}}`)
	m, err := parseProbe(j)
	if err != nil {
		t.Fatalf("parse multi side_data: %v", err)
	}
	if m.Rotation != 270 {
		t.Fatalf("rotation normalize -90 -> 270, got %d", m.Rotation)
	}

	// 空 side_data_list：不应崩溃，rotation 保持默认 0
	jEmpty := []byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":1920,"height":1080,"avg_frame_rate":"30/1","side_data_list":[]}],"format":{"duration":"5.0"}}`)
	mEmpty, err := parseProbe(jEmpty)
	if err != nil {
		t.Fatalf("parse empty side_data: %v", err)
	}
	if mEmpty.Rotation != 0 {
		t.Fatalf("empty side_data_list rotation want 0, got %d", mEmpty.Rotation)
	}
}

func TestParseProbeUsesReadFrameFallback(t *testing.T) {
	j := []byte(`{"streams":[{"codec_type":"video","codec_name":"h264","width":640,"height":360,"avg_frame_rate":"24/1","nb_read_frames":"48"}],"format":{"duration":"2"}}`)
	m, err := parseProbe(j)
	if err != nil {
		t.Fatalf("parse read frame fallback: %v", err)
	}
	if m.FrameCount != 48 {
		t.Fatalf("frame count fallback: want 48, got %d", m.FrameCount)
	}
}

func TestParseProbeReadsFileSizeFromFormat(t *testing.T) {
	j := []byte(`{"streams":[{"codec_type":"video","codec_name":"h264","width":640,"height":360,"avg_frame_rate":"24/1"}],"format":{"duration":"2","size":"1234567"}}`)
	m, err := parseProbe(j)
	if err != nil {
		t.Fatalf("parse file size: %v", err)
	}
	if m.FileSize != 1234567 {
		t.Fatalf("file size: want 1234567, got %d", m.FileSize)
	}
}

func TestProbeUsesStreamDurationWhenContainerOmitsIt(t *testing.T) {
	for _, tc := range []struct {
		name, metadata string
		want           float64
	}{
		{"numeric stream duration", `{"streams":[{"codec_type":"video","codec_name":"h264","duration":"1200.125"}],"format":{"duration":"N/A"}}`, 1200.125},
		{"Matroska duration tag", `{"streams":[{"codec_type":"video","codec_name":"h264","tags":{"DURATION":"00:18:24.5"}},{"codec_type":"audio","tags":{"DURATION":"00:20:00.250000000"}}],"format":{}}`, 1200.25},
		{"valid container duration", `{"streams":[{"codec_type":"video","codec_name":"h264","duration":"1200.125"}],"format":{"duration":"1201"}}`, 1201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			meta, err := parseProbe([]byte(tc.metadata))
			if err != nil || meta.DurationSec != tc.want || meta.ProcessingDuration() != tc.want {
				t.Fatalf("duration = %.6f, processing duration = %.6f (%v), want %.6f", meta.DurationSec, meta.ProcessingDuration(), err, tc.want)
			}
		})
	}
}

func TestProbeUsesFFprobeSizeWithoutSecondStat(t *testing.T) {
	ffprobe := filepath.Join(t.TempDir(), "fake-ffprobe")
	if runtime.GOOS == "windows" {
		ffprobe += ".cmd"
		if err := os.WriteFile(ffprobe, []byte("@echo {\"streams\":[{\"codec_type\":\"video\",\"codec_name\":\"h264\",\"width\":640,\"height\":360,\"avg_frame_rate\":\"24/1\",\"nb_frames\":\"48\"}],\"format\":{\"duration\":\"2\",\"size\":\"1234567\"}}\r\n"), 0o700); err != nil {
			t.Fatalf("write ffprobe helper: %v", err)
		}
	} else {
		if err := os.WriteFile(ffprobe, []byte("#!/bin/sh\nprintf '%s' '{\"streams\":[{\"codec_type\":\"video\",\"codec_name\":\"h264\",\"width\":640,\"height\":360,\"avg_frame_rate\":\"24/1\",\"nb_frames\":\"48\"}],\"format\":{\"duration\":\"2\",\"size\":\"1234567\"}}'\n"), 0o700); err != nil {
			t.Fatalf("write ffprobe helper: %v", err)
		}
	}
	missingPath := filepath.Join(t.TempDir(), "removed-after-ffprobe.mp4")
	m, err := Probe(context.Background(), ffprobe, missingPath)
	if err != nil {
		t.Fatalf("probe should use successful ffprobe metadata without a second stat: %v", err)
	}
	if m.FileSize != 1234567 {
		t.Fatalf("probe file size: want 1234567, got %d", m.FileSize)
	}
}

func TestSupportedCodec(t *testing.T) {
	if !Supported("h264") || !Supported("hevc") {
		t.Fatal("h264/hevc supported")
	}
	if Supported("vp9") {
		t.Fatal("vp9 not supported")
	}
}

func TestProbePrefersContainerCountAndFallsBackToPackets(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("使用 POSIX 命令替身")
	}
	ffprobe := filepath.Join(t.TempDir(), "ffprobe")
	if err := os.WriteFile(ffprobe, []byte(`#!/bin/sh
case " $* " in
  *" -count_frames "*) exit 1 ;;
  *" -count_packets "*" indexed.mp4 "*) exit 1 ;;
  *" -count_packets "*) printf '%s' '{"streams":[{"nb_read_packets":"48"}]}' ;;
  *" indexed.mp4 "*) printf '%s' '{"streams":[{"codec_type":"video","codec_name":"h264","nb_frames":"48"},{"codec_type":"audio"}]}' ;;
  *) printf '%s' '{"streams":[{"codec_type":"video","codec_name":"h264"},{"codec_type":"audio"}]}' ;;
esac
`), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"indexed.mp4", "unindexed.mkv"} {
		meta, err := Probe(t.Context(), ffprobe, name)
		if err != nil || meta.FrameCount != 48 || !meta.HasAudio {
			t.Fatalf("%s: expected 48 frames and audio, got %+v (%v)", name, meta, err)
		}
	}
}
