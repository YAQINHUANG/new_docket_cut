package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

const confirmedCleanupSupported = true

func cleanupFileIdentity(info os.FileInfo) string {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("linux:%d:%d:%d:%d", st.Dev, st.Ino, st.Ctim.Sec, st.Ctim.Nsec)
}

func controlledCleanupDir(info os.FileInfo) bool {
	return ownedCleanupDir(info) && info.Mode().Perm()&0o022 == 0
}

func ownedCleanupDir(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && info.IsDir() && (stat.Uid == uint32(os.Geteuid()) || stat.Uid == 0)
}

func cleanupParentCapability(dir *os.File) error {
	return cleanupDirCapability(dir, false)
}

func cleanupDirCapability(dir *os.File, verifiedEntry bool) error {
	info, err := dir.Stat()
	if err != nil || !info.IsDir() {
		return errCleanupUnsupported
	}
	var fs unix.Statfs_t
	if err := unix.Fstatfs(int(dir.Fd()), &fs); err != nil {
		return err
	}
	if err := cleanupFilesystemCapability(int64(fs.Type), verifiedEntry); err != nil {
		return err
	}
	if verifiedEntry {
		// 父目录可由其他账号所有。实际移入操作由内核检查组权限，隔离目录仍要求本进程独占。
		perm := info.Mode().Perm()
		if perm&0o002 != 0 || (!ownedCleanupDir(info) && perm&0o030 != 0o030) {
			return errCleanupUnsupported
		}
	} else if !controlledCleanupDir(info) {
		return errCleanupUnsupported
	}
	return nil
}

func cleanupFilesystemCapability(fsType int64, verifiedEntry bool) error {
	switch fsType {
	case unix.EXT4_SUPER_MAGIC, unix.XFS_SUPER_MAGIC, unix.BTRFS_SUPER_MAGIC, unix.TMPFS_MAGIC, unix.OVERLAYFS_SUPER_MAGIC:
		return nil
	case unix.NFS_SUPER_MAGIC, unix.CIFS_SUPER_MAGIC, unix.SMB2_SUPER_MAGIC, unix.EXFAT_SUPER_MAGIC:
		// Registered exports and owned staging also test the actual permissions
		// and file identity inside a private directory on the same mount.
		if verifiedEntry {
			return nil
		}
	}
	return errCleanupStorage
}

func removeConfirmedCleanupEntry(parent *os.Root, name string, expected os.FileInfo) error {
	return removeCleanupEntry(parent, name, expected, "")
}

func removeCleanupEntry(parent *os.Root, name string, expected os.FileInfo, exportFingerprint string) error {
	return isolateAndRemoveCleanupEntry(parent, name, expected, cleanupVerification{exportFingerprint: exportFingerprint})
}

func removeOwnedStagingDirectory(parent *os.Root, name string, expected os.FileInfo) error {
	if !expected.IsDir() || !controlledCleanupDir(expected) || expected.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errCleanupIdentity
	}
	return isolateAndRemoveCleanupEntry(parent, name, expected, cleanupVerification{ownedStaging: true})
}

type cleanupVerification struct {
	exportFingerprint string
	ownedStaging      bool
	publishedLink     bool
}

