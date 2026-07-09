package relink

// Spec 描述一个源文件的规格，用于重链匹配判定。
type Spec struct {
	Hash        string
	Codec       string // 视频编码（h264/hevc/...），hash 不匹配时必须一致 (D1 v3.4)
	Width       int
	Height      int
	Fps         float64
	DurationSec float64
}

// Match 判定两个源规格是否可视为同一源。
//   - hash 相同 → 直接匹配（同一文件，仅路径变化，proxy 仍有效）。
//   - hash 不匹配或缺失 → 要求 codec 严格相等 + 分辨率严格相等 + 帧率/时长在 tol 容差内。
//
// 注意：hash 不匹配时 Match 仍可能返回 true（同规格不同文件，如重新转码后同分辨率的同一段视频）。
// 此时调用方应据此强制重新生成 proxy，否则会复用基于旧源生成的代理 → 预览与源不符 (D1 v3.4)。
// codec 严格相等是为了防止 h264→hevc 这类不同编码但同规格的文件被误匹配后 proxy 错误复用。
func Match(a, b Spec, tol float64) bool {
	if a.Hash != "" && a.Hash == b.Hash {
		return true
	}
	// hash 不匹配或缺失：codec 必须严格相等
	// （codec 为空时视为兼容旧数据，仍走后续规格匹配）
	if a.Codec != b.Codec {
		return false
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
