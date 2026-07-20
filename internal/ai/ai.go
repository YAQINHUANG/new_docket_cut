// Package ai 提供基于用户历史操作的剪辑策略分析与个性化建议生成 (L-05)。
//
// AnalyzeActionPatterns 从 user_actions + clips 表分析用户的剪辑习惯模式，
// GeneratePersonalizedSuggestion 基于模式与当前片段特征生成 5 类建议。
package ai

import (
	"encoding/json"
	"math"
	"sort"
	"sync"
	"videoeditor/internal/store"
)

// patternCache 进程内缓存 AnalyzeActionPatterns 结果，避免每次选中片段都全表扫描+JSON 反序列化 (H-2)。
// 在 logAction 后通过 InvalidatePatternCache 失效。
var (
	patternCacheMu sync.Mutex
	patternCache   = make(map[int64]PatternStats)
	patternClips   = make(map[int64][]store.Clip)
)

// InvalidatePatternCache 失效指定项目的模式缓存，应在 user_actions 写入后调用 (H-2)。
func InvalidatePatternCache(projectID int64) {
	patternCacheMu.Lock()
	delete(patternCache, projectID)
	delete(patternClips, projectID)
	patternCacheMu.Unlock()
}

// PatternStats 是用户剪辑习惯的统计画像 (L-05)。
type PatternStats struct {
	AvgClipDurSec  float64            // 当前所有 clips 的平均时长（秒）
	DeleteFeatures map[string]float64 // 被删片段的特征分布（如时长均值/分辨率均值）
	KeepFeatures   map[string]float64 // 保留片段的特征分布
	TransformDist  map[string]int     // 常用变换 top（rotation/scale/tx/ty 等）
	RotationDist   map[int]int        // 旋转角度分布（0/90/180/270）
	ScaleDist      map[string]int     // 缩放档位分布（<1.0 / 1.0-1.5 / >1.5）
	SpeedDist      map[float64]int    // 调速档位分布
}

// Suggestion 是给用户的个性化剪辑建议 (L-05)。
type Suggestion struct {
	Type    string  // suggest_split/suggest_delete/suggest_keep/suggest_rotate/suggest_zoom
	AtSec   float64 // suggest_split 时的建议分割点（其他类型为 0）
	Message string  // 中文提示
}

// clipDurationSec 根据帧号和 frame_fps 计算片段时长（秒）。
// frame_fps 无效时回退到 30。
func clipDurationSec(c store.Clip) float64 {
	fps := c.FrameFPS
	if fps <= 0 {
		fps = 30
	}
	return float64(c.OutFrame-c.InFrame) / float64(fps)
}

// normalizeRotation 把任意旋转角度归一化到 {0, 90, 180, 270}（顺时针取整到最近 90°）。
func normalizeRotation(rot float64) int {
	// 取模 360 后再归一化
	r := int(math.Round(rot)) % 360
	if r < 0 {
		r += 360
	}
	// 归一化到 0/90/180/270
	return ((r + 45) % 360) / 90 * 90
}

// scaleBucket 把 scale 归入档位字符串。
func scaleBucket(s float64) string {
	if s < 1.0 {
		return "<1.0"
	}
	if s <= 1.5 {
		return "1.0-1.5"
	}
	return ">1.5"
}

