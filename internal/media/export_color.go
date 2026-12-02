package media

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

type exportColorChange struct {
	at    float64
	color VideoColor
}

// PrepareExportColors samples coded video changes only in retained ranges.
// Earlier decoded frames must not reset the filters for a retained clip.
func PrepareExportColors(ctx context.Context, ffprobe string, clips []ExportClipV2) error {
	groups := make(map[string][]int)
	for i, clip := range clips {
		groups[clip.SrcPath] = append(groups[clip.SrcPath], i)
	}
	for path, indices := range groups {
		meta, err := ProbeMetadata(ctx, ffprobe, path)
		if err != nil {
			return err
		}
		if !Supported(meta.Codec) {
			continue
		}
		sort.Slice(indices, func(i, j int) bool { return clips[indices[i]].InSec < clips[indices[j]].InSec })
		for len(indices) > 0 {
			start, end := clips[indices[0]].InSec, clips[indices[0]].OutSec
			n := 1
			for n < len(indices) && clips[indices[n]].InSec <= end {
				end = max(end, clips[indices[n]].OutSec)
				n++
			}
			marks, err := findVideoColorChanges(ctx, ffprobe, path, meta, start, end)
			if err != nil {
				return err
			}
			for _, i := range indices[:n] {
				clip := &clips[i]
				clip.preserveVideoState = true
				for _, mark := range marks {
					if mark.at > clip.InSec+0.000001 && mark.at < clip.OutSec-0.000001 {
						clip.colorChanges = append(clip.colorChanges, mark)
					}
				}
			}
			indices = indices[n:]
		}
	}
	return nil
}

func findVideoColorChanges(ctx context.Context, ffprobe, path string, meta Meta, start, end float64) ([]exportColorChange, error) {
	seek := ""
	if start > 0 {
		seek = trimNum(max(meta.startTimeSec+start, meta.videoStartTimeSec))
	}
	frames, err := probeDecodedColors(ctx, ffprobe, path, seek+"%"+trimNum(meta.startTimeSec+end+1), true)
	if err != nil {
		return nil, err
	}
	var previous videoEncoding
	seen := false
	var marks []exportColorChange
	for _, frame := range frames {
		pts, err := strconv.ParseFloat(frame.Timestamp, 64)
		if err != nil || pts < max(meta.startTimeSec, meta.videoStartTimeSec)-0.000001 {
			continue
		}
		frame.videoColorTags = frame.videoColorTags.withDefaults(meta.colorTags)
		if seen && frame.videoEncoding != previous {
			marks = append(marks, exportColorChange{at: max(0, pts-meta.startTimeSec), color: frame.videoEncoding.conversion()})
		}
		seen, previous = true, frame.videoEncoding
	}
	return marks, nil
}

func (clip ExportClipV2) writeColorSpans(fc *strings.Builder, input int, fps float64, frames int64, label string) {
	type span struct {
		clip   ExportClipV2
		frames int64
	}
	var spans []span
	part := clip
	var offset int64
	for _, mark := range clip.colorChanges {
		end := int64(math.Ceil((mark.at-clip.InSec)/clip.playbackSpeed()*fps - 0.000001))
		if frames > 0 {
			end = min(frames, end)
		}
		if end > offset {
			part.OutSec = mark.at
			spans = append(spans, span{part, end - offset})
		}
		part.InSec, part.LeadingFrameSec, part.Color = mark.at, nil, mark.color
		offset = end
	}
	if frames == 0 || offset < frames {
		part.OutSec = clip.OutSec
		spans = append(spans, span{part, max(0, frames-offset)})
	}

	fmt.Fprintf(fc, "[%d:v]split=%d", input, len(spans))
	for i := range spans {
		fmt.Fprintf(fc, "[%sIn%d]", label, i)
	}
	for i, span := range spans {
		fmt.Fprintf(fc, ";[%sIn%d]", label, i)
		span.clip.writeVisibleVideo(fc)
		if span.clip.Color.sdrFilters() == "" {
			fc.WriteString(",scale=out_color_matrix=bt709:out_range=tv,format=yuv420p")
		}
		fc.WriteString(",setparams=range=limited:color_primaries=bt709:color_trc=bt709:colorspace=bt709")
		span.clip.writeVideoTiming(fc, fps, span.frames)
		fmt.Fprintf(fc, "[%sOut%d]", label, i)
	}
	fc.WriteByte(';')
	for i := range spans {
		fmt.Fprintf(fc, "[%sOut%d]", label, i)
	}
	fmt.Fprintf(fc, "concat=n=%d:v=1:a=0,settb=expr=1/%s,setpts=N", len(spans), trimNum(fps))
}
