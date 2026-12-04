//go:build !linux && !darwin && !windows

package api

import (
	"errors"
	"os"
)

// 缺少原子不覆盖原语的平台拒绝发布并保留原资产。
func publishTransferAt(src *os.File, from string, dst *os.File, to string, directory bool) error {
	return errors.New("atomic transfer publication unavailable on this platform")
}

func openTransferChild(parent *os.File, part string, create bool) (*os.File, error) {
	return nil, errors.New("atomic no-follow directory access unavailable on this platform")
}

func moveImportArtifactAt(*os.File, string, *os.File, string, os.FileInfo) error {
	return errCleanupUnsupported
}
