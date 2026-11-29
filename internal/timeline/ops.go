package timeline

import (
	"errors"
	"slices"
)

type TClip struct {
	ID       int64   `json:"id"`
	SourceID int64   `json:"source_id"`
	In       int     `json:"in_frame"`
	Out      int     `json:"out_frame"`
	TX       float64 `json:"tx"`
	TY       float64 `json:"ty"`
	Scale    float64 `json:"scale"`
	Rotation float64 `json:"rotation"`
	FitMode  string  `json:"fit_mode"`
	FlipH    bool    `json:"flip_h"`
	FlipV    bool    `json:"flip_v"`
	GroupID  int64   `json:"group_id"`
	FrameFPS int     `json:"frame_fps"`
	Speed    float64 `json:"speed"`
	Volume   float64 `json:"volume"`
	Muted    bool    `json:"muted"`
	// 色彩调色 (L-02)
	Brightness  float64 `json:"brightness"`
	Contrast    float64 `json:"contrast"`
	Saturation  float64 `json:"saturation"`
	Temperature float64 `json:"temperature"`
	Tint        float64 `json:"tint"`
	// 音频淡入淡出 (L-10)
	FadeInSec  float64 `json:"fade_in_sec"`
	FadeOutSec float64 `json:"fade_out_sec"`
	// 倒放 (L-15)
	Reverse           bool    `json:"reverse"`
	FreezeDurationSec float64 `json:"freeze_duration_sec,omitempty"`
}

func (c TClip) Len() int { return c.Out - c.In }

func StartFrame(cs []TClip, i int) int {
	f := 0
	for k := 0; k < i; k++ {
		f += cs[k].Len()
	}
	return f
}

func indexOf(cs []TClip, id int64) int {
	for i, c := range cs {
		if c.ID == id {
			return i
		}
	}
	return -1
}

// FreezeSplitDurations divides the explicit hold time on its frame grid.
func FreezeSplitDurations(duration float64, fps, offset int) (left, right float64, valid bool) {
	if fps <= 0 {
		fps = 30
	}
	left = float64(offset) / float64(fps)
	right = duration - left
	return left, right, left >= 0.04 && right >= 0.04-1e-9
}

func Split(cs []TClip, clipID int64, offset int) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	clips, _, err := SplitAt(cs, i, offset, cs[i].FrameFPS)
	return clips, err
}

// SplitAt returns both fragments and the cut on the original local timeline.
func SplitAt(cs []TClip, i, offset, fps int) ([]TClip, float64, error) {
	if i < 0 || i >= len(cs) {
		return nil, 0, errors.New("clip not found")
	}
	if fps <= 0 {
		fps = 30
	}
	c := cs[i]
	left, right := c, c
	left.FrameFPS, right.FrameFPS = fps, fps
	right.ID = 0
	var at float64
	if c.FreezeDurationSec > 0 {
		first, second, valid := FreezeSplitDurations(c.FreezeDurationSec, fps, offset)
		if !valid {
			return nil, 0, errors.New("定格分割后每段至少为 0.04 秒")
		}
		left.FreezeDurationSec, right.FreezeDurationSec = first, second
		at = first
	} else {
		if offset <= 0 || offset >= c.Len() {
			return nil, 0, errors.New("split offset out of range")
		}
		speed := c.Speed
		if speed <= 0 {
			speed = 1
		}
		at = float64(offset) / (float64(fps) * speed)
		if c.Reverse {
			// Timeline offset advances from the last source frame.
			left.In, right.Out = c.Out-offset, c.Out-offset
		} else {
			left.Out, right.In = c.In+offset, c.In+offset
		}
	}
	out := slices.Clone(cs)
	out[i] = left
	out = slices.Insert(out, i+1, right)
	return out, at, nil
}

func Delete(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	return slices.Delete(slices.Clone(cs), i, i+1), nil
}

