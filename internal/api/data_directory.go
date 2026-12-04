package api

import (
	"crypto/rand"
	"errors"
	"os"
)

type DataDirectoryStatus struct {
	Writable          bool `json:"writable"`
	Publication       bool `json:"publication"`
	UploadPublication bool `json:"upload_publication"`
	ExportPublication bool `json:"export_publication"`
	KeyframeExport    bool `json:"keyframe_export"`
	Xattrs            bool `json:"xattrs"`
}

func CheckDataDirectory(path string) DataDirectoryStatus {
	root, err := os.OpenRoot(path)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Close()
	status := checkNewDataDirectory(root)
	// An installed layout may already have a writable lock and export
	// directories, even if the top level no longer permits new entries.
	lock, err := openStagingLock(root, os.O_RDWR)
	if err == nil {
		lock.Close()
	} else if !errors.Is(err, os.ErrNotExist) || !status.Writable {
		status.Publication = false
		return status
	}
	// Import snapshots are created at the top level. An export can use only
	// its installed directories and the existing common lock.
	status.UploadPublication = status.Publication && checkInstalledPublications(root, status, "uploads", "import-tasks", "proxy", "strip", "waveform")
	status.ExportPublication = checkInstalledPublications(root, status, "export", "export-staging")
	status.KeyframeExport = status.ExportPublication && checkInstalledDirectory(root, "sendcmd", status).Writable
	status.Publication = status.UploadPublication && status.ExportPublication
	return status
}

func checkNewDataDirectory(root *os.Root) DataDirectoryStatus {
	name := ".docket-check-" + rand.Text()
	if err := root.Mkdir(name, 0o700); err != nil {
		return DataDirectoryStatus{}
	}
	defer root.Remove(name)
	probe, err := openTransferComponent(root, name, false)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer probe.Close()
	return probeDataPublication(probe)
}

func checkInstalledPublications(root *os.Root, inherited DataDirectoryStatus, dirs ...string) bool {
	for _, dir := range dirs {
		if !checkInstalledDirectory(root, dir, inherited).Publication {
			return false
		}
	}
	return true
}

func checkInstalledDirectory(root *os.Root, subdir string, inherited DataDirectoryStatus) DataDirectoryStatus {
	if _, err := root.Lstat(subdir); os.IsNotExist(err) {
		return inherited
	}
	existing, err := openTransferComponent(root, subdir, false)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer existing.Close()
	return probeDataPublication(existing)
}

func probeDataPublication(root *os.Root) DataDirectoryStatus {
	from := ".docket-check-" + rand.Text()
	to := from + "-published"
	file, err := root.OpenFile(from, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return DataDirectoryStatus{}
	}
	defer func() {
		for _, name := range []string{from, to} {
			if actual, err := root.Lstat(name); err == nil && os.SameFile(info, actual) {
				_ = root.Remove(name)
			}
		}
	}()
	if _, err := file.Write([]byte{0}); err != nil || file.Sync() != nil {
		return DataDirectoryStatus{}
	}
	current, err := file.Stat()
	status := DataDirectoryStatus{Writable: true, Xattrs: err == nil && writeStagingOwnerAt(root, from, "data-check", from, current) == nil}
	dir, err := root.Open(".")
	if err != nil {
		return status
	}
	defer dir.Close()
	if moveImportArtifactAt(dir, from, dir, to, info) == nil && flushTransferDirectory(dir) == nil {
		published, err := root.Lstat(to)
		status.Publication = err == nil && os.SameFile(info, published)
	}
	return status
}
