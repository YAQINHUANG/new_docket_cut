package relink

import "testing"

func TestMatchByHash(t *testing.T) {
	if !Match(Spec{Hash: "abc"}, Spec{Hash: "abc"}, 0.05) {
		t.Fatal("same hash should match")
	}
}

func TestMatchBySpecsWithinTolerance(t *testing.T) {
	a := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
	b := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 103}
	if !Match(a, b, 0.05) {
		t.Fatal("within 5% should match")
	}
	c := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 120}
	if Match(a, c, 0.05) {
		t.Fatal("20% off should NOT match")
	}
	d := Spec{Width: 1280, Height: 720, Fps: 30, DurationSec: 100}
	if Match(a, d, 0.05) {
		t.Fatal("different resolution should NOT match")
	}
}

// TestMatchCodecMismatchRejects (D1 v3.4) 验证 hash 不匹配时 codec 不同应拒绝。
// 修复前：h264→hevc 同分辨率/帧率/时长会被误匹配，导致旧 proxy 被错误复用。
func TestMatchCodecMismatchRejects(t *testing.T) {
	a := Spec{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
	b := Spec{Codec: "hevc", Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
	if Match(a, b, 0.05) {
		t.Fatal("different codec should NOT match when hash differs")
	}
}

// TestMatchCodecSameButHashDiffersMatches (D1 v3.4) 验证 hash 不匹配 + codec 相同 + 规格在容差内应匹配。
// 调用方据此判定 forceRegenProxy（不同文件需重新生成 proxy）。
func TestMatchCodecSameButHashDiffersMatches(t *testing.T) {
	a := Spec{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 100}
	b := Spec{Codec: "h264", Width: 1920, Height: 1080, Fps: 30, DurationSec: 103}
	if !Match(a, b, 0.05) {
		t.Fatal("same codec + within tolerance should match (caller forces proxy regen)")
	}
}

// TestMatchHashSameIgnoresCodec (D1 v3.4) 验证 hash 相同时即使 codec 字段不同也匹配。
// 实际场景下同一文件 codec 字段不会变，此处验证 hash 优先级（语义清晰）。
func TestMatchHashSameIgnoresCodec(t *testing.T) {
	a := Spec{Hash: "abc", Codec: "h264"}
	b := Spec{Hash: "abc", Codec: "hevc"}
	if !Match(a, b, 0.05) {
		t.Fatal("same hash should match regardless of codec")
	}
}

// TestMatchEmptyCodecBackwardCompat (D1 v3.4) 验证旧数据（codec 字段为空）仍能匹配。
// 升级前的 source 记录可能 codec="" ，不应因新增字段而破坏向后兼容。
func TestMatchEmptyCodecBackwardCompat(t *testing.T) {
	a := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 100} // codec=""
	b := Spec{Width: 1920, Height: 1080, Fps: 30, DurationSec: 103}
	if !Match(a, b, 0.05) {
		t.Fatal("empty codec (legacy data) should still match within tolerance")
	}
}
