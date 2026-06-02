package timeline

import "fmt"

// FitScale 计算把 src 适配进 out 画框的基础缩放（contain 取较小、cover 取较大）。
func FitScale(srcW, srcH, outW, outH int, mode string) float64 {
	sx := float64(outW) / float64(srcW)
	sy := float64(outH) / float64(srcH)
	if mode == "cover" {
		if sx > sy {
			return sx
		}
		return sy
	}
	if sx < sy {
		return sx
	}
	return sy
}

// Timecode 把帧号格式化为 HH:MM:SS:FF，秒向下取整。
func Timecode(frame, fps int) string {
	if fps <= 0 {
		fps = 30
	}
	totalSec := frame / fps
	ff := frame % fps
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	s := totalSec % 60
	return fmt.Sprintf("%02d:%02d:%02d:%02d", h, m, s, ff)
}
