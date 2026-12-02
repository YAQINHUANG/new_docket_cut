package media

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type exportColorChange struct {
	at    float64
	color VideoColor
}

// PrepareExportColors locates changes in the source's coded color settings.
// Sample keyframes on the verified input so a new coded sequence does not
// reset the timeline or use the preceding sequence's conversion.
func PrepareExportColors(ctx context.Context, ffprobe string, clips []ExportClipV2) error {
	ends := make(map[string]float64)
	for _, clip := range clips {
		ends[clip.SrcPath] = max(ends[clip.SrcPath], clip.OutSec)
	}
	changes := make(map[string][]exportColorChange, len(ends))
	for path, end := range ends {
		meta, err := ProbeMetadata(ctx, ffprobe, path)
		if err != nil {
			return err
		}
		if !Supported(meta.Codec) {
			continue
		}
		frames, err := probeDecodedColors(ctx, ffprobe, path, "%"+trimNum(meta.startTimeSec+end+1), true)
		if err != nil {
			return err
		}
		var previous videoColorTags
		var marks []exportColorChange
		for _, frame := range frames {
			pts, err := strconv.ParseFloat(frame.Timestamp, 64)
			if err != nil || pts < max(meta.startTimeSec, meta.videoStartTimeSec)-0.000001 {
				continue
			}
			tags := frame.videoColorTags.withDefaults(meta.colorTags)
			if len(marks) == 0 || tags != previous {
				marks = append(marks, exportColorChange{
					at:    max(0, pts-meta.startTimeSec),
					color: classifyVideoColor(tags.Transfer, tags.Primaries, tags.Matrix),
				})
				previous = tags
			}
		}
		changes[path] = marks
	}
	for i := range clips {
		clip := &clips[i]
		marks := changes[clip.SrcPath]
		if len(marks) < 2 {
			continue
		}
		clip.preserveVideoState = true
		for _, mark := range marks[1:] {
			if mark.at > clip.InSec+0.000001 && mark.at < clip.OutSec-0.000001 {
				clip.colorChanges = append(clip.colorChanges, mark)
			}
		}
	}
	return nil
}

func (clip ExportClipV2) writeColorSpans(fc *strings.Builder, input, fps int, frames int64, label string) {
	type span struct {
		clip   ExportClipV2
		frames int64
	}
	var spans []span
	part := clip
	var offset int64
	for _, mark := range clip.colorChanges {
		end := min(frames, int64(math.Ceil((mark.at-clip.InSec)/clip.playbackSpeed()*float64(fps)-0.000001)))
		if end > offset {
			part.OutSec = mark.at
			spans = append(spans, span{part, end - offset})
		}
		part.InSec, part.LeadingFrameSec, part.Color = mark.at, nil, mark.color
		offset = end
	}
	if offset < frames {
		part.OutSec = clip.OutSec
		spans = append(spans, span{part, frames - offset})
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
	fmt.Fprintf(fc, "concat=n=%d:v=1:a=0,settb=expr=1/%d,setpts=N", len(spans), fps)
}
