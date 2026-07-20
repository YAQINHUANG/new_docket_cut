package ai

import (
	"testing"
	"videoeditor/internal/store"
)

// TestAnalyzeActionPatterns 验证从 store 数据正确分析模式
func TestAnalyzeActionPatterns(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	p, _ := st.CreateProject("P")
	// 清理全局缓存，避免跨测试 project ID 复用导致命中旧缓存 (H-2)
	InvalidatePatternCache(p.ID)
	src, _ := st.CreateSource(p.ID, "/m/1.mp4")

	// 添加 3 个片段，frame_fps=30：
	// c1: 0-300 frames = 10s, scale=1.0, rotation=0, speed=1.0
	// c2: 0-150 frames = 5s, scale=1.2, rotation=90, speed=1.0
	// c3: 0-450 frames = 15s, scale=2.0, rotation=0, speed=2.0
	st.AppendClipWithFPS(p.ID, src.ID, 0, 300, 30)
	st.AppendClipWithFPS(p.ID, src.ID, 0, 150, 30)
	st.AppendClipWithFPS(p.ID, src.ID, 0, 450, 30)

	// 用 UpdateClip 设置 rotation/scale/speed
	// 这里用 ReplaceClips 直接更新 clips（带 ID 保持）
	clips, _ := st.ListClips(p.ID)
	if len(clips) != 3 {
		t.Fatalf("want 3 clips, got %d", len(clips))
	}
	inputs := make([]store.ClipInput, len(clips))
	for i, c := range clips {
		inputs[i] = store.ClipInput{
			ID: c.ID, SourceID: c.SourceID, InFrame: c.InFrame, OutFrame: c.OutFrame,
			Scale: c.Scale, Rotation: c.Rotation, FitMode: "contain", Speed: c.Speed, Volume: 1.0, Contrast: 1, Saturation: 1,
			FrameFPS: c.FrameFPS,
		}
	}
	// 设置不同特征
	inputs[0].Scale = 1.0
	inputs[0].Rotation = 0
	inputs[0].Speed = 1.0
	inputs[1].Scale = 1.2
	inputs[1].Rotation = 90
	inputs[1].Speed = 1.0
	inputs[2].Scale = 2.0
	inputs[2].Rotation = 0
	inputs[2].Speed = 2.0
	if err := st.ReplaceClips(p.ID, inputs); err != nil {
		t.Fatalf("replace clips: %v", err)
	}

	// 记录几条 transform 操作（含 rotation/scale/tx 字段）
	st.LogAction(p.ID, "transform", 1, `{"rotation":90}`, "", false, "", "")
	st.LogAction(p.ID, "transform", 2, `{"scale":1.5,"tx":10}`, "", false, "", "")
	st.LogAction(p.ID, "transform", 3, `{"rotation":180,"scale":2.0}`, "", false, "", "")

	ps, retClips, err := AnalyzeActionPatterns(p.ID, st)
	if err != nil {
		t.Fatalf("analyze: %v", err)
	}
	// 返回的 clips 应包含全部 3 个片段
	if len(retClips) != 3 {
		t.Fatalf("returned clips want 3, got %d", len(retClips))
	}
	// 平均时长 = (10+5+15)/3 = 10s
	if ps.AvgClipDurSec != 10 {
		t.Fatalf("avg dur want 10, got %v", ps.AvgClipDurSec)
	}
	// 旋转分布：0→2 个, 90→1 个
	if ps.RotationDist[0] != 2 || ps.RotationDist[90] != 1 {
		t.Fatalf("rotation dist wrong: %+v", ps.RotationDist)
	}
	// 缩放分布：<1.0 → 0, 1.0-1.5 → 2 (c1 scale=1.0, c2 scale=1.2), >1.5 → 1 (c3 scale=2.0)
	if ps.ScaleDist["1.0-1.5"] != 2 || ps.ScaleDist[">1.5"] != 1 {
		t.Fatalf("scale dist wrong: %+v", ps.ScaleDist)
	}
	// 速度分布：1.0 → 2, 2.0 → 1
	if ps.SpeedDist[1.0] != 2 || ps.SpeedDist[2.0] != 1 {
		t.Fatalf("speed dist wrong: %+v", ps.SpeedDist)
	}
	// Transform 字段统计：rotation→2, scale→2, tx→1
	if ps.TransformDist["rotation"] != 2 || ps.TransformDist["scale"] != 2 || ps.TransformDist["tx"] != 1 {
		t.Fatalf("transform dist wrong: %+v", ps.TransformDist)
	}
	// KeepFeatures 含平均时长
	if ps.KeepFeatures["avg_dur_sec"] != 10 {
		t.Fatalf("keep avg_dur_sec wrong: %+v", ps.KeepFeatures)
	}
}

