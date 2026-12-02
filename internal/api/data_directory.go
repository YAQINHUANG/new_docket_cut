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
	status := probeDataPublication(probe)
	if !status.Publication {
		return status
	}
	// Both pipelines need to open this lock for writing. A lock held by a
	// running task is normal, so check the handle without acquiring it.
	lock, err := openStagingLock(root, os.O_RDWR)
	if err == nil {
		lock.Close()
	} else if !errors.Is(err, os.ErrNotExist) {
		status.Publication = false
		return status
	}
	// Upgrades can already have shared directories with different permissions
	// and mount capabilities from the fresh private startup probe.
	status.UploadPublication = checkInstalledPublications(root, "uploads", "import-tasks", "proxy", "strip", "waveform")
	status.ExportPublication = checkInstalledPublications(root, "export", "export-staging")
	status.KeyframeExport = status.ExportPublication && checkInstalledDirectory(root, "sendcmd").Writable
	status.Publication = status.UploadPublication && status.ExportPublication
	return status
}

func checkInstalledPublications(root *os.Root, dirs ...string) bool {
	for _, dir := range dirs {
		if !checkInstalledDirectory(root, dir).Publication {
			return false
		}
	}
	return true
}

func checkInstalledDirectory(root *os.Root, subdir string) DataDirectoryStatus {
	if _, err := root.Lstat(subdir); os.IsNotExist(err) {
		return DataDirectoryStatus{Writable: true, Publication: true} // Inherits the tested data volume.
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
