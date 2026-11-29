//go:build !windows

package api

import "os"

func flushTransferDirectory(dir *os.File) error {
	return dir.Sync()
}