// TestGeneratePersonalizedSuggestion 表驱动测试 5 类建议 + 默认 keep
func TestGeneratePersonalizedSuggestion(t *testing.T) {
	// 基准 stats：avg=10s, rotation: 0→3, 90→2 (非0占比 40%), scale: 1.0-1.5→3, >1.5→2 (zoom占比 40%)
	baseStats := PatternStats{
		AvgClipDurSec:  10.0,
		DeleteFeatures: map[string]float64{},
		KeepFeatures:   map[string]float64{},
		TransformDist:  map[string]int{},
		RotationDist:   map[int]int{0: 3, 90: 2},
		ScaleDist:      map[string]int{"1.0-1.5": 3, ">1.5": 2},
		SpeedDist:      map[float64]int{1.0: 5},
	}

	tests := []struct {
		name          string
		stats         PatternStats
		clipDurSec    float64
		clipRotation  float64
		clipScale     float64
		wantType      string
		wantAtSecGt0  bool // 是否期望 AtSec > 0（仅 suggest_split）
	}{
		{
			name:         "suggest_split: 时长 > avg*1.5 且 > 5s",
			stats:        baseStats,
			clipDurSec:   20, // > 10*1.5=15 且 > 5
			clipRotation: 0,
			clipScale:    1.0,
			wantType:     "suggest_split",
			wantAtSecGt0: true,
		},
		{
			name:         "suggest_delete: 时长 < avg*0.5 且 < 2s",
			stats:        baseStats,
			clipDurSec:   1, // < 10*0.5=5 且 < 2
			clipRotation: 0,
			clipScale:    1.0,
			wantType:     "suggest_delete",
		},
		{
			name:         "suggest_keep: 时长 ∈ [avg*0.8, avg*1.2]",
			stats:        baseStats,
			clipDurSec:   10, // 10 ∈ [8, 12]
			clipRotation: 0,
			clipScale:    1.0,
			wantType:     "suggest_keep",
		},
		{
			// 这个 case 演示：即使历史 rotate 占比高，但 clipDurSec=30 先命中 split
			// 验证判断顺序：split 优先于 rotate
			name:         "split 优先于 rotate: 时长>avg*1.5 且 >5s 时返回 split 而非 rotate",
			stats:        baseStats, // 非0占比 = 2/5 = 40% > 30%，但 split 优先
			clipDurSec:   30,        // > 10*1.5=15 且 > 5，命中 split
			clipRotation: 0,
			clipScale:    1.0,
			wantType:     "suggest_split",
			wantAtSecGt0: true,
		},
		{
			name: "suggest_rotate: 历史非0占比>30% 且当前 rotation==0 (跳过 split/delete/keep)",
			stats: PatternStats{
				AvgClipDurSec:  10.0,
				RotationDist:   map[int]int{0: 3, 90: 2}, // 非0占比 40%
				ScaleDist:      map[string]int{"1.0-1.5": 5}, // 无 >1.5
				DeleteFeatures: map[string]float64{},
				KeepFeatures:   map[string]float64{},
				TransformDist:  map[string]int{},
				SpeedDist:      map[float64]int{},
			},
			clipDurSec:   13, // > avg*1.2=12 但 < avg*1.5=15，跳过 keep/split
			clipRotation: 0,  // 当前未旋转
			clipScale:    1.0,
			wantType:     "suggest_rotate",
		},
		{
			name: "suggest_zoom: 历史放大占比>30% 且当前 scale<=1.0 (跳过 split/delete/keep/rotate)",
			stats: PatternStats{
				AvgClipDurSec:  10.0,
				RotationDist:   map[int]int{0: 5}, // 全部 rotation=0，非0占比 0%
				ScaleDist:      map[string]int{">1.5": 2, "1.0-1.5": 3}, // >1.5 占比 40%
				DeleteFeatures: map[string]float64{},
				KeepFeatures:   map[string]float64{},
				TransformDist:  map[string]int{},
				SpeedDist:      map[float64]int{},
			},
			clipDurSec:   13, // 跳过 keep/split/delete
			clipRotation: 0,  // rotate 不命中（非0占比 0%）
			clipScale:    1.0, // 当前未放大
			wantType:     "suggest_zoom",
		},
		{
			name: "默认 suggest_keep: 不满足任何条件",
			stats: PatternStats{
				AvgClipDurSec:  10.0,
				RotationDist:   map[int]int{0: 5}, // 非0占比 0%
				ScaleDist:      map[string]int{"1.0-1.5": 5}, // 无 >1.5
				DeleteFeatures: map[string]float64{},
				KeepFeatures:   map[string]float64{},
				TransformDist:  map[string]int{},
				SpeedDist:      map[float64]int{},
			},
			clipDurSec:   13, // 跳过 keep/split/delete
			clipRotation: 0,  // rotate 不命中
			clipScale:    1.0, // zoom 不命中
			wantType:     "suggest_keep",
		},
		{
			name: "avg=0 时直接返回 keep（无历史数据）",
			stats: PatternStats{
				AvgClipDurSec:  0,
				DeleteFeatures: map[string]float64{},
				KeepFeatures:   map[string]float64{},
				TransformDist:  map[string]int{},
				RotationDist:   map[int]int{},
				ScaleDist:      map[string]int{},
				SpeedDist:      map[float64]int{},
			},
			clipDurSec:   100,
			clipRotation: 0,
			clipScale:    1.0,
			wantType:     "suggest_keep",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sug := GeneratePersonalizedSuggestion(tt.stats, tt.clipDurSec, tt.clipRotation, tt.clipScale)
			if sug.Type != tt.wantType {
				t.Fatalf("type want %q, got %q (msg=%s)", tt.wantType, sug.Type, sug.Message)
			}
			if tt.wantAtSecGt0 && sug.AtSec <= 0 {
				t.Fatalf("AtSec should be > 0 for suggest_split, got %v", sug.AtSec)
			}
			if !tt.wantAtSecGt0 && sug.AtSec != 0 {
				t.Fatalf("AtSec should be 0 for non-split, got %v", sug.AtSec)
			}
			if sug.Message == "" {
				t.Fatalf("message should not be empty")
			}
		})
	}
}

