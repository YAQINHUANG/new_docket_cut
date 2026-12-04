package api

import (
	"os"

	"golang.org/x/sys/unix"
)

func renameTransferDirectory(src *os.File, from string, dst *os.File, to string) error {
	return unix.RenameatxNp(int(src.Fd()), from, int(dst.Fd()), to, unix.RENAME_EXCL)
}

func moveImportArtifactAt(src *os.File, from string, dst *os.File, to string, _ os.FileInfo) error {
	return renameTransferDirectory(src, from, dst, to)
}
