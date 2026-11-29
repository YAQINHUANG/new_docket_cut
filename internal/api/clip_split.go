package api

import (
	"context"

	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

// timelineSplits tracks clip identities across operations on the current
// timeline, including a later split or deletion of an unsaved fragment.
type timelineSplits struct {
	cuts []store.ClipKeyframeSplit
}

func (edits *timelineSplits) apply(clips []timeline.TClip, index, offset, fps int) ([]timeline.TClip, error) {
	result, at, err := timeline.SplitAt(clips, index, offset, fps)
	if err != nil {
		return nil, err
	}
	right := -int64(len(edits.cuts) + 1)
	result[index+1].ID = right
	edits.cuts = append(edits.cuts, store.ClipKeyframeSplit{
		LeftRef: result[index].ID, RightRef: right, AtSec: at,
	})
	return result, nil
}

func (edits *timelineSplits) save(ctx context.Context, st *store.Store, pid int64, clips []timeline.TClip, tails ...store.ClipEditTail) ([]store.Clip, error) {
	inputs := toClipInputs(clips)
	if len(edits.cuts) == 0 {
		return st.EditClips(ctx, pid, inputs, tails...)
	}
	refs := make([]int64, len(inputs))
	for i := range inputs {
		refs[i] = inputs[i].ID
		if inputs[i].ID < 0 {
			inputs[i].ID = 0
		}
	}
	return st.EditClipsWithSplits(ctx, pid, inputs, refs, edits.cuts, tails...)
}