// AnalyzeActionPatterns 分析项目历史操作模式 (L-05)。
//   - AvgClipDurSec：当前所有 clips 的平均时长
//   - DeleteFeatures：被删片段的特征（从 user_actions 的 delete 操作 params_json 提取，
//     若 params_json 含 dur_sec 字段则累加均值）
//   - KeepFeatures：保留片段的特征（平均时长/平均 scale）
//   - TransformDist：从 user_actions 的 transform 操作 params_json 统计字段出现次数
//   - RotationDist：从当前 clips 的 rotation 字段按 0/90/180/270 归类
//   - ScaleDist：从当前 clips 的 scale 字段按档位归类
//   - SpeedDist：从当前 clips 的 speed 字段统计
//
// 返回 (PatternStats, clips, error)：clips 一并返回，供调用方查找当前片段，避免重复 ListClips (M-1)。
// 结果缓存到 patternCache，调用方在写入 user_actions 后应调用 InvalidatePatternCache 失效 (H-2)。
func AnalyzeActionPatterns(projectID int64, st *store.Store) (PatternStats, []store.Clip, error) {
	patternCacheMu.Lock()
	if cached, ok := patternCache[projectID]; ok {
		clips := patternClips[projectID]
		patternCacheMu.Unlock()
		// 深拷贝避免调用方修改 map/slice 污染缓存（缓存命中返回引用是低危 N5）。
		// 字段类型对应：DeleteFeatures/KeepFeatures→map[string]float64；TransformDist/ScaleDist→map[string]int；
		// RotationDist→map[int]int；SpeedDist→map[float64]int。
		statsCopy := PatternStats{
			AvgClipDurSec:  cached.AvgClipDurSec,
			DeleteFeatures: copyStringFloat64Map(cached.DeleteFeatures),
			KeepFeatures:   copyStringFloat64Map(cached.KeepFeatures),
			TransformDist:  copyStringIntMap(cached.TransformDist),
			RotationDist:   copyIntIntMap(cached.RotationDist),
			ScaleDist:      copyStringIntMap(cached.ScaleDist),
			SpeedDist:      copyFloat64IntMap(cached.SpeedDist),
		}
		// nil 切片 append 返回非 nil 空 slice，与原行为一致
		clipsCopy := append([]store.Clip(nil), clips...)
		return statsCopy, clipsCopy, nil
	}
	patternCacheMu.Unlock()

	ps := PatternStats{
		DeleteFeatures: map[string]float64{},
		KeepFeatures:   map[string]float64{},
		TransformDist:  map[string]int{},
		RotationDist:   map[int]int{},
		ScaleDist:      map[string]int{},
		SpeedDist:      map[float64]int{},
	}

	clips, err := st.ListClips(projectID)
	if err != nil {
		return ps, nil, err
	}

	// 平均时长 + 保留片段特征
	totalDur := 0.0
	totalScale := 0.0
	for _, c := range clips {
		dur := clipDurationSec(c)
		totalDur += dur
		totalScale += c.Scale
		r := normalizeRotation(c.Rotation)
		ps.RotationDist[r]++
		ps.ScaleDist[scaleBucket(c.Scale)]++
		// speed 取 2 位小数归并（避免浮点 key 爆炸）
		speed := math.Round(c.Speed*100) / 100
		if speed <= 0 {
			speed = 1.0
		}
		ps.SpeedDist[speed]++
	}
	if len(clips) > 0 {
		ps.AvgClipDurSec = totalDur / float64(len(clips))
		ps.KeepFeatures["avg_dur_sec"] = totalDur / float64(len(clips))
		ps.KeepFeatures["avg_scale"] = totalScale / float64(len(clips))
	}

	// 从 user_actions 提取 delete/batch_delete/transform 操作（SQL 层过滤，limit 100 降开销）(H-2/M-2)
	actions, err := st.ListActionsByTypes(projectID, []string{"delete", "batch_delete", "transform"}, 100)
	if err != nil {
		return ps, nil, err
	}
	deleteDurSum := 0.0
	deleteCount := 0
	for _, a := range actions {
		switch a.ActionType {
		case "delete", "batch_delete":
			// 尝试从 params_json 提取 dur_sec（如果有）
			if a.ParamsJSON == "" {
				continue
			}
			var p map[string]any
			if err := json.Unmarshal([]byte(a.ParamsJSON), &p); err != nil {
				continue
			}
			if v, ok := p["dur_sec"].(float64); ok {
				deleteDurSum += v
				deleteCount++
			}
		case "transform":
			// 统计 transform params 中各字段出现次数
			if a.ParamsJSON == "" {
				continue
			}
			var p map[string]any
			if err := json.Unmarshal([]byte(a.ParamsJSON), &p); err != nil {
				continue
			}
			for k := range p {
				ps.TransformDist[k]++
			}
		}
	}
	if deleteCount > 0 {
		ps.DeleteFeatures["avg_dur_sec"] = deleteDurSum / float64(deleteCount)
	}

	// 写入缓存
	patternCacheMu.Lock()
	patternCache[projectID] = ps
	patternClips[projectID] = clips
	patternCacheMu.Unlock()

	return ps, clips, nil
}

