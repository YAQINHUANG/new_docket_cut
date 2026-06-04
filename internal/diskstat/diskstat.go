package diskstat

// LowSpace 判断剩余比例是否低于阈值。
func LowSpace(free, threshold float64) bool { return free < threshold }
