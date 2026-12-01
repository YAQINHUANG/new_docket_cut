package api

import (
	"errors"
	"fmt"
	"log"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

var renameNoReplaceAt = unix.Renameat2

func renameTransferDirectory(src *os.File, from string, dst *os.File, to string) error {
	return renameNoReplaceAt(int(src.Fd()), from, int(dst.Fd()), to, unix.RENAME_NOREPLACE)
}

func moveImportArtifactAt(src *os.File, from string, dst *os.File, to string, expected os.FileInfo) error {
	err := renameTransferDirectory(src, from, dst, to)
	if expected.IsDir() || !exclusiveRenameUnavailable(err) {
		return err
	}
	// Linux NFS rejects rename flags. A hard link publishes the complete file
	// atomically and fails if the destination exists. Pin the source while
	// linking so a replacement in a group-writable directory can't be published.
	info, statErr := src.Stat()
	if statErr != nil {
		return errors.Join(errCleanupUnsupported, err, statErr)
	}
	controlled := controlledCleanupDir(info)
	if !controlled {
		if err := cleanupDirCapability(src, true); err != nil {
			return err
		}
	}
	srcFD, dstFD := int(src.Fd()), int(dst.Fd())
	fd, err := unix.Openat(srcFD, from, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	source := os.NewFile(uintptr(fd), from)
	defer source.Close()
	before, err := source.Stat()
	if err != nil || !before.Mode().IsRegular() || !os.SameFile(expected, before) {
		return errors.Join(errCleanupIdentity, err)
	}
	if err := unix.Linkat(unix.AT_FDCWD, publishDescriptorPath(source), dstFD, to, unix.AT_SYMLINK_FOLLOW); err != nil {
		return err
	}
	var published unix.Stat_t
	if err := unix.Fstatat(dstFD, to, &published, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return err
	}
	if stat := before.Sys().(*syscall.Stat_t); published.Dev != stat.Dev || published.Ino != stat.Ino {
		return errCleanupIdentity
	}
	// The published link already identifies the complete file. If the old
	// name changes or cannot be removed, leave it for ownership-aware cleanup.
	if err := removePublishedSource(src, from, source, controlled); err != nil {
		log.Printf("publication: retained staging name (%T)", err)
	}
	return nil
}

func publishDescriptorPath(file *os.File) string {
	return fmt.Sprintf("/proc/self/fd/%d", file.Fd())
}

func removePublishedSource(src *os.File, name string, file *os.File, controlled bool) error {
	current, err := file.Stat() // linkat changes ctime
	if err != nil {
		return err
	}
	if controlled {
		var original unix.Stat_t
		if err := unix.Fstatat(int(src.Fd()), name, &original, unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return err
		}
		if stat := current.Sys().(*syscall.Stat_t); original.Dev != stat.Dev || original.Ino != stat.Ino {
			return errCleanupIdentity
		}
		return unix.Unlinkat(int(src.Fd()), name, 0)
	}
	root, err := os.OpenRoot(publishDescriptorPath(src))
	if err != nil {
		return err
	}
	defer root.Close()
	return isolateAndRemoveCleanupEntry(root, name, current, cleanupVerification{publishedLink: true})
}
