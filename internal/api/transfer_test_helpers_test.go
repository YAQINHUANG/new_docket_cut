package api

import (
	"path/filepath"
	"testing"
)

func canonicalTransferTempDir(t *testing.T) string {
	t.Helper()
	// macOS 的临时目录路径可能经过 /var 或 /tmp 链接。正规目标使用实际目录路径。
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
