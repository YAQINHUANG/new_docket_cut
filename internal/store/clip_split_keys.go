package store

import (
	"database/sql"
	"fmt"
)

// ClipKeyframeSplit identifies both fragments before SQLite allocates new IDs.
// Original clips use positive references and new fragments use negative ones.
type ClipKeyframeSplit struct {
	LeftRef, RightRef int64
	AtSec             float64
}

type splitKeyframes struct {
	refs []int64
	cuts []ClipKeyframeSplit
}

func (s splitKeyframes) apply(tx *sql.Tx, original []Keyframe, after []Clip) error {
	if len(s.refs) != len(after) {
		return fmt.Errorf("split keyframe references do not match persisted clips")
	}
	destinations := make(map[int64]int64, len(after))
	for i, clip := range after {
		ref := s.refs[i]
		if ref == 0 || destinations[ref] != 0 {
			return fmt.Errorf("split keyframe reference must be unique")
		}
		destinations[ref] = clip.ID
	}
	affected := make(map[int64]bool, len(s.cuts))
	for _, cut := range s.cuts {
		if cut.LeftRef > 0 {
			affected[cut.LeftRef] = true
		}
	}
	keys := make(map[int64][]Keyframe)
	for _, key := range original {
		if affected[key.ClipID] {
			keys[key.ClipID] = append(keys[key.ClipID], key)
		}
	}
	for _, cut := range s.cuts {
		left := keys[cut.LeftRef]
		kept := left[:0]
		for _, key := range left {
			// The cut belongs to the right fragment. Allow for the
			// floating-point error in a cut on a previously split fragment.
			if key.TimeSec < cut.AtSec-1e-9 {
				kept = append(kept, key)
				continue
			}
			key.TimeSec = max(0, key.TimeSec-cut.AtSec)
			keys[cut.RightRef] = append(keys[cut.RightRef], key)
		}
		keys[cut.LeftRef] = kept
	}
	assigned := make(map[int64]Keyframe)
	for ref, group := range keys {
		if id := destinations[ref]; id != 0 {
			for _, key := range group {
				key.ClipID = id
				assigned[key.ID] = key
			}
		}
	}
	for _, key := range original {
		if !affected[key.ClipID] {
			continue
		}
		dest, hasDestination := assigned[key.ID]
		oldClipSurvives := destinations[key.ClipID] != 0
		switch {
		case !hasDestination && oldClipSurvives:
			if _, err := tx.Exec("DELETE FROM keyframes WHERE id=?", key.ID); err != nil {
				return err
			}
		case !hasDestination || dest == key:
			continue
		case oldClipSurvives:
			changed, err := rowChanged(tx.Exec("UPDATE keyframes SET clip_id=?,time_sec=? WHERE id=?",
				dest.ClipID, dest.TimeSec, dest.ID))
			if err != nil {
				return err
			}
			if !changed {
				return fmt.Errorf("keyframe missing during split")
			}
		default:
			// ReplaceClipsTx removed the original clip and its keys. Put
			// the surviving descendants' keys back with their original IDs.
			if err := insertSnapshotKeyframe(tx, dest); err != nil {
				return err
			}
		}
	}
	return nil
}

func insertSnapshotKeyframe(tx *sql.Tx, key Keyframe) error {
	_, err := tx.Exec("INSERT INTO keyframes(id,clip_id,property,time_sec,value,easing,created_at) VALUES(NULLIF(?,0),?,?,?,?,?,COALESCE(NULLIF(?,''),CURRENT_TIMESTAMP))",
		key.ID, key.ClipID, key.Property, key.TimeSec, key.Value, key.Easing, key.CreatedAt)
	return err
}
