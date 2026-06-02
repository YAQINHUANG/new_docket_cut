package timeline

import "math"

func SecondsToFrames(sec float64, fps int) int {
	return int(math.Round(sec * float64(fps)))
}

func FramesToSeconds(frame, fps int) float64 {
	return float64(frame) / float64(fps)
}
