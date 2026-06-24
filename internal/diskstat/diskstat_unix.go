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
