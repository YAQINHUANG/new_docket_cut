//go:build windows

package diskstat

import (
	"golang.org/x/sys/windows"
)

func FreeRatio(path string) (float64, error) {
	var free, total uint64
	if err := windows.GetDiskFreeSpaceEx(windows.StringToUTF16Ptr(path), &free, &total, nil); err != nil {
		return 0, err
	}
	if total == 0 {
		return 0, nil
	}
	return float64(free) / float64(total), nil
}

// DiskStats 返回 path 所在磁盘的剩余字节数与总容量字节数 (v5.10)。
// 用于 GetDataDirUsage 计算磁盘剩余空间，触发清理判断。
func DiskStats(path string) (free, total int64, err error) {
	var freeU, totalU uint64
	if err := windows.GetDiskFreeSpaceEx(windows.StringToUTF16Ptr(path), &freeU, &totalU, nil); err != nil {
		return 0, 0, err
	}
	return int64(freeU), int64(totalU), nil
}
