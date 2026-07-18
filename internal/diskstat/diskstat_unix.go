//go:build !windows

package diskstat

import "syscall"

func safeDiv(free, total float64) float64 {
	if total == 0 {
		return 0
	}
	return free / total
}

func FreeRatio(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	free := float64(st.Bavail) * float64(st.Bsize)
	total := float64(st.Blocks) * float64(st.Bsize)
	return safeDiv(free, total), nil
}

// DiskStats 返回 path 所在磁盘的剩余字节数与总容量字节数 (v5.10)。
// 用于 GetDataDirUsage 计算磁盘剩余空间，触发清理判断。
func DiskStats(path string) (free, total int64, err error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	free = int64(st.Bavail) * int64(st.Bsize)
	total = int64(st.Blocks) * int64(st.Bsize)
	return free, total, nil
}