// MergeWithNext 把片段与其右邻片段合并。
// 要求同源；合并为并集区间 [min(in), max(out)]，保留第一段的 ID 与变换。
// 这样切割后移动/删除导致不再帧连续的同源片段仍可合并（合并结果为两段覆盖的源区间）。
// 不同源无法用单个 clip 表示，拒绝。
func MergeWithNext(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 || i+1 >= len(cs) {
		return nil, errors.New("no next clip")
	}
	a, b := cs[i], cs[i+1]
	if a.FreezeDurationSec > 0 || b.FreezeDurationSec > 0 {
		return nil, errors.New("定格片段不能合并")
	}
	if a.SourceID != b.SourceID {
		return nil, errors.New("clips not mergeable (different source)")
	}
	out := slices.Clone(cs)
	out[i].In = min(a.In, b.In)
	out[i].Out = max(a.Out, b.Out)
	out = slices.Delete(out, i+1, i+2)
	return out, nil
}

func Duplicate(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	c := cs[i]
	c.ID = 0
	return slices.Insert(slices.Clone(cs), i+1, c), nil
}

func InsertAfter(cs []TClip, afterClipID int64, nc TClip) ([]TClip, error) {
	// 确保新片段有默认值（粘贴/替换时可能未设置）
	if nc.Speed == 0 {
		nc.Speed = 1.0
	}
	if nc.Contrast == 0 {
		nc.Contrast = 1.0
	}
	if nc.Saturation == 0 {
		nc.Saturation = 1.0
	}
	if afterClipID == 0 {
		return slices.Insert(slices.Clone(cs), 0, nc), nil
	}
	i := indexOf(cs, afterClipID)
	if i < 0 {
		return nil, errors.New("anchor clip not found")
	}
	// 锚点在组内时，插到整组块之后，避免未分组新片段塞进组中间破坏组连续性(bug6 家族)
	if cs[i].GroupID != 0 {
		_, end := blockRange(cs, i)
		i = end
	}
	return slices.Insert(slices.Clone(cs), i+1, nc), nil
}

// blockRange 返回包含下标 idx 的"块"区间 [start,end]：
// 若该片段已分组，块为其所在组的连续 run；否则块就是它自身。
func blockRange(cs []TClip, idx int) (int, int) {
	g := cs[idx].GroupID
	if g == 0 {
		return idx, idx
	}
	start, end := idx, idx
	for start > 0 && cs[start-1].GroupID == g {
		start--
	}
	for end < len(cs)-1 && cs[end+1].GroupID == g {
		end++
	}
	return start, end
}

// MoveClipDir 把未分组片段按方向移动一个"块"：dir<0 左移、dir>0 右移。
// 关键修复(bug6)：相邻若是视频组，则整体跨越该组而非插入组内部。
// 到达边界则保持不变；已分组片段须用 MoveGroup，这里拒绝以免破坏组连续性。
func MoveClipDir(cs []TClip, clipID int64, dir int) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if cs[i].GroupID != 0 {
		return nil, errors.New("clip is grouped; use group move")
	}
	out := slices.Clone(cs)
	if dir == 0 {
		return out, nil
	}
	c := out[i]
	if dir > 0 {
		if i == len(out)-1 {
			return out, nil // 已在最右
		}
		_, nbEnd := blockRange(out, i+1) // 右邻块末尾
		out = slices.Delete(out, i, i+1)
		out = slices.Insert(out, nbEnd, c) // 删除 i 后，nbEnd 即为"块末尾之后"
		return out, nil
	}
	if i == 0 {
		return out, nil // 已在最左
	}
	nbStart, _ := blockRange(out, i-1) // 左邻块起点
	out = slices.Delete(out, i, i+1)
	out = slices.Insert(out, nbStart, c)
	return out, nil
}

// MoveBlockBefore 移动整个相邻块。beforeID=0 代表末尾，组内间隙不可用。
func MoveBlockBefore(cs []TClip, clipID, beforeID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	start, end := blockRange(cs, i)
	target := len(cs)
	if beforeID != 0 {
		target = indexOf(cs, beforeID)
		if target < 0 {
			return nil, errors.New("target clip not found")
		}
		first, _ := blockRange(cs, target)
		if target != first {
			return nil, errors.New("target gap is inside a group")
		}
	}
	if target >= start && target <= end+1 {
		return cs, nil
	}
	out := slices.Clone(cs)
	block := slices.Clone(cs[start : end+1])
	out = slices.Delete(out, start, end+1)
	if target > end {
		target -= len(block)
	}
	return slices.Insert(out, target, block...), nil
}
