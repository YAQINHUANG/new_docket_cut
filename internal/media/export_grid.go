package media

import "math"

const exportAudioRate = 48000

type exportFrameSpan struct {
	start, end int64
}

func (s exportFrameSpan) frames() int64 { return s.end - s.start }

func (s exportFrameSpan) samples(fps int) int64 {
	// Round cumulative sample positions too, since not every output FPS
	// divides 48 kHz. The differences still telescope across the edit.
	at := func(frame int64) int64 {
		return (frame*exportAudioRate + int64(fps)/2) / int64(fps)
	}
	return at(s.end) - at(s.start)
}

// exportFrameGrid rounds each absolute timeline boundary once. The output
// span is the difference between adjacent boundaries, so splitting a clip
// cannot grow the project. A sub-frame span can occupy zero output frames.
func exportFrameGrid(clips []ExportClipV2, fps int) []exportFrameSpan {
	spans := make([]exportFrameSpan, len(clips))
	if fps <= 0 {
		return spans
	}
	var sec, compensation float64
	var boundary int64
	firstPositive := -1
	for i, clip := range clips {
		duration := clip.DurationSec()
		if duration > 0 {
			if firstPositive < 0 {
				firstPositive = i
			}
			y := duration - compensation
			sum := sec + y
			compensation = (sum - sec) - y
			sec = sum
		}
		end := int64(math.Floor(sec*float64(fps) + .5 + 1e-7))
		spans[i] = exportFrameSpan{boundary, end}
		boundary = end
	}
	// Preserve the frame at time zero when the entire timeline is sub-frame.
	if boundary == 0 && firstPositive >= 0 {
		spans[firstPositive].end = 1
		for i := firstPositive + 1; i < len(spans); i++ {
			spans[i] = exportFrameSpan{1, 1}
		}
	}
	return spans
}

func ExportDurationSec(clips []ExportClipV2, fps int) float64 {
	if len(clips) == 0 || fps <= 0 {
		return 0
	}
	grid := exportFrameGrid(clips, fps)
	return float64(grid[len(grid)-1].end) / float64(fps)
}