// GeneratePersonalizedSuggestion 基于模式与当前片段特征生成建议 (L-05)。
// 判断顺序：split → delete → keep → rotate → zoom；都不满足时默认 suggest_keep。
func GeneratePersonalizedSuggestion(stats PatternStats, clipDurSec, clipRotation, clipScale float64) Suggestion {
	avg := stats.AvgClipDurSec
	// 防御：avg 为 0（无历史数据）时直接返回 keep
	if avg <= 0 {
		return Suggestion{Type: "suggest_keep", Message: "暂无足够历史数据，建议保留当前片段"}
	}

	// 1. suggest_split：当前片段时长 > avg×1.5 且 > 5s
	if clipDurSec > avg*1.5 && clipDurSec > 5 {
		// 建议在中点分割
		atSec := clipDurSec / 2
		return Suggestion{
			Type:    "suggest_split",
			AtSec:   atSec,
			Message: "当前片段明显长于你的平均剪辑时长，建议在中点分割",
		}
	}

	// 2. suggest_delete：当前片段时长 < avg×0.5 且 < 2s
	if clipDurSec < avg*0.5 && clipDurSec < 2 {
		return Suggestion{
			Type:    "suggest_delete",
			Message: "当前片段过短，建议删除以保持节奏",
		}
	}

	// 3. suggest_keep：当前片段时长 ∈ [avg×0.8, avg×1.2]
	if clipDurSec >= avg*0.8 && clipDurSec <= avg*1.2 {
		return Suggestion{
			Type:    "suggest_keep",
			Message: "当前片段时长符合你的剪辑习惯，建议保留",
		}
	}

	// 4. suggest_rotate：历史旋转分布中 rotation != 0 占比 > 30% 且当前 rotation == 0
	totalRot := 0
	nonZeroRot := 0
	for r, n := range stats.RotationDist {
		totalRot += n
		if r != 0 {
			nonZeroRot += n
		}
	}
	if totalRot > 0 && float64(nonZeroRot)/float64(totalRot) > 0.3 && clipRotation == 0 {
		return Suggestion{
			Type:    "suggest_rotate",
			Message: "你经常旋转片段，当前片段未旋转，建议调整角度",
		}
	}

	// 5. suggest_zoom：历史缩放分布中 scale > 1.5 占比 > 30% 且当前 scale <= 1.0
	totalScale := 0
	zoomScale := 0
	for k, n := range stats.ScaleDist {
		totalScale += n
		if k == ">1.5" {
			zoomScale = n
		}
	}
	if totalScale > 0 && float64(zoomScale)/float64(totalScale) > 0.3 && clipScale <= 1.0 {
		return Suggestion{
			Type:    "suggest_zoom",
			Message: "你经常放大片段，当前片段未缩放，建议适度放大",
		}
	}

	// 6. 默认 suggest_keep
	return Suggestion{Type: "suggest_keep", Message: "建议保留当前片段"}
}

// TopTransforms 返回常用变换 top N（按出现次数降序）(L-05 辅助函数)。
func TopTransforms(stats PatternStats, n int) []string {
	// v5.19 P2-TC-3 防御：n<0 时返回空 slice，避免 make([]string, n) 触发 makeslice: len out of range panic
	if n < 0 {
		n = 0
	}
	type kv struct {
		k string
		v int
	}
	var list []kv
	for k, v := range stats.TransformDist {
		list = append(list, kv{k, v})
	}
	sort.Slice(list, func(i, j int) bool { return list[i].v > list[j].v })
	if n > len(list) {
		n = len(list)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		out[i] = list[i].k
	}
	return out
}

// copyStringFloat64Map 复制 map[string]float64，nil 时返回 nil（保留 nil 语义，避免缓存命中后返回非 nil 空表误导调用方）。
func copyStringFloat64Map(m map[string]float64) map[string]float64 {
	if m == nil {
		return nil
	}
	c := make(map[string]float64, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// copyStringIntMap 复制 map[string]int，nil 时返回 nil。
func copyStringIntMap(m map[string]int) map[string]int {
	if m == nil {
		return nil
	}
	c := make(map[string]int, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// copyIntIntMap 复制 map[int]int，nil 时返回 nil。
func copyIntIntMap(m map[int]int) map[int]int {
	if m == nil {
		return nil
	}
	c := make(map[int]int, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}

// copyFloat64IntMap 复制 map[float64]int，nil 时返回 nil。
func copyFloat64IntMap(m map[float64]int) map[float64]int {
	if m == nil {
		return nil
	}
	c := make(map[float64]int, len(m))
	for k, v := range m {
		c[k] = v
	}
	return c
}
