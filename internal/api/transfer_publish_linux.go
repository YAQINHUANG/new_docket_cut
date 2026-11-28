//go:build linux

package api

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// 目录必须整体原子发布，且不能替换已有空目录；父句柄由受限 Root 打开。
func publishTransferDirectory(root *os.Root, from, to string) error {
	src, err := root.Open(filepath.Dir(from))
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := root.Open(filepath.Dir(to))
	if err != nil {
		return err
	}
	defer dst.Close()
	return unix.Renameat2(int(src.Fd()), filepath.Base(from), int(dst.Fd()), filepath.Base(to), unix.RENAME_NOREPLACE)
}

// 逐级 O_NOFOLLOW 取得允许根，不能让白名单组件在检查后被链接替换。
// /proc/self/fd 仅桥接本进程持有的目录句柄到 Go Root，不重新解析用户路径。
func openTransferSubroot(parent *os.Root, rel string) (*os.Root, error) {
	if !filepath.IsLocal(rel) {
		return nil, os.ErrInvalid
	}
	f, err := parent.Open(".")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fd, err := unix.Dup(int(f.Fd()))
	if err != nil {
		return nil, err
	}
	defer func() { unix.Close(fd) }()
	for _, part := range strings.Split(filepath.Clean(rel), string(os.PathSeparator)) {
		if part == "." {
			continue
		}
		next, err := unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if errors.Is(err, unix.ENOENT) {
			if err = unix.Mkdirat(fd, part, 0o755); err != nil && !errors.Is(err, unix.EEXIST) {
				return nil, err
			}
			next, err = unix.Openat(fd, part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		}
		if err != nil {
			return nil, err
		}
		unix.Close(fd)
		fd = next
	}
	return os.OpenRoot(fmt.Sprintf("/proc/self/fd/%d", fd))
}
