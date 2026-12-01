package api

import (
	"errors"
	"os"

	"golang.org/x/sys/unix"
)

var renameNoReplaceAt = unix.Renameat2

func renameTransferDirectory(src *os.File, from string, dst *os.File, to string) error {
	return renameNoReplaceAt(int(src.Fd()), from, int(dst.Fd()), to, unix.RENAME_NOREPLACE)
}

func moveImportArtifactAt(src *os.File, from string, dst *os.File, to string, directory bool) error {
	err := renameTransferDirectory(src, from, dst, to)
	if directory || !exclusiveRenameUnavailable(err) {
		return err
	}
	// Linux NFS rejects rename flags. A hard link publishes the complete file
	// atomically and fails if the destination exists. Only unlink from a
	// controlled source directory, such as staging or a deletion vault.
	info, statErr := src.Stat()
	if statErr != nil || !controlledCleanupDir(info) {
		return errors.Join(errCleanupUnsupported, err, statErr)
	}
	srcFD, dstFD := int(src.Fd()), int(dst.Fd())
	var before, published unix.Stat_t
	if err := unix.Fstatat(srcFD, from, &before, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if before.Mode&unix.S_IFMT != unix.S_IFREG {
		return errCleanupIdentity
	}
	if err := unix.Linkat(srcFD, from, dstFD, to, 0); err != nil {
		return err
	}
	if err := unix.Fstatat(dstFD, to, &published, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if published.Dev != before.Dev || published.Ino != before.Ino {
		return errCleanupIdentity
	}
	return unix.Unlinkat(srcFD, from, 0)
}