func isolateAndRemoveCleanupEntry(parent *os.Root, name string, expected os.FileInfo, verification cleanupVerification) error {
	verifiedEntry := verification.ownedStaging || verification.publishedLink || verification.exportFingerprint != "" && expected.Mode().IsRegular()
	dir, err := parent.Open(".")
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := cleanupDirCapability(dir, verifiedEntry); err != nil {
		return err
	}
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return errors.Join(errCleanupIdentity, err)
	}
	held := os.NewFile(uintptr(fd), name)
	defer held.Close()
	actual, err := held.Stat()
	if err != nil || !os.SameFile(expected, actual) || cleanupFileIdentity(expected) != cleanupFileIdentity(actual) {
		return errCleanupIdentity
	}
	if !actual.Mode().IsRegular() && !actual.IsDir() {
		return errCleanupIdentity
	}

	if actual.Mode().IsRegular() && !verification.publishedLink && actual.Sys().(*syscall.Stat_t).Nlink != 1 {
		return errCleanupUnsupported
	}
	if actual.IsDir() {
		if err := checkCleanupTree(dir, name, verification.ownedStaging); err != nil {
			return errors.Join(errCleanupUnsupported, err)
		}
	}

	var nonce [16]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	vaultName := ".ndc-cleanup-" + hex.EncodeToString(nonce[:])
	if err := parent.Mkdir(vaultName, 0o700); err != nil {
		return err
	}
	vault, err := walkTransferSubroot(parent, vaultName, false)
	if err != nil {
		return err
	}
	defer vault.Close()
	vaultDir, err := vault.Open(".")
	if err != nil {
		return err
	}
	defer vaultDir.Close()
	vaultInfo, err := vaultDir.Stat()
	if err != nil {
		return err
	}
	defer func() {
		// 非空隔离目录必须保留供人工恢复。这里始终只移除已确认的空目录。
		if current, err := parent.Lstat(vaultName); err == nil && os.SameFile(vaultInfo, current) {
			_ = parent.Remove(vaultName)
		}
	}()
	// A mapped mode such as exFAT's 0755 still excludes other writers. Only
	// application-owned staging trees can use this on such a volume. Confirmed
	// deletion of registered exports continues to require a private vault.
	if !controlledCleanupDir(vaultInfo) || (!verification.ownedStaging && vaultInfo.Mode().Perm() != 0o700) ||
		vaultInfo.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errCleanupStorage
	}

	// 原子移入已打开的私有目录后核对真正移入的对象，再决定是否删除。
	payload := name
	err = renameTransferDirectory(dir, name, vaultDir, payload)
	if verifiedEntry && exclusiveRenameUnavailable(err) {
		// The new vault is empty and only writable by this process. Ordinary
		// rename cannot overwrite anyone else's file in this destination.
		err = unix.Renameat(int(dir.Fd()), name, int(vaultDir.Fd()), payload)
	}
	if err != nil {
		if exclusiveRenameUnavailable(err) || errors.Is(err, unix.EXDEV) || errors.Is(err, unix.EBUSY) {
			return errors.Join(errCleanupUnsupported, err)
		}
		return err
	}
	restore := func(cause error) error {
		held, err := vault.Lstat(payload)
		if err == nil {
			err = moveImportArtifactAt(vaultDir, payload, dir, name, held)
		}
		if err != nil {
			return errors.Join(cause, errCleanupQuarantined, fmt.Errorf("retained at %s/%s: %w", vaultName, payload, err))
		}
		return cause
	}
	parked, err := vault.Lstat(payload)
	if err != nil || !os.SameFile(actual, parked) {
		return restore(errCleanupIdentity)
	}
	if actual.IsDir() {
		if err := checkCleanupTree(vaultDir, payload, verification.ownedStaging); err != nil {
			return restore(errors.Join(errCleanupUnsupported, err))
		}
		if err := vault.RemoveAll(payload); err != nil {
			return errors.Join(errCleanupQuarantined, fmt.Errorf("retained remainder at %s/%s: %w", vaultName, payload, err))
		}
		return nil
	}
	if verification.exportFingerprint != "" {
		file, info, err := openRegularFileInRoot(vault, payload)
		if err != nil {
			return restore(errCleanupIdentity)
		}
		matches := os.SameFile(parked, info) && matchesExportContent(context.Background(), file, info, verification.exportFingerprint)
		file.Close()
		if !matches {
			return restore(errCleanupIdentity)
		}
	}
	if err := vault.Remove(payload); err != nil {
		return restore(err)
	}
	return nil
}

