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
