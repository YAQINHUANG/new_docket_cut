//go:build !linux

package api

import (
	"errors"
	"os"
)

// 尚无经验证的目录原子不覆盖原语的平台保留原资产，不能降级为可覆盖的 Rename。
func publishTransferDirectory(root *os.Root, from, to string) error {
	return errors.New("atomic directory publication unavailable on this platform")
}

func openTransferSubroot(parent *os.Root, rel string) (*os.Root, error) {
	return nil, errors.New("atomic no-follow directory access unavailable on this platform")
}
