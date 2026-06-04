package media

import "testing"

// 旋转源：ffmpeg 解码会按显示朝向自动旋转，故计算导出 scale 必须用显示维度(90/270 交换宽高)，
// 否则用原始维度算出的 scale 会把竖屏帧拉伸成横屏(issue: 9:16源→16:9输出失真)。
func TestDisplayDims(t *testing.T) {
	cases := []struct{ w, h, rot, ww, hh int }{
		{3840, 2160, 270, 2160, 3840}, // 竖拍横存(rot270) → 显示为竖屏
		{3840, 2160, 90, 2160, 3840},
		{1920, 1080, 0, 1920, 1080},   // 无旋转不变
		{1920, 1080, 180, 1920, 1080}, // 180 不换宽高
		{1080, 1920, 0, 1080, 1920},   // 原生竖屏不变
	}
	for _, c := range cases {
		w, h := DisplayDims(c.w, c.h, c.rot)
		if w != c.ww || h != c.hh {
			t.Fatalf("DisplayDims(%d,%d,%d)=%dx%d want %dx%d", c.w, c.h, c.rot, w, h, c.ww, c.hh)
		}
	}
}