// TestNormalizeRotation 验证旋转角度归一化（round 到最近 90°）
func TestNormalizeRotation(t *testing.T) {
	tests := []struct {
		in   float64
		want int
	}{
		{0, 0},
		{90, 90},
		{180, 180},
		{270, 270},
		{360, 0},
		{45, 90},  // 45 round half up 到 90
		{50, 90},  // 50 归到 90
		{-90, 270},
		{135, 180}, // 135 round half up 到 180
		{200, 180}, // 200 归到 180
		{44, 0},    // 44 归到 0
		{134, 90},  // 134 归到 90
	}
	for _, tt := range tests {
		got := normalizeRotation(tt.in)
		if got != tt.want {
			t.Errorf("normalizeRotation(%v) = %d, want %d", tt.in, got, tt.want)
		}
	}
}

// TestScaleBucket 验证缩放档位分类
func TestScaleBucket(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0.5, "<1.0"},
		{0.99, "<1.0"},
		{1.0, "1.0-1.5"},
		{1.2, "1.0-1.5"},
		{1.5, "1.0-1.5"},
		{1.51, ">1.5"},
		{2.0, ">1.5"},
	}
	for _, tt := range tests {
		got := scaleBucket(tt.in)
		if got != tt.want {
			t.Errorf("scaleBucket(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestTopTransforms 验证 top N 排序
func TestTopTransforms(t *testing.T) {
	stats := PatternStats{
		TransformDist: map[string]int{
			"rotation": 5,
			"scale":    3,
			"tx":       2,
			"ty":       1,
		},
	}
	top2 := TopTransforms(stats, 2)
	if len(top2) != 2 || top2[0] != "rotation" || top2[1] != "scale" {
		t.Fatalf("top2 wrong: %+v", top2)
	}
	// n 大于实际数量
	top10 := TopTransforms(stats, 10)
	if len(top10) != 4 {
		t.Fatalf("top10 should return all 4, got %d", len(top10))
	}
}

// TestTopTransformsZeroAndNegative v5.19 P2-TC-3 回归：n=0 返回空 slice，n=-1 不 panic。
// 旧实现 n=-1 时 `make([]string, -1)` 会触发 runtime error: makeslice: len out of range。
func TestTopTransformsZeroAndNegative(t *testing.T) {
	stats := PatternStats{
		TransformDist: map[string]int{"rotation": 5, "scale": 3},
	}
	// n=0 应返回空 slice（合法行为，原实现已支持）
	top0 := TopTransforms(stats, 0)
	if len(top0) != 0 {
		t.Errorf("TopTransforms(n=0) should return empty slice, got %v", top0)
	}
	// n=-1 不应 panic，应防御性返回空 slice
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("TopTransforms(n=-1) panicked: %v", r)
		}
	}()
	topNeg := TopTransforms(stats, -1)
	if len(topNeg) != 0 {
		t.Errorf("TopTransforms(n=-1) should return empty slice, got %v", topNeg)
	}
}

// TestClipDurationSecZeroFPSFallback v5.19 P2-TC-1 回归：FrameFPS<=0 时回退到 30 fps。
// 旧实现仅通过 TestAnalyzeActionPatterns 间接覆盖（frame_fps=30），未独立验证回退分支。
func TestClipDurationSecZeroFPSFallback(t *testing.T) {
	// FrameFPS=0 时回退 30：30 帧 / 30 fps = 1.0s
	got := clipDurationSec(store.Clip{InFrame: 0, OutFrame: 30, FrameFPS: 0})
	if got != 1.0 {
		t.Errorf("clipDurationSec(FrameFPS=0) = %v, want 1.0 (fallback to 30fps)", got)
	}
	// FrameFPS=-1（异常值）同样回退 30
	gotNeg := clipDurationSec(store.Clip{InFrame: 0, OutFrame: 60, FrameFPS: -1})
	if gotNeg != 2.0 {
		t.Errorf("clipDurationSec(FrameFPS=-1) = %v, want 2.0 (fallback to 30fps)", gotNeg)
	}
	// FrameFPS=60 正常路径：60 帧 / 60 fps = 1.0s
	gotNormal := clipDurationSec(store.Clip{InFrame: 0, OutFrame: 60, FrameFPS: 60})
	if gotNormal != 1.0 {
		t.Errorf("clipDurationSec(FrameFPS=60) = %v, want 1.0", gotNormal)
	}
}

// TestAnalyzeActionPatternsCached 验证第二次调用命中缓存返回相同结果，且不反映缓存写入后的新增数据 (H-2)
func TestAnalyzeActionPatternsCached(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	p, _ := st.CreateProject("P")
	InvalidatePatternCache(p.ID)
	src, _ := st.CreateSource(p.ID, "/m/1.mp4")
	st.AppendClipWithFPS(p.ID, src.ID, 0, 300, 30) // 10s @30fps
	st.LogAction(p.ID, "transform", 1, `{"rotation":90}`, "", false, "", "")

	ps1, clips1, err := AnalyzeActionPatterns(p.ID, st)
	if err != nil {
		t.Fatalf("first analyze: %v", err)
	}
	// 第二次调用应命中缓存，返回与第一次完全一致
	ps2, clips2, err := AnalyzeActionPatterns(p.ID, st)
	if err != nil {
		t.Fatalf("second analyze: %v", err)
	}
	if ps1.AvgClipDurSec != ps2.AvgClipDurSec {
		t.Fatalf("cached avg dur mismatch: %v vs %v", ps1.AvgClipDurSec, ps2.AvgClipDurSec)
	}
	if len(clips1) != len(clips2) {
		t.Fatalf("cached clips len mismatch: %d vs %d", len(clips1), len(clips2))
	}
	// 缓存生效后新增 transform 不应反映在缓存结果中
	st.LogAction(p.ID, "transform", 2, `{"scale":1.5}`, "", false, "", "")
	ps3, _, _ := AnalyzeActionPatterns(p.ID, st)
	if ps3.TransformDist["scale"] != 0 {
		t.Fatalf("cache should not reflect new action, but got scale=%d", ps3.TransformDist["scale"])
	}
}

// TestInvalidatePatternCache 验证失效缓存后重新计算反映最新数据 (H-2)
func TestInvalidatePatternCache(t *testing.T) {
	st, _ := store.Open(":memory:")
	defer st.Close()
	p, _ := st.CreateProject("P")
	InvalidatePatternCache(p.ID)
	src, _ := st.CreateSource(p.ID, "/m/1.mp4")
	st.AppendClipWithFPS(p.ID, src.ID, 0, 300, 30)
	st.LogAction(p.ID, "transform", 1, `{"rotation":90}`, "", false, "", "")

	ps1, _, _ := AnalyzeActionPatterns(p.ID, st)
	if ps1.TransformDist["rotation"] != 1 {
		t.Fatalf("first analyze rotation want 1, got %d", ps1.TransformDist["rotation"])
	}
	// 新增数据但未失效缓存：仍返回旧值
	st.LogAction(p.ID, "transform", 2, `{"rotation":180}`, "", false, "", "")
	ps2, _, _ := AnalyzeActionPatterns(p.ID, st)
	if ps2.TransformDist["rotation"] != 1 {
		t.Fatalf("cache should return old value 1, got %d", ps2.TransformDist["rotation"])
	}
	// 失效缓存后重新计算
	InvalidatePatternCache(p.ID)
	ps3, _, _ := AnalyzeActionPatterns(p.ID, st)
	if ps3.TransformDist["rotation"] != 2 {
		t.Fatalf("after invalidate rotation want 2, got %d", ps3.TransformDist["rotation"])
	}
}
