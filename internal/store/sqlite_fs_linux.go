package store

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

func sqliteOnSMB(path string) bool {
	if path == "" || path == ":memory:" {
		return false
	}
	var info unix.Statfs_t
	err := unix.Statfs(path, &info)
	if os.IsNotExist(err) {
		err = unix.Statfs(filepath.Dir(path), &info)
	}
	magic := uint32(info.Type)
	return err == nil && (magic == unix.CIFS_SUPER_MAGIC || magic == unix.SMB2_SUPER_MAGIC)
}
