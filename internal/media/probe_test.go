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

func TestSupportedCodec(t *testing.T) {
	if !Supported("h264") || !Supported("hevc") {
		t.Fatal("h264/hevc supported")
	}
	if Supported("vp9") {
		t.Fatal("vp9 not supported")
	}
}
