package api

import (
	"errors"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func openTransferChild(parent *os.File, part string, create bool) (*os.File, error) {
	disposition := uint32(windows.FILE_OPEN)
	if create {
		disposition = windows.FILE_OPEN_IF
	}
	h, err := openTransferWindowsEntry(parent, part, windows.FILE_GENERIC_READ, disposition, windows.FILE_DIRECTORY_FILE)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), part), nil
}

func openTransferWindowsEntry(parent *os.File, name string, access, disposition, kind uint32) (windows.Handle, error) {
	name16, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	attrs := windows.OBJECT_ATTRIBUTES{
		RootDirectory: windows.Handle(parent.Fd()),
		ObjectName:    name16,
		Attributes:    windows.OBJ_CASE_INSENSITIVE | windows.OBJ_DONT_REPARSE,
	}
	attrs.Length = uint32(unsafe.Sizeof(attrs))
	var handle windows.Handle
	err = windows.NtCreateFile(&handle, access|windows.FILE_READ_ATTRIBUTES|windows.SYNCHRONIZE, &attrs, &windows.IO_STATUS_BLOCK{}, nil,
		windows.FILE_ATTRIBUTE_NORMAL, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		disposition, kind|windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT, 0, 0)
	if err != nil {
		return 0, transferWindowsError(err)
	}
	var info windows.ByHandleFileInformation
	err = windows.GetFileInformationByHandle(handle, &info)
	if err != nil || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		windows.CloseHandle(handle)
		if err != nil {
			return 0, err
		}
		return 0, os.ErrInvalid
	}
	return handle, nil
}

// FILE_RENAME_INFORMATION 与 FILE_LINK_INFORMATION 共用此布局。ReplaceIfExists 保持为零。
type transferWindowsNameInformation struct {
	_              byte
	rootDirectory  windows.Handle
	fileNameLength uint32
	fileName       [256]uint16
}

func publishTransferAt(src *os.File, from string, dst *os.File, to string, directory bool) error {
	// wdm.h 中 11 是 FileLinkInformation，72 是 FileLinkInformationEx。
	const fileLinkInformation = 11
	access, kind, class := uint32(windows.FILE_WRITE_ATTRIBUTES), uint32(windows.FILE_NON_DIRECTORY_FILE), uint32(fileLinkInformation)
	if directory {
		access, kind, class = windows.DELETE, windows.FILE_DIRECTORY_FILE, windows.FileRenameInformation
	}
	return setTransferWindowsName(src, from, dst, to, access, kind, class)
}

func moveImportArtifactAt(src *os.File, from string, dst *os.File, to string, expected os.FileInfo) error {
	kind := uint32(windows.FILE_NON_DIRECTORY_FILE)
	if expected.IsDir() {
		kind = windows.FILE_DIRECTORY_FILE
	}
	err := setTransferWindowsName(src, from, dst, to, windows.DELETE, kind, windows.FileRenameInformation)
	if errors.Is(err, windows.ERROR_NOT_SAME_DEVICE) {
		return syscall.EXDEV
	}
	return err
}

func setTransferWindowsName(src *os.File, from string, dst *os.File, to string, access, kind, class uint32) error {
	source, err := openTransferWindowsEntry(src, from, access, windows.FILE_OPEN, kind)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(source)
	name, err := windows.UTF16FromString(to)
	if err != nil {
		return err
	}
	info := transferWindowsNameInformation{rootDirectory: windows.Handle(dst.Fd())}
	if len(name) > len(info.fileName) {
		return os.ErrInvalid
	}
	info.fileNameLength = uint32((len(name) - 1) * 2)
	copy(info.fileName[:], name)
	err = windows.NtSetInformationFile(source, &windows.IO_STATUS_BLOCK{}, (*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)), class)
	return transferWindowsError(err)
}

func transferWindowsError(err error) error {
	if status, ok := err.(windows.NTStatus); ok {
		return status.Errno()
	}
	return err
}

// Windows 不支持通过普通目录句柄执行目录 fsync。文件数据仍在复制完成后同步。
func flushTransferDirectory(*os.File) error {
	return nil
}
