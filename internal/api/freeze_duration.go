package api

import (
	"database/sql"
	"errors"
	"math"
	"slices"

	"github.com/gin-gonic/gin"

	"videoeditor/internal/media"
	"videoeditor/internal/store"
	"videoeditor/internal/timeline"
)

var errFreezeDurationUnchanged = errors.New("freeze duration unchanged")

func (s *server) freezeFrameFPS(clip timeline.TClip) (int, error) {
	if clip.FrameFPS > 0 {
		return clip.FrameFPS, nil
	}
	source, err := s.d.Store.GetSource(clip.SourceID)
	if err != nil {
		return 0, err
	}
	return effectiveFPS(source.Fps, s.d.FPS), nil
}

// editFreezeDuration holds one source frame for a duration on the project timeline.
// The other fragments retain their original playback directions and source references.
func (s *server) editFreezeDuration(c *gin.Context, pid, cid int64, frame int, duration float64) ([]store.Clip, []store.Clip, error) {
	if math.IsNaN(duration) || duration < 0.04 || duration > 30 {
		return nil, nil, errors.New("定格时长须为 0.04～30 秒")
	}
	var selected int
	var splitFirst, splitLast bool
	var frameStart, frameEnd float64
	after, before, err := s.editWithHistorySnapshot(c, pid, func(clips []timeline.TClip) ([]timeline.TClip, error) {
		selected = slices.IndexFunc(clips, func(clip timeline.TClip) bool { return clip.ID == cid })
		if selected < 0 {
			return nil, errors.New("clip not found")
		}
		clip := clips[selected]
		result := slices.Clone(clips)
		if clip.FreezeDurationSec > 0 {
			if clip.FreezeDurationSec == duration {
				return nil, errFreezeDurationUnchanged
			}
			result[selected].FreezeDurationSec = duration
			return result, nil
		}
		if frame < clip.In || frame >= clip.Out {
			return nil, errors.New("frame must be within the clip range")
		}
		fps, err := s.freezeFrameFPS(clip)
		if err != nil {
			return nil, err
		}
		speed := clip.Speed
		if speed <= 0 {
			speed = 1
		}
		before, after := clip, clip
		before.Out, after.In = frame, frame+1
		offset := frame - clip.In
		if clip.Reverse {
			before, after = after, before
			offset = clip.Out - 1 - frame
		}
		frameStart = float64(offset) / (float64(fps) * speed)
		frameEnd = float64(offset+1) / (float64(fps) * speed)
		hold := clip
		hold.In, hold.Out, hold.FrameFPS = frame, frame+1, fps
		hold.FreezeDurationSec, hold.Speed, hold.Reverse = duration, 1, false
		replacement := make([]timeline.TClip, 0, 3)
		if before.In < before.Out {
			splitFirst = true
			replacement = append(replacement, before)
			hold.ID = 0
		}
		replacement = append(replacement, hold)
		if after.In < after.Out {
			splitLast = true
			after.ID = 0
			replacement = append(replacement, after)
		}
		return slices.Replace(result, selected, selected+1, replacement...), nil
	}, func(tx *sql.Tx, after []store.Clip) error {
		// Updating a previously held frame retains its own editing history.
		if frameEnd == 0 {
			return nil
		}
		holdIndex := selected
		if splitFirst {
			holdIndex++
		}
		hold := &after[holdIndex]
		frames, err := store.ListKeyframesInTx(tx, cid)
		if err != nil {
			return err
		}
		var rightID int64
		if splitLast {
			rightID = after[holdIndex+1].ID
		}
		// The hold uses the evaluated properties of the displayed frame.
		if err := applyFreezeFrameProperties(tx, hold, frames, frameStart); err != nil {
			return err
		}
		if _, err = store.TransferKeyframesInTx(tx, cid, rightID,
			func(kf store.Keyframe) bool { return kf.TimeSec >= frameEnd },
			func(kf store.Keyframe) float64 { return kf.TimeSec - frameEnd }); err != nil {
			return err
		}
		// Keys within the replaced source frame must not animate the hold.
		_, err = tx.Exec("DELETE FROM keyframes WHERE clip_id=? AND time_sec>=?", cid, frameStart)
		return err
	})
	if errors.Is(err, errFreezeDurationUnchanged) {
		current, readErr := s.d.Store.ListClips(pid)
		return current, nil, readErr
	}
	return after, before, err
}

func applyFreezeFrameProperties(tx *sql.Tx, clip *store.Clip, frames []store.Keyframe, at float64) error {
	byProperty := make(map[string][]media.ExportKeyframe)
	for _, f := range frames {
		if validateKeyframeValue(f.Property, f.Value) {
			byProperty[f.Property] = append(byProperty[f.Property], media.ExportKeyframe{TimeSec: f.TimeSec, Value: f.Value, Easing: f.Easing})
		}
	}
	value := func(property string, original float64) float64 {
		if v, ok := media.InterpolateKeyframes(byProperty[property], at); ok {
			return v
		}
		return original
	}
	clip.TX, clip.TY = value("tx", clip.TX), value("ty", clip.TY)
	clip.Scale, clip.Rotation = value("scale", clip.Scale), value("rotation", clip.Rotation)
	clip.Brightness = value("brightness", clip.Brightness)
	clip.Contrast = value("contrast", clip.Contrast)
	clip.Saturation = value("saturation", clip.Saturation)
	_, err := tx.Exec(`UPDATE clips SET tx=?,ty=?,scale=?,rotation=?,brightness=?,contrast=?,saturation=? WHERE id=?`,
		clip.TX, clip.TY, clip.Scale, clip.Rotation, clip.Brightness, clip.Contrast, clip.Saturation, clip.ID)
	return err
}
