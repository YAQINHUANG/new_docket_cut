package api

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const uploadStagingPrefix = ".uploading-"
const uploadStagingKind = "upload-staging"

func uploadExtensionAllowed(ext string) bool {
	switch ext {
	case ".mp4", ".mov", ".mkv", ".avi", ".webm", ".m4v", ".3gp":
		return true
	default:
		return false
	}
}

func isUploadStagingName(name string) bool {
	ext := filepath.Ext(name)
	number, ok := strings.CutPrefix(strings.TrimSuffix(name, ext), uploadStagingPrefix)
	return ok && uploadExtensionAllowed(ext) && canonicalStagingNumber(number, 32, false)
}

func (s *server) isStagedUploadPath(resolved string) bool {
	name := filepath.Base(resolved)
	if !isUploadStagingName(name) {
		return false
	}
	uploads, err := filepath.Abs(filepath.Join(s.d.DataDir, "uploads"))
	if err != nil {
		return true
	}
	rel, err := filepath.Rel(resolveExistingPrefix(uploads), resolved)
	return err == nil && rel == name
}

func openUploadRoot(dataDir string) (*os.Root, error) {
	root, err := os.OpenRoot(filepath.Clean(dataDir))
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return openTransferSubroot(root, "uploads")
}

// 上传仍在数据盘流式写入。只给刚由本任务创建的文件登记暂存归属。
func uploadStagingFileOps(root *os.Root, ops uploadFileOps, ext string, owned *fs.FileInfo) uploadFileOps {
	create := ops.createTemp
	ops.createTemp = func(dir, _ string) (uploadTempFile, error) {
		temp, err := create(dir, uploadStagingPrefix+"*"+ext)
		file, ok := temp.(*os.File)
		if err != nil || !ok {
			return temp, err
		}
		name := filepath.Base(file.Name())
		info, err := file.Stat()
		atPath, pathErr := root.Lstat(name)
		if err != nil || pathErr != nil || !isUploadStagingName(name) || !atPath.Mode().IsRegular() || !os.SameFile(info, atPath) {
			return nil, errors.Join(errCleanupIdentity, err, pathErr, file.Close())
		}
		*owned = info
		recordStagingOwnerAt(root, name, uploadStagingKind, name, info)
		return file, nil
	}
	return ops
}

func publishUploadedFile(root *os.Root, stagedName, finalName string, owned fs.FileInfo, input *importInput) (bool, error) {
	file := input.openedFile()
	if file == nil || owned == nil || !isUploadStagingName(stagedName) {
		return false, errCleanupIdentity
	}
	opened, err := file.Stat()
	current, pathErr := root.Lstat(stagedName)
	if err != nil || pathErr != nil || !current.Mode().IsRegular() || !os.SameFile(owned, opened) || !os.SameFile(owned, current) {
		return false, errors.Join(errCleanupIdentity, err, pathErr)
	}
	parent, err := root.Open(".")
	if err != nil {
		return false, err
	}
	defer parent.Close()
	if err := moveImportArtifactAt(parent, stagedName, parent, finalName, false); err != nil {
		return false, err
	}
	created, err := root.Lstat(finalName)
	if err != nil || !os.SameFile(owned, created) {
		return false, errors.Join(errCleanupIdentity, err)
	}
	return true, flushTransferDirectory(parent)
}
