package store

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// FileEntryIdentity identifies a filesystem entry independently of its contents.
func FileEntryIdentity(path string, info os.FileInfo) string {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Ino == 0 {
		return ""
	}
	fd, err := unix.Open(path, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return ""
	}
	defer unix.Close(fd)
	var current unix.Stat_t
	if err := unix.Fstat(fd, &current); err != nil || current.Dev != stat.Dev || current.Ino != stat.Ino {
		return ""
	}
	var fs unix.Statfs_t
	if err := unix.Fstatfs(fd, &fs); err != nil {
		return ""
	}
	return fmt.Sprintf("%x/%x/%x/%x", stat.Dev, fs.Fsid.Val[0], fs.Fsid.Val[1], stat.Ino)
}
