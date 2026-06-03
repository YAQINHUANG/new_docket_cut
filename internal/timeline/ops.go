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

func Split(cs []TClip, clipID int64, offset int) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	c := cs[i]
	if offset <= 0 || offset >= c.Len() {
		return nil, errors.New("split offset out of range")
	}
	left := c
	left.Out = c.In + offset
	// 右半继承原片段的全部变换参数（仅 ID 置 0 表示新片段、In 改为切点）
	right := c
	right.ID = 0
	right.In = c.In + offset
	right.Out = c.Out
	out := slices.Clone(cs)
	out[i] = left
	out = slices.Insert(out, i+1, right)
	return out, nil
}

func Trim(cs []TClip, i int, newIn, newOut int) ([]TClip, error) {
	if i < 0 || i >= len(cs) {
		return nil, errors.New("index out of range")
	}
	if newIn < 0 || newOut <= newIn {
		return nil, errors.New("invalid trim range")
	}
	out := slices.Clone(cs)
	out[i].In = newIn
	out[i].Out = newOut
	return out, nil
}

func Delete(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	return slices.Delete(slices.Clone(cs), i, i+1), nil
}

func Reorder(cs []TClip, clipID int64, toIndex int) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if toIndex < 0 || toIndex >= len(cs) {
		return nil, errors.New("target index out of range")
	}
	out := slices.Clone(cs)
	c := out[i]
	out = slices.Delete(out, i, i+1)
	out = slices.Insert(out, toIndex, c)
	return out, nil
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
	if afterClipID == 0 {
		return slices.Insert(slices.Clone(cs), 0, nc), nil
	}
	i := indexOf(cs, afterClipID)
	if i < 0 {
		return nil, errors.New("anchor clip not found")
	}
	return slices.Insert(slices.Clone(cs), i+1, nc), nil
}
