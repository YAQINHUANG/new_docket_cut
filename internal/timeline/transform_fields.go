package timeline

import (
	"fmt"
	"math"
)

// ValidateTransformField 是 AI 生成和应用共用的数值字段规则。
// 几何字段沿用既有范围，只拒绝非有限数；不为本次整改新增几何限制。
func ValidateTransformField(name string, value float64) error {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return fmt.Errorf("字段 %q 必须是有限数", name)
	}
	var low, high float64
	switch name {
	case "tx", "ty", "scale", "rotation":
		return nil
	case "brightness", "temperature", "tint":
		low, high = -1, 1
	case "contrast", "saturation":
		low, high = 0, 3
	case "fade_in_sec", "fade_out_sec":
		low, high = 0, 60
	default:
		return fmt.Errorf("未知字段 %q", name)
	}
	if value < low || value > high {
		return fmt.Errorf("字段 %q 超出范围 [%v, %v]", name, low, high)
	}
	return nil
}