// 删除目录之前确认整棵树没有链接、挂载边界或可被其他用户改写的目录。
func checkCleanupTree(parent *os.File, name string, ownedStaging bool) error {
	fd, err := unix.Openat2(int(parent.Fd()), name, &unix.OpenHow{
		Flags:   unix.O_RDONLY | unix.O_DIRECTORY | unix.O_CLOEXEC,
		Resolve: unix.RESOLVE_NO_XDEV | unix.RESOLVE_NO_SYMLINKS,
	})
	if err != nil {
		return err
	}
	dir := os.NewFile(uintptr(fd), name)
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil || !controlledCleanupDir(info) {
		return errCleanupUnsupported
	}
	entries, err := dir.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			if err := checkCleanupTree(dir, entry.Name(), ownedStaging); err != nil {
				return err
			}
			continue
		}
		if !entry.Type().IsRegular() {
			return errCleanupUnsupported
		}
		fd, err := unix.Openat2(int(dir.Fd()), entry.Name(), &unix.OpenHow{
			Flags: unix.O_PATH | unix.O_CLOEXEC, Resolve: unix.RESOLVE_NO_XDEV | unix.RESOLVE_NO_SYMLINKS,
		})
		if err != nil {
			return err
		}
		var stat unix.Stat_t
		err = unix.Fstat(fd, &stat)
		_ = unix.Close(fd)
		if err != nil || stat.Mode&unix.S_IFMT != unix.S_IFREG || stat.Nlink != 1 || ownedStaging && stat.Mode&0o022 != 0 {
			return errCleanupUnsupported
		}
	}
	return nil
}

// 扩展属性和文件对象一起移动。旧版本没有登记的文件保留供人工确认。
func stagingOwnerAttribute(kind string) string {
	if strings.HasPrefix(kind, "import-member/") {
		return "user.new_docket_cut.staging_member"
	}
	return "user.new_docket_cut.staging"
}

func portableStagingOwner(kind, name string) string {
	// Backup restores change the inode. These two kinds require matching scope
	// and filename, and export ownership also requires the database reservation.
	if kind == uploadStagingKind || strings.HasPrefix(kind, exportReservationKindPrefix) {
		return kind + "/2:" + name
	}
	return ""
}

func recordStagingOwnerAt(parent *os.Root, entry, kind, name string, expected os.FileInfo) {
	if err := writeStagingOwnerAt(parent, entry, kind, name, expected); err != nil {
		label := kind
		if strings.HasPrefix(kind, exportReservationKindPrefix) {
			label = "reserved-export"
		}
		log.Printf("staging ownership unrecorded kind=%s name=%s (%T)", label, name, err)
	}
}

func writeStagingOwnerAt(parent *os.Root, entry, kind, name string, expected os.FileInfo) error {
	f, err := openStagingEntry(parent, entry)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(expected, info) || cleanupFileIdentity(expected) != cleanupFileIdentity(info) {
		return errCleanupIdentity
	}
	value := portableStagingOwner(kind, name)
	if value == "" {
		value = stagingOwnerValue(info, kind, name)
	}
	return unix.Fsetxattr(int(f.Fd()), stagingOwnerAttribute(kind), []byte(value), unix.XATTR_CREATE)
}

func clearUploadStagingOwner(file *os.File) {
	if err := unix.Fremovexattr(int(file.Fd()), stagingOwnerAttribute(uploadStagingKind)); err != nil &&
		!errors.Is(err, unix.ENODATA) && !errors.Is(err, unix.ENOTSUP) {
		log.Printf("upload: unable to clear staging ownership (%T)", err)
	}
}

func stagingOwnerValue(info os.FileInfo, kind, name string) string {
	stat := info.Sys().(*syscall.Stat_t)
	return fmt.Sprintf("%s:%s:%d:%d", kind, name, stat.Dev, stat.Ino)
}

func openStagingEntry(parent *os.Root, name string) (*os.File, error) {
	dir, err := parent.Open(".")
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	fd, err := unix.Openat(int(dir.Fd()), name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_NONBLOCK|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func hasStagingOwner(parent *os.Root, name, kind string, expected os.FileInfo) bool {
	f, err := openStagingEntry(parent, name)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(expected, info) || cleanupFileIdentity(expected) != cleanupFileIdentity(info) {
		return false
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		return false
	}
	want := stagingOwnerValue(info, kind, name)
	buf := make([]byte, len(want)+1)
	n, err := unix.Fgetxattr(int(f.Fd()), stagingOwnerAttribute(kind), buf)
	if err != nil {
		return false
	}
	value := string(buf[:n])
	return value == want || value == portableStagingOwner(kind, name) && value != ""
}
