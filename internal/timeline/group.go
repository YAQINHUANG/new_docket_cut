package timeline

import (
	"errors"
	"slices"
)

// groupIndices 返回属于 groupID 的片段在 cs 中的下标(按当前顺序)。
func groupIndices(cs []TClip, groupID int64) []int {
	var idx []int
	for i, c := range cs {
		if c.GroupID == groupID {
			idx = append(idx, i)
		}
	}
	return idx
}

// NewGroup 把未分组的 clipID 设为新组 newID。
func NewGroup(cs []TClip, clipID int64, newID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if cs[i].GroupID != 0 {
		return nil, errors.New("clip already grouped")
	}
	out := slices.Clone(cs)
	out[i].GroupID = newID
	return out, nil
}

// JoinGroup 把未分组的 clipID 并入 groupID，并重排到该组块末尾，保持块连续。
func JoinGroup(cs []TClip, clipID int64, groupID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	if cs[i].GroupID != 0 {
		return nil, errors.New("clip already grouped")
	}
	if len(groupIndices(cs, groupID)) == 0 {
		return nil, errors.New("group not found")
	}
	out := slices.Clone(cs)
	c := out[i]
	c.GroupID = groupID
	out = slices.Delete(out, i, i+1)
	gi := groupIndices(out, groupID)
	insertAt := gi[len(gi)-1] + 1
	out = slices.Insert(out, insertAt, c)
	return out, nil
}

// LeaveGroup 把 clipID 移出其组：清 group_id 并移到剩余组块之后，保持其余连续。
func LeaveGroup(cs []TClip, clipID int64) ([]TClip, error) {
	i := indexOf(cs, clipID)
	if i < 0 {
		return nil, errors.New("clip not found")
	}
	g := cs[i].GroupID
	if g == 0 {
		return nil, errors.New("clip not grouped")
	}
	out := slices.Clone(cs)
	c := out[i]
	c.GroupID = 0
	out = slices.Delete(out, i, i+1)
	rem := groupIndices(out, g)
	if len(rem) == 0 {
		out = slices.Insert(out, i, c)
	} else {
		out = slices.Insert(out, rem[len(rem)-1]+1, c)
	}
	return out, nil
}

// DeleteGroup 删除 groupID 的全部片段。
func DeleteGroup(cs []TClip, groupID int64) ([]TClip, error) {
	if len(groupIndices(cs, groupID)) == 0 {
		return nil, errors.New("group not found")
	}
	out := make([]TClip, 0, len(cs))
	for _, c := range cs {
		if c.GroupID != groupID {
			out = append(out, c)
		}
	}
	return out, nil
}

// DuplicateGroup 在原组块之后插入整块副本，副本为新组 newID、ID=0。
func DuplicateGroup(cs []TClip, groupID int64, newID int64) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	end := gi[len(gi)-1]
	copies := make([]TClip, 0, len(gi))
	for _, idx := range gi {
		c := cs[idx]
		c.ID = 0
		c.GroupID = newID
		copies = append(copies, c)
	}
	out := slices.Clone(cs)
	out = slices.Insert(out, end+1, copies...)
	return out, nil
}

// MoveGroup 整组块与相邻"块"交换：dir<0 左移、dir>0 右移；到边界则不动。
// 相邻块若是另一个视频组，则整体跨越该组(不拆散对方组，bug6 家族)。
func MoveGroup(cs []TClip, groupID int64, dir int) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	start, end := gi[0], gi[len(gi)-1]
	out := slices.Clone(cs)
	if dir < 0 {
		if start == 0 {
			return out, nil
		}
		nbStart, _ := blockRange(out, start-1) // 左邻块(单片段或整组)
		block := slices.Clone(out[nbStart:start])
		out = slices.Delete(out, nbStart, start)
		// 删除左邻块后本组整体左移 (start-nbStart)，把邻块插到本组之后
		out = slices.Insert(out, end-(start-nbStart)+1, block...)
	} else {
		if end == len(cs)-1 {
			return out, nil
		}
		_, nbEnd := blockRange(out, end+1) // 右邻块(单片段或整组)
		block := slices.Clone(out[end+1 : nbEnd+1])
		out = slices.Delete(out, end+1, nbEnd+1)
		out = slices.Insert(out, start, block...)
	}
	return out, nil
}

// Dissolve 解散：清除该组所有片段的 group_id。
func Dissolve(cs []TClip, groupID int64) ([]TClip, error) {
	gi := groupIndices(cs, groupID)
	if len(gi) == 0 {
		return nil, errors.New("group not found")
	}
	out := slices.Clone(cs)
	for _, idx := range gi {
		out[idx].GroupID = 0
	}
	return out, nil
}
