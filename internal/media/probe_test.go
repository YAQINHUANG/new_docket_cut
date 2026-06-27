package media

import "testing"

func TestParseProbe(t *testing.T) {
	j := []byte(`{"streams":[{"codec_type":"video","codec_name":"hevc","width":3840,"height":2160,"avg_frame_rate":"30000/1001","color_transfer":"smpte2084","side_data_list":[{"rotation":-90}]}],"format":{"duration":"12.5"}}`)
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

func TestSupportedCodec(t *testing.T) {
	if !Supported("h264") || !Supported("hevc") {
		t.Fatal("h264/hevc supported")
	}
	if Supported("vp9") {
		t.Fatal("vp9 not supported")
	}
}
