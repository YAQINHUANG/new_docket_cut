//go:build linux || darwin

package api

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

func openTransferChild(parent *os.File, part string, create bool) (*os.File, error) {
	const flags = unix.O_RDONLY | unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC
	fd, err := unix.Openat(int(parent.Fd()), part, flags, 0)
	if create && errors.Is(err, unix.ENOENT) {
		if err = unix.Mkdirat(int(parent.Fd()), part, 0o755); err != nil && !errors.Is(err, unix.EEXIST) {
			return nil, err
		}
		fd, err = unix.Openat(int(parent.Fd()), part, flags, 0)
	}
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), part), nil
}

func publishTransferAt(src *os.File, from string, dst *os.File, to string, directory bool) error {
	if directory {
		return renameTransferDirectory(src, from, dst, to)
	}
	return unix.Linkat(int(src.Fd()), from, int(dst.Fd()), to, 0)
}

// 导入发布移动本任务的产物，拒绝覆盖已存在的对象。
func moveImportArtifactAt(src *os.File, from string, dst *os.File, to string, _ bool) error {
	return renameTransferDirectory(src, from, dst, to)
}
