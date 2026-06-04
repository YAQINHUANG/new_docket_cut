package relink

// Spec 描述一个源文件的规格，用于重链匹配判定。
type Spec struct {
	Hash        string
	Width       int
	Height      int
	Fps         float64
	DurationSec float64
}

// Match 判定两个源规格是否可视为同一源。
// hash 相同则直接匹配；否则要求 分辨率严格相等 且 帧率/时长在 tol 容差内。
func Match(a, b Spec, tol float64) bool {
	if a.Hash != "" && a.Hash == b.Hash {
		return true
	}
	if a.Width != b.Width || a.Height != b.Height {
		return false
	}
	return within(a.Fps, b.Fps, tol) && within(a.DurationSec, b.DurationSec, tol)
}

func within(a, b, tol float64) bool {
	if a == 0 {
		return b == 0
	}
	d := (b - a) / a
	if d < 0 {
		d = -d
	}
	return d <= tol
}
